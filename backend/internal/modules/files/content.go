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
	rc, info, err := m.d.Storage.Open(r.Context(), *node.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return httpx.ErrNotFound
	}
	if err != nil {
		slog.WarnContext(r.Context(), "files: open object failed", "key", *node.ObjectKey, "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	defer rc.Close()

	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")

	download := r.URL.Query().Get("download") == "1" || !isInlineSafe(*node.ContentType)
	// Set Content-Type before http.ServeContent so stdlib never sniffs by filename extension.
	if download {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", formatContentDisposition("attachment", node.Name))
	} else {
		h.Set("Content-Type", *node.ContentType)
		h.Set("Content-Disposition", formatContentDisposition("inline", node.Name))
	}
	http.ServeContent(w, r, node.Name, info.ModTime, rc)
	return nil
}

func formatContentDisposition(disp, filename string) string {
	v := mime.FormatMediaType(disp, map[string]string{"filename": filename})
	if v == "" {
		return disp
	}
	return v
}
