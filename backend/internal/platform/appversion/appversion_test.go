package appversion

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.2.5", "1.2.5", 0}, {"1.2", "1.2.0", 0}, {"1.9", "1.10", -1}, {"1.10.0", "1.9.9", 1}, {"2", "1.99.99", 1}, {"1.2.5", "1.3.0", -1},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func req(version, platform string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	if version != "" {
		r.Header.Set(HeaderVersion, version)
	}
	if platform != "" {
		r.Header.Set(HeaderPlatform, platform)
	}
	return r
}

func TestParseIgnoresBadHeaders(t *testing.T) {
	for _, r := range []*http.Request{req("", ""), req("1.3.0", ""), req("", "ios"), req("1.3.0-beta", "ios"), req("abc", "ios"), req("1.3.0", "windows"), req("1.2.3.4.5", "ios")} {
		if i := Parse(r); i.Known() {
			t.Errorf("version %q platform %q: parsed as %+v, want not known", r.Header.Get(HeaderVersion), r.Header.Get(HeaderPlatform), i)
		}
	}
	r := req("1.3.0", "iOS")
	r.Header.Set(HeaderUpdate, "not an id!")
	if i := Parse(r); i != (Info{Version: "1.3.0", Platform: "ios"}) {
		t.Errorf("got %+v", i)
	}
}

func TestMiddleware(t *testing.T) {
	policy := Policy{"ios": {Min: "1.3.0", Latest: "1.4.0", StoreURL: "https://apps.apple.com/app/id1"}}
	var seen []string
	h := Middleware(policy, "/v1/app/version", func(p, v string) { seen = append(seen, p+"/"+v) })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(From(r.Context()).Version))
	}))
	do := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	// Too old: refused, with the store link.
	w := do(req("1.2.5", "ios"))
	if w.Code != http.StatusUpgradeRequired {
		t.Fatalf("old build: status %d, want 426", w.Code)
	}
	var body struct {
		Error struct{ Code, MinVersion, StoreURL string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error.Code != "update_required" || body.Error.MinVersion != "1.3.0" || body.Error.StoreURL != "https://apps.apple.com/app/id1" {
		t.Errorf("old build: body %s", w.Body)
	}
	// The minimum itself, a newer build, a platform without a minimum, and a caller that says nothing all pass.
	for _, r := range []*http.Request{req("1.3.0", "ios"), req("2.0", "ios"), req("1.0.0", "android"), req("1.0.0", "web"), req("", "")} {
		if w := do(r); w.Code != http.StatusOK || w.Body.String() != r.Header.Get(HeaderVersion) {
			t.Errorf("version %q platform %q: status %d body %q", r.Header.Get(HeaderVersion), r.Header.Get(HeaderPlatform), w.Code, w.Body)
		}
	}
	// A refused build can still ask why.
	r := req("1.2.5", "ios")
	r.URL.Path = "/v1/app/version"
	if w := do(r); w.Code != http.StatusOK {
		t.Errorf("status route for an old build: %d, want 200", w.Code)
	}
	if len(seen) != 7 || seen[0] != "ios/1.2.5" || seen[5] != "/" {
		t.Errorf("observed %v", seen)
	}
}

func TestStatus(t *testing.T) {
	policy := Policy{"android": {Min: "1.3.0", Latest: "1.4.0", StoreURL: "https://play.google.com/x"}}
	for _, c := range []struct {
		version             string
		required, available bool
	}{{"1.2.9", true, true}, {"1.3.0", false, true}, {"1.4.0", false, false}, {"1.5.0", false, false}} {
		s := policy.Status(Info{Version: c.version, Platform: "android"})
		if s.UpdateRequired != c.required || s.UpdateAvailable != c.available {
			t.Errorf("%s: required %v available %v", c.version, s.UpdateRequired, s.UpdateAvailable)
		}
	}
	if s := (Policy{}).Status(Info{Version: "1.0.0", Platform: "ios"}); s.UpdateRequired || s.UpdateAvailable || s.MinVersion != nil {
		t.Errorf("no policy: %+v", s)
	}
}

func TestLabelsAreBounded(t *testing.T) {
	l := NewLabels(2)
	l.For("ios", "1.0.0")
	l.For("ios", "1.1.0")
	if p, v := l.For("android", "9.9.9"); p != "android" || v != "other" {
		t.Errorf("third version: %s %s", p, v)
	}
	if _, v := l.For("ios", "1.0.0"); v != "1.0.0" {
		t.Errorf("known version: %s", v)
	}
	if p, v := l.For("", ""); p != "none" || v != "none" {
		t.Errorf("no header: %s %s", p, v)
	}
}
