package server

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
)

// mountAdminWeb serves the staff dashboard's built web app (apps/admin, `npm run build:go`) at prefix
// ("/admin"), from the same address as the API, so its sign-in cookie needs no CORS. /admin/v1 stays the
// API: chi prefers that fixed path over this wildcard. A path that is not a file gets index.html (the app's
// own routes, such as /admin/r/2/101). Hashed bundles are cached for good; index.html is checked each time.
func mountAdminWeb(r chi.Router, prefix, dir string) {
	prefix = "/" + strings.Trim(prefix, "/")
	index := filepath.Join(dir, "index.html")
	r.Get(prefix, func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, prefix+"/", http.StatusMovedPermanently)
	})
	r.Get(prefix+"/*", func(w http.ResponseWriter, req *http.Request) {
		rel := path.Clean("/" + strings.TrimPrefix(req.URL.Path, prefix))
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if st, err := os.Stat(file); err == nil && !st.IsDir() {
			if strings.HasPrefix(rel, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFile(w, req, file)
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
