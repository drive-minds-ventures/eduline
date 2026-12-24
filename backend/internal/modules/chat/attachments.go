package chat

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const maxAttachmentBytes = 10 * 1024 * 1024

var attachmentExtensions = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/gif":       ".gif",
	"image/webp":      ".webp",
}

type attachment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MIME string `json:"mime"`
	Size int    `json:"size"`
}

func (a attachment) key(conversation string) string {
	return "chat/" + conversation + "/" + a.ID + attachmentExtensions[a.MIME]
}

func (m *Module) studentUpload(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	conv, _, err := m.studentConv(r, p.AccountID)
	if err != nil {
		return err
	}
	return m.upload(w, r, conv, p.AccountID, nil, false)
}

func (m *Module) staffUpload(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	conv := chi.URLParam(r, "id")
	if _, err := m.staffStudent(r.Context(), p, conv); err != nil {
		return err
	}
	if _, err := m.d.DB.Exec(r.Context(), `update app.conversations set consultant_id = $2 where id = $1 and consultant_id is null`, conv, p.AccountID); err != nil {
		return err
	}
	return m.upload(w, r, conv, p.AccountID, func(ctx context.Context) error {
		_, err := m.staffStudent(ctx, p, conv)
		return err
	}, false)
}

func (m *Module) upload(w http.ResponseWriter, r *http.Request, conv, sender string, authorize func(context.Context) error, recordAuthorized bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentBytes+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "")
		}
		return httpx.BadRequest("expected a multipart file")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	if len(r.MultipartForm.File["file"]) != 1 || len(r.MultipartForm.File) != 1 {
		return httpx.BadRequest("attach one file per message")
	}
	clientMessageID := r.FormValue("clientMessageId")
	if err := validateClientMessageID(clientMessageID); err != nil {
		return err
	}
	body := strings.TrimSpace(r.FormValue("body"))
	if utf8.RuneCountInString(body) > 4000 {
		return httpx.BadRequest("message must have at most 4000 characters")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer file.Close()

	if header.Size > maxAttachmentBytes {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "")
	}
	var prefix [512]byte
	n, readErr := io.ReadFull(file, prefix[:])
	if n == 0 || (readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF)) {
		return httpx.BadRequest("file is empty or unreadable")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	contentType := http.DetectContentType(prefix[:n])
	ext, allowed := attachmentExtensions[contentType]
	if !allowed {
		return httpx.NewError(http.StatusUnsupportedMediaType, "unsupported_file", "")
	}
	filename := header.Filename
	if p := r.Header.Get("X-App-Platform"); p == "ios" || p == "android" { // Expo sends the name percent-encoded
		if decoded, err := url.PathUnescape(filename); err == nil {
			filename = decoded
		}
	}
	name := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name)))
	runes := []rune(name)
	if len(runes) > 100 {
		name = string(runes[:100])
	}
	if name == "" || name == "." || name == ".." {
		name = "attachment"
	}
	a := attachment{ID: uuid.NewString(), Name: name + ext, MIME: contentType, Size: int(header.Size)}
	ctx := r.Context()
	key := a.key(conv)
	if err := m.d.Storage.Put(ctx, key, file, header.Size, contentType); err != nil {
		slog.WarnContext(ctx, "chat attachment storage failed", "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	if authorize != nil {
		err = authorize(ctx)
	}
	var msg Message
	var inserted bool
	if err == nil {
		msg, inserted, err = m.send(ctx, conv, sender, body, clientMessageID, []any{a}, recordAuthorized)
	}
	if !inserted {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		// A lost commit response can look like a failed send. Keep any object the database references.
		var referenced bool
		checkErr := m.d.DB.QueryRow(cleanup, `select exists(select 1 from app.messages
			where conversation_id = $1 and attachments @> jsonb_build_array(jsonb_build_object('id', $2::text)))`, conv, a.ID).Scan(&referenced)
		if checkErr == nil && !referenced {
			checkErr = m.d.Storage.Delete(cleanup, key)
		}
		if checkErr != nil {
			slog.WarnContext(cleanup, "chat attachment cleanup failed", "err", checkErr)
		}
	}
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

// RecordUpload sends a file following the CRM record's access check.
func (m *Module) RecordUpload(w http.ResponseWriter, r *http.Request, conv, sender string, authorize func(context.Context) error) error {
	return m.upload(w, r, conv, sender, authorize, true)
}

// RecordDownload redirects an authorized CRM record request to the private object.
func (m *Module) RecordDownload(w http.ResponseWriter, r *http.Request, conv string) error {
	return m.downloadAttachment(w, r, conv, true)
}

// RecordSocket streams an authorized CRM conversation and rechecks access while open.
func (m *Module) RecordSocket(w http.ResponseWriter, r *http.Request, conv, account string, authorize func(context.Context) error) {
	m.stream(w, r, conv, account, authorize)
}

func (m *Module) studentDownload(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	conv, _, err := m.studentConv(r, p.AccountID)
	if err != nil {
		return err
	}
	return m.download(w, r, conv)
}

func (m *Module) staffDownload(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	conv := chi.URLParam(r, "id")
	if _, err := m.staffStudent(r.Context(), p, conv); err != nil {
		return err
	}
	return m.downloadAttachment(w, r, conv, r.Header.Get("Authorization") == "")
}

func (m *Module) download(w http.ResponseWriter, r *http.Request, conv string) error {
	return m.downloadAttachment(w, r, conv, false)
}

func (m *Module) downloadAttachment(w http.ResponseWriter, r *http.Request, conv string, redirect bool) error {
	id := chi.URLParam(r, "attachmentID")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	a := attachment{ID: id}
	err := m.d.DB.QueryRow(r.Context(), `
		select file->>'mime' from app.messages m
		cross join lateral jsonb_array_elements(m.attachments) file
		where m.conversation_id = $1 and file->>'id' = $2 limit 1`, conv, id).Scan(&a.MIME)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, ok := attachmentExtensions[a.MIME]; !ok {
		return httpx.ErrNotFound
	}
	url, err := m.d.Storage.PresignGet(r.Context(), a.key(conv), 2*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	w.Header().Set("Cache-Control", "no-store")
	if redirect {
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, url, http.StatusFound) //nolint:gosec // G710: url is our own storage's presigned link
		return nil
	}
	return httpx.OK(w, map[string]string{"url": url})
}
