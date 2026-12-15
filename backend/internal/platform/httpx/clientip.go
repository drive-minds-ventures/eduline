package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// The proxies whose X-Forwarded-For we believe: loopback and private networks. In production the only way in is
// Caddy on the Docker network (compose.prod.yaml publishes no API port), so a request from a private address came
// through it. Anything else talks to us directly and its own address is the client's.
var trustedProxies = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"),
}

func trusted(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range trustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// clientAddr works out who sent the request. It reads only X-Forwarded-For, and only when the request came from a
// trusted proxy, walking from the right (the entries our own proxies appended) to the first address that isn't
// one of ours. X-Real-IP and True-Client-IP are never read: Caddy passes them through untouched, so a client could
// pick its own address with them (and dodge the per-IP rate limit, or forge the IP on a signed contract).
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	remote, err := netip.ParseAddr(host)
	if err != nil || !trusted(remote) {
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	var leftmost string
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break // a garbled hop: don't believe anything to its left
		}
		leftmost = a.Unmap().String()
		if !trusted(a) {
			return leftmost
		}
	}
	if leftmost != "" {
		return leftmost // every hop is private: a client on our own network
	}
	return remote.Unmap().String()
}

// ClientIP replaces chi's middleware.RealIP: it sets r.RemoteAddr to the client's address (no port), worked out
// by clientAddr. Use r.RemoteAddr (or ClientIP's helper IP) after it; don't read forwarding headers yourself.
func ClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = clientAddr(r)
		next.ServeHTTP(w, r)
	})
}

// IP is the client's address for a request that went through ClientIP: r.RemoteAddr without a port.
func IP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
