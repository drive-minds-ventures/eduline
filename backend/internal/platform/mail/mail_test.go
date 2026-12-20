package mail_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

func TestResendSends(t *testing.T) {
	var got map[string]any
	var auth, key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/emails" {
			http.NotFound(w, r)
			return
		}
		auth, key = r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"49a3999c-0ce1-4ea6-ab68-afcd6dc2e794"}`))
	}))
	defer srv.Close()
	s, err := mail.New(mail.Options{Driver: "resend", From: "Eduline <info@mail.example.com>", ResendAPIKey: "re_test", ResendURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	err = s.Send(context.Background(), mail.Message{To: "student@eduline.mn", Subject: "Сайн байна уу", HTML: "<p>Hi</p>",
		Text: "Hi", ReplyTo: "consultant@example.com", IdempotencyKey: "crm-email:2:7:C7:WON",
		Attachments: []mail.Attachment{{Filename: "invoice.pdf", Content: []byte("%PDF-1")}}})
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer re_test" || key != "crm-email:2:7:C7:WON" {
		t.Fatalf("headers: %q %q", auth, key)
	}
	if got["from"] != "Eduline <info@mail.example.com>" || got["subject"] != "Сайн байна уу" || got["html"] != "<p>Hi</p>" ||
		got["text"] != "Hi" || got["reply_to"] != "consultant@example.com" {
		t.Fatalf("body: %v", got)
	}
	if to, _ := got["to"].([]any); len(to) != 1 || to[0] != "student@eduline.mn" {
		t.Fatalf("to: %v", got["to"])
	}
	// Resend takes a file as Base64.
	if a, _ := got["attachments"].([]any); len(a) != 1 || a[0].(map[string]any)["filename"] != "invoice.pdf" || a[0].(map[string]any)["content"] != "JVBERi0x" {
		t.Fatalf("attachments: %v", got["attachments"])
	}
}

func TestResendRefusals(t *testing.T) {
	status := http.StatusTooManyRequests
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"name":"rate_limit_exceeded","message":"Too many requests"}`))
	}))
	defer srv.Close()
	s, _ := mail.New(mail.Options{Driver: "resend", From: "a@example.com", ResendAPIKey: "re_test", ResendURL: srv.URL})
	var e *mail.Error
	if err := s.Send(context.Background(), mail.Message{To: "b@eduline.mn", Subject: "x", Text: "x"}); !errors.As(err, &e) || !e.Retry() || e.Name != "rate_limit_exceeded" {
		t.Fatalf("429: %v", err)
	}
	status = http.StatusUnprocessableEntity
	if err := s.Send(context.Background(), mail.Message{To: "b@eduline.mn", Subject: "x", Text: "x"}); !errors.As(err, &e) || e.Retry() {
		t.Fatalf("422: %v", err)
	}
	if err := s.Send(context.Background(), mail.Message{Subject: "x"}); err == nil {
		t.Fatal("sent with no recipient")
	}
}

func TestNewChecksOptions(t *testing.T) {
	for _, o := range []mail.Options{{Driver: "resend", From: "a@example.com"}, {Driver: "resend", ResendAPIKey: "re_x"}, {Driver: "ses"}} {
		if _, err := mail.New(o); err == nil {
			t.Fatalf("accepted %+v", o)
		}
	}
	if _, err := mail.New(mail.Options{}); err != nil {
		t.Fatalf("log driver: %v", err)
	}
}

// Test students have @example.com addresses: Resend would bounce them, so they go to the log.
func TestResendSkipsExampleAddresses(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"id":"x"}`))
	}))
	defer srv.Close()
	s, _ := mail.New(mail.Options{Driver: "resend", From: "a@eduline.mn", ResendAPIKey: "re_test", ResendURL: srv.URL})
	for _, to := range []string{"test.student@example.com", "Someone@EXAMPLE.org", "x@example.net"} {
		if !mail.Undeliverable(to) {
			t.Fatalf("%s should be undeliverable", to)
		}
		if err := s.Send(context.Background(), mail.Message{To: to, Subject: "s", Text: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 0 {
		t.Fatalf("Resend called %d times", calls)
	}
	if mail.Undeliverable("student@eduline.mn") || mail.Undeliverable("a@example.com.mn") {
		t.Fatal("real address marked undeliverable")
	}
}
