package storage

import (
	"context"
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
