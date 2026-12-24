package files

import (
	"errors"
	"log/slog"
	"mime"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

func (m *Module) content(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	node, acc, _, err := resolveNode(r.Context(), m.d.DB, caller, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if node.Kind != "file" || node.ObjectKey == nil || node.ContentType == nil || acc < AccessView {
		return httpx.ErrNotFound
	}
	return ServeObject(w, r, m.d.Storage, *node.ObjectKey, *node.ContentType, node.Name)
}

// ServeObject streams a stored file through the API: shown in the browser when its type is safe there, else (or with
// ?download=1) saved under its name. The caller has checked access. The staff chat (teamchat) serves its files with it.
func ServeObject(w http.ResponseWriter, r *http.Request, store storage.Store, key, contentType, name string) error {
	rc, info, err := store.Open(r.Context(), key)
	if errors.Is(err, storage.ErrNotFound) {
		return httpx.ErrNotFound
	}
	if err != nil {
		slog.WarnContext(r.Context(), "files: open object failed", "key", key, "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	defer rc.Close()

	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")

	download := r.URL.Query().Get("download") == "1" || !isInlineSafe(contentType)
	// Set Content-Type before http.ServeContent so stdlib never sniffs by filename extension.
	if download {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", formatContentDisposition("attachment", name))
	} else {
		h.Set("Content-Type", contentType)
		h.Set("Content-Disposition", formatContentDisposition("inline", name))
	}
	http.ServeContent(w, r, name, info.ModTime, rc)
	return nil
}

func formatContentDisposition(disp, filename string) string {
	v := mime.FormatMediaType(disp, map[string]string{"filename": filename})
	if v == "" {
		return disp
	}
	return v
}
