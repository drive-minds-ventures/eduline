package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestAdminWeb(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<app>"), 0o644)            //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "assets", "a.js"), []byte("js"), 0o644)           //nolint:errcheck
	os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.txt"), []byte("no"), 0o644) //nolint:errcheck
	r := chi.NewRouter()
	r.Route("/admin/v1", func(r chi.Router) {
		r.Get("/me", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("api")) })
	}) //nolint:errcheck
	mountAdminWeb(r, "/admin", dir, "https://public-key@ingest.example.com/17")

	for path, want := range map[string]string{
		"/admin/":            "<app>",
		"/admin/r/2/101":     "<app>",
		"/admin/assets/a.js": "js",
		"/admin/v1/me":       "api",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Body.String() != want {
			t.Errorf("%s: %d %q, want %q", path, rec.Code, rec.Body.String(), want)
		}
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/r/2/101", nil))
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("page CSP: %q", csp)
	} else if !strings.Contains(csp, "frame-src blob:") || !strings.Contains(csp, "media-src 'self' blob:") {
		t.Errorf("preview directives in CSP: %q", csp)
	} else if !strings.Contains(csp, "connect-src 'self' https://ingest.example.com") || strings.Contains(csp, "public-key") {
		t.Errorf("Sentry origin in CSP: %q", csp)
	}
	if pp := rec.Header().Get("Permissions-Policy"); !strings.Contains(pp, "geolocation=(self)") {
		t.Errorf("clocking in needs the page's location: %q", pp)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/../secret.txt", nil))
	if rec.Body.String() == "no" {
		t.Error("served a file outside the folder")
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/assets/missing.js", nil))
	if rec.Code != 404 {
		t.Errorf("missing asset: %d", rec.Code)
	}
}
