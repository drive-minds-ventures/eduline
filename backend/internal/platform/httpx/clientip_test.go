package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestClientAddr(t *testing.T) {
	cases := []struct {
		name, remote string
		headers      map[string]string
		want         string
	}{
		{"direct, no headers", "203.0.113.7:5555", nil, "203.0.113.7"},
		{"direct client can't claim another IP", "203.0.113.7:5555",
			map[string]string{"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "1.2.3.4", "True-Client-IP": "1.2.3.4"}, "203.0.113.7"},
		{"behind Caddy", "172.18.0.5:40000", map[string]string{"X-Forwarded-For": "203.0.113.7"}, "203.0.113.7"},
		{"behind Caddy, X-Real-IP is ignored", "172.18.0.5:40000",
			map[string]string{"X-Forwarded-For": "203.0.113.7", "X-Real-IP": "1.2.3.4", "True-Client-IP": "1.2.3.4"}, "203.0.113.7"},
		{"spoofed left entries are skipped", "172.18.0.5:40000",
			map[string]string{"X-Forwarded-For": "1.2.3.4, 203.0.113.7"}, "203.0.113.7"},
		{"proxy chain of private hops", "10.0.0.2:1", map[string]string{"X-Forwarded-For": "203.0.113.7, 10.0.0.9"}, "203.0.113.7"},
		{"all private: the leftmost", "127.0.0.1:1", map[string]string{"X-Forwarded-For": "192.168.1.20"}, "192.168.1.20"},
		{"garbage stops the walk", "127.0.0.1:1", map[string]string{"X-Forwarded-For": "1.2.3.4, nonsense"}, "127.0.0.1"},
		{"trusted proxy without header", "127.0.0.1:1", nil, "127.0.0.1"},
		{"ipv6", "[2001:db8::1]:443", nil, "2001:db8::1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = c.remote
			for k, v := range c.headers {
				r.Header.Set(k, v)
			}
			if got := clientAddr(r); got != c.want {
				t.Fatalf("clientAddr = %q, want %q", got, c.want)
			}
		})
	}
}
