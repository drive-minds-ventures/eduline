package server

import (
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
)

// adminWebCSP: the dashboard loads only its own scripts and talks only to this origin (API calls and the chat
// WebSocket). Images may come from https (school logos, post covers on the storage host).
const adminWebCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; frame-src blob:; media-src 'self' blob:; " +
	"frame-ancestors 'none'; form-action 'self'; base-uri 'self'; connect-src 'self'"

var cspHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

// mountAdminWeb serves the staff dashboard's built web app (apps/admin, `npm run build`) at prefix
// ("/admin"), from the same address as the API, so its sign-in cookie needs no CORS. /admin/v1 stays the
// API: chi prefers that fixed path over this wildcard. A path that is not a file gets index.html (the app's
// own routes, such as /admin/r/2/101). Hashed bundles are cached for good; index.html is checked each time.
func mountAdminWeb(r chi.Router, prefix, dir, sentryDSN string) {
	prefix = "/" + strings.Trim(prefix, "/")
	index := filepath.Join(dir, "index.html")
	csp := adminWebCSP
	if dsn, err := url.Parse(sentryDSN); err == nil && dsn.Scheme == "https" && cspHost.MatchString(dsn.Host) {
		csp += " https://" + dsn.Host
	}
	r.Get(prefix, func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, prefix+"/", http.StatusMovedPermanently)
	})
	r.Get(prefix+"/*", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		// Location: only this site, for clocking in and out (the browser still asks the person).
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(self)")
		rel := path.Clean("/" + strings.TrimPrefix(req.URL.Path, prefix))
		file := filepath.Join(dir, filepath.FromSlash(rel))
		// rel is path.Clean'd from "/", so file can't leave dir.
		if st, err := os.Stat(file); err == nil && !st.IsDir() { //nolint:gosec // G703: see above
			if strings.HasPrefix(rel, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFile(w, req, file) //nolint:gosec // G703: file stays inside dir
			return
		}
		if strings.HasPrefix(rel, "/assets/") || strings.HasPrefix(rel, "/v1/") || rel == "/v1" {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, req, index)
	})
}
