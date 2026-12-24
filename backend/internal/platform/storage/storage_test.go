package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPublicEndpoint(t *testing.T) {
	for _, c := range []struct {
		in      string
		useSSL  bool
		host    string
		wantSSL bool
	}{
		{"", false, "", false},
		{"192.168.1.5:9000", false, "192.168.1.5:9000", false},
		{"files.example.com", true, "files.example.com", true},
		{"https://dev.example.com/", false, "dev.example.com", true},
		{"http://localhost:9000", true, "localhost:9000", false},
	} {
		host, ssl := publicEndpoint(c.in, c.useSSL)
		if host != c.host || ssl != c.wantSSL {
			t.Errorf("publicEndpoint(%q, %v) = %q, %v; want %q, %v", c.in, c.useSSL, host, ssl, c.host, c.wantSSL)
		}
	}
}

// The Pi: the API reaches the bucket over plain HTTP inside Docker, but hands out HTTPS links on the
// public address. Nothing listens on s3:9000 here; signing doesn't call it.
func TestPresignGetPublicHTTPS(t *testing.T) {
	s, err := New(Options{
		Endpoint: "s3:9000", Region: "us-east-1", Bucket: "eduline", AccessKey: "a", SecretKey: "b",
		PublicEndpoint: "https://dev.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.PresignGet(context.Background(), "chat/x.pdf", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "https://dev.example.com/eduline/chat/x.pdf?") {
		t.Fatalf("got %s", u)
	}
}

func TestMemoryPutWithMetaAndOpen(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	key := "files/owner/item.txt"
	if err := m.PutWithMeta(ctx, key, strings.NewReader("hello world"), 11, "text/plain", map[string]string{"owner-id": "u1"}); err != nil {
		t.Fatal(err)
	}
	if got := m.Meta(key)["owner-id"]; got != "u1" {
		t.Fatalf("meta owner-id = %q, want u1", got)
	}
	rc, info, err := m.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if info.Size != 11 {
		t.Fatalf("size = %d, want 11", info.Size)
	}
	if _, err := rc.Seek(6, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	tail, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if string(tail) != "world" {
		t.Fatalf("seek read = %q, want world", string(tail))
	}
	if _, _, err := m.Open(ctx, "files/missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Open err = %v, want ErrNotFound", err)
	}
}

// A missing object is ErrNotFound; any other failure isn't.
func TestGetNotFound(t *testing.T) {
	for code, missing := range map[string]bool{"NoSuchKey": true, "NoSuchBucket": false, "AccessDenied": false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<Error><Code>" + code + "</Code></Error>"))
		}))
		s, err := New(Options{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Region: "auto", Bucket: "bucket", AccessKey: "a", SecretKey: "s", ExistingBucketOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Get(t.Context(), "k", 10); err == nil || errors.Is(err, ErrNotFound) != missing {
			t.Errorf("%s: %v", code, err)
		}
		srv.Close()
	}
}
