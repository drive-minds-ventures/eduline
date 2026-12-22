// Package mail sends transactional e-mail: password-reset codes, and the student e-mails our app takes over from
// Bitrix24's robots. Two drivers: "log" writes the message to the server log (local dev and tests; nothing is
// delivered) and "resend" sends through Resend (https://resend.com, chosen by Cyberio on 19 Dec 2026).
package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	// From optionally overrides the default sender with a server-configured address.
	From              string
	To, Subject, Text string
	// HTML is the body when set; Text is then the plain-text part.
	HTML string
	// ReplyTo: where a reply goes (the student's consultant), when it isn't From.
	ReplyTo string
	// IdempotencyKey makes a repeat send of the same message (a job run twice) a no-op for 24 hours. Up to 256
	// characters, e.g. "crm-email:2:1234:C7:WON:paid".
	IdempotencyKey string
	// Attachments: files sent with the message (Resend: 40 MB per e-mail in all, after Base64).
	Attachments []Attachment
}

// Attachment is one file sent with a message.
type Attachment struct {
	Filename string
	Content  []byte
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Options picks and sets up the driver.
type Options struct {
	Driver string // "log" (default) or "resend"
	From   string // "Eduline <info@mail.eduline.mn>"
	// ResendAPIKey: RESEND_API_KEY. ResendURL is for tests (default https://api.resend.com).
	ResendAPIKey, ResendURL string
	HTTP                    *http.Client
}

// New builds the sender the options name.
func New(o Options) (Sender, error) {
	switch o.Driver {
	case "", "log":
		return logSender{from: o.From}, nil
	case "resend":
		if o.ResendAPIKey == "" {
			return nil, errors.New("MAIL_DRIVER=resend needs RESEND_API_KEY")
		}
		if o.From == "" {
			return nil, errors.New("MAIL_DRIVER=resend needs MAIL_FROM")
		}
		base := strings.TrimRight(o.ResendURL, "/")
		if base == "" {
			base = "https://api.resend.com"
		}
		c := o.HTTP
		if c == nil {
			c = &http.Client{Timeout: 20 * time.Second}
		}
		return resend{key: o.ResendAPIKey, from: o.From, base: base, http: c}, nil
	}
	return nil, fmt.Errorf("MAIL_DRIVER must be log or resend, not %q", o.Driver)
}

// Log is the log driver: nothing is delivered (tests, local dev).
func Log(from string) Sender { return logSender{from: from} }

type logSender struct{ from string }

func (l logSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "mail (log driver — not delivered)", "to", m.To, "subject", m.Subject, "text", m.Text,
		"html_bytes", len(m.HTML), "reply_to", m.ReplyTo, "attachments", attachmentNames(m.Attachments))
	return nil
}

func attachmentNames(a []Attachment) []string {
	out := make([]string, 0, len(a))
	for _, f := range a {
		out = append(out, fmt.Sprintf("%s (%d bytes)", f.Filename, len(f.Content)))
	}
	return out
}

// Undeliverable: an address in a domain reserved for examples (RFC 2606), such as test students' name@example.com.
func Undeliverable(to string) bool {
	to = strings.ToLower(strings.TrimSpace(to))
	for _, d := range []string{"@example.com", "@example.org", "@example.net"} {
		if strings.HasSuffix(to, d) {
			return true
		}
	}
	return false
}

type resend struct {
	key, from, base string
	http            *http.Client
}

// Error is Resend's refusal. Retry tells a job whether running again can help (rate limit, Resend down).
type Error struct {
	Status        int
	Name, Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("resend: %d %s: %s", e.Status, e.Name, e.Message)
}

func (e *Error) Retry() bool { return e.Status == http.StatusTooManyRequests || e.Status >= 500 }

func (r resend) Send(ctx context.Context, m Message) error {
	if strings.TrimSpace(m.To) == "" {
		return errors.New("mail: no recipient")
	}
	if Undeliverable(m.To) {
		// Test students' addresses (example.com) can never be delivered: sending would only count as a bounce
		// against our domain at Resend. The message goes to the log instead.
		return logSender{}.Send(ctx, m)
	}
	from := m.From
	if from == "" {
		from = r.from
	}
	body := map[string]any{"from": from, "to": []string{m.To}, "subject": m.Subject}
	if m.HTML != "" {
		body["html"] = m.HTML
	}
	if m.Text != "" {
		body["text"] = m.Text
	}
	if m.ReplyTo != "" {
		body["reply_to"] = m.ReplyTo
	}
	if len(m.Attachments) > 0 {
		files := make([]map[string]string, 0, len(m.Attachments))
		for _, f := range m.Attachments {
			files = append(files, map[string]string{"filename": f.Filename, "content": base64.StdEncoding.EncodeToString(f.Content)})
		}
		body["attachments"] = files
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.base+"/emails", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "eduline-api")
	if m.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", m.IdempotencyKey)
	}
	res, err := r.http.Do(req)
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 300 {
		var e struct {
			Name    string `json:"name"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		return &Error{Status: res.StatusCode, Name: e.Name, Message: e.Message}
	}
	var ok struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &ok)
	slog.InfoContext(ctx, "mail sent", "driver", "resend", "id", ok.ID, "subject", m.Subject)
	return nil
}
