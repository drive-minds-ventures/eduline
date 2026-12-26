package storage

// Sealed encrypts students' files before they reach the bucket (AES-256-GCM, a key only the server has), so whoever
// reads the bucket, its provider included, reads nothing. On only when FILE_ENCRYPTION_KEY is set.
//
//   - Files the server stores (chat, contracts, receipts, card files) are sealed as they are written.
//   - The student app sends documents straight to the bucket with a presigned link, which can't seal: the server seals
//     them right after (Seal, a job the document's completion queues). Until then they are there as sent.
//   - Files from before the key stay as they are and still open: a sealed object starts with sealMagic.
//   - The bucket's own links would hand out sealed bytes, so these files are downloaded through the server: PresignGet
//     answers PublicURL + LinkPath + <token>, a short-lived link only the server can make (ServeLink).
//
// Losing the key loses the files: it is as important as the database's backup.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/sealbox"
)

// LinkPath is where the API serves sealed files (server.go).
const LinkPath = "/v1/file/"

// maxSealed: a file is sealed whole, in memory. The largest allowed in these folders is the staff chat's 50 MB.
const maxSealed = 51 << 20

const sealMagic = "EDLSEAL1"

// sealedFolders are the bucket's folders with students' and staff's private files. Left out: post pictures and school
// pages (not secret) and the staff's shared folders (files/), whose access is their owners' business.
var sealedFolders = []string{"students", "crm-files", "chat", "team-chat", "contracts", "documents", "kt-receipts", "kt-sheets", "service-receipts", "social"}

func sealsFolder(key string) bool {
	top, _, _ := strings.Cut(key, "/")
	return slices.Contains(sealedFolders, top) || strings.HasSuffix(top, "-proofs") // finance's receipts: <mode>-proofs
}

type Sealed struct {
	Store
	files, links *sealbox.Box
	public       string
}

// NewSealed wraps store, or returns it as it is when key is empty.
func NewSealed(store Store, key, publicURL string) (Store, error) {
	if key == "" || !Configured(store) {
		return store, nil
	}
	files, err := sealbox.New(key, "files")
	if err != nil {
		return nil, fmt.Errorf("FILE_ENCRYPTION_KEY: %w", err)
	}
	links, err := sealbox.New(key, "file links")
	if err != nil {
		return nil, fmt.Errorf("FILE_ENCRYPTION_KEY: %w", err)
	}
	return &Sealed{Store: store, files: files, links: links, public: strings.TrimRight(publicURL, "/")}, nil
}

// pack: magic, then sealed(2 bytes' length of the content type, the content type, the file). The key is bound in, so a
// sealed file can't be passed off as another.
func (s *Sealed) pack(key, contentType string, data []byte) []byte {
	if len(contentType) > 200 {
		contentType = ""
	}
	plain := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(contentType)+len(data)), uint16(len(contentType))) //nolint:gosec // G115: at most 200
	plain = append(append(plain, contentType...), data...)
	return append([]byte(sealMagic), s.files.Seal(plain, []byte(key))...)
}

func (s *Sealed) unpack(key string, b []byte) (contentType string, data []byte, err error) {
	plain, err := s.files.Open(b[len(sealMagic):], []byte(key))
	if err != nil || len(plain) < 2 {
		return "", nil, errors.New("storage: this file was sealed with another key")
	}
	n := 2 + int(binary.BigEndian.Uint16(plain))
	if len(plain) < n {
		return "", nil, errors.New("storage: broken sealed file")
	}
	return string(plain[2:n]), plain[n:], nil
}

func isSealed(b []byte) bool { return bytes.HasPrefix(b, []byte(sealMagic)) }

func (s *Sealed) Put(ctx context.Context, key string, content io.Reader, size int64, contentType string) error {
	return s.put(ctx, key, content, size, contentType, nil)
}

func (s *Sealed) PutWithMeta(ctx context.Context, key string, content io.Reader, size int64, contentType string, meta map[string]string) error {
	return s.put(ctx, key, content, size, contentType, meta)
}

func (s *Sealed) put(ctx context.Context, key string, content io.Reader, size int64, contentType string, meta map[string]string) error {
	if !sealsFolder(key) {
		return s.Store.PutWithMeta(ctx, key, content, size, contentType, meta)
	}
	data, err := readMax(content, maxSealed)
	if err != nil {
		return err // never stored unsealed because it was too large
	}
	b := s.pack(key, contentType, data)
	return s.Store.PutWithMeta(ctx, key, bytes.NewReader(b), int64(len(b)), "application/octet-stream", meta)
}

// SealObject seals a file that was sent straight to the bucket. Safe to run again; ErrNotFound when it is gone.
func (s *Sealed) SealObject(ctx context.Context, key string) error {
	if !sealsFolder(key) {
		return nil
	}
	rc, info, err := s.Store.Open(ctx, key)
	if err != nil {
		return err
	}
	defer rc.Close()
	data, err := readMax(rc, maxSealed)
	if err != nil || isSealed(data) {
		return err
	}
	b := s.pack(key, info.ContentType, data)
	return s.Store.Put(ctx, key, bytes.NewReader(b), int64(len(b)), "application/octet-stream")
}

// SealObject seals key in store when it encrypts files (Sealed), and does nothing otherwise.
func SealObject(ctx context.Context, store Store, key string) error {
	if s, ok := store.(*Sealed); ok {
		return s.SealObject(ctx, key)
	}
	return nil
}

func (s *Sealed) Get(ctx context.Context, key string, max int64) ([]byte, error) {
	if !sealsFolder(key) {
		return s.Store.Get(ctx, key, max)
	}
	b, err := s.Store.Get(ctx, key, max+1024) // the seal adds under 300 bytes
	if err != nil {
		return nil, err
	}
	if isSealed(b) {
		if _, b, err = s.unpack(key, b); err != nil {
			return nil, err
		}
	}
	return readMax(bytes.NewReader(b), max)
}

func (s *Sealed) Open(ctx context.Context, key string) (io.ReadSeekCloser, ObjectInfo, error) {
	rc, info, err := s.Store.Open(ctx, key)
	if err != nil || !sealsFolder(key) {
		return rc, info, err
	}
	head := make([]byte, len(sealMagic))
	if _, err := io.ReadFull(rc, head); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		_ = rc.Close()
		return nil, ObjectInfo{}, err
	}
	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		_ = rc.Close()
		return nil, ObjectInfo{}, err
	}
	if !isSealed(head) {
		return rc, info, nil
	}
	defer rc.Close()
	b, err := readMax(rc, maxSealed+1024)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	typ, data, err := s.unpack(key, b)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	return readSeekCloser{bytes.NewReader(data)}, ObjectInfo{Size: int64(len(data)), ModTime: info.ModTime, ContentType: typ}, nil
}

func (s *Sealed) Size(ctx context.Context, key string) (int64, error) {
	if !sealsFolder(key) {
		return s.Store.Size(ctx, key)
	}
	rc, info, err := s.Open(ctx, key)
	if err != nil {
		return 0, err
	}
	return info.Size, rc.Close()
}

/* ───────────── Links ───────────── */

type link struct {
	Key     string `json:"k"`
	Type    string `json:"t,omitempty"`
	Expires int64  `json:"e"`
}

func (s *Sealed) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	return s.PresignGetWithType(ctx, key, ttl, "")
}

func (s *Sealed) PresignGetWithType(ctx context.Context, key string, ttl time.Duration, contentType string) (string, error) {
	if !sealsFolder(key) {
		return s.Store.PresignGetWithType(ctx, key, ttl, contentType)
	}
	b, err := json.Marshal(link{Key: key, Type: contentType, Expires: time.Now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	return s.public + LinkPath + base64.RawURLEncoding.EncodeToString(s.links.Seal(b, nil)), nil
}

// showable: what a browser may open from our address. Anything else is downloaded: a page or an SVG sent as a document
// must not run as ours.
func showable(contentType string) bool {
	t, _, _ := mime.ParseMediaType(contentType)
	return t == "application/pdf" || t == "text/plain" || strings.HasPrefix(t, "audio/") || strings.HasPrefix(t, "video/") ||
		(strings.HasPrefix(t, "image/") && t != "image/svg+xml")
}

// ServeLink answers GET LinkPath + token. The token is the permission: only the server can make one, it names one file
// and lasts minutes, like the bucket's own presigned links.
func ServeLink(w http.ResponseWriter, r *http.Request, store Store, token string) error {
	s, ok := store.(*Sealed)
	if !ok {
		return ErrNotFound
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return ErrNotFound
	}
	plain, err := s.links.Open(raw, nil)
	if err != nil {
		return ErrNotFound
	}
	var l link
	if err := json.Unmarshal(plain, &l); err != nil || time.Now().Unix() > l.Expires {
		return ErrNotFound
	}
	rc, info, err := s.Open(r.Context(), l.Key)
	if err != nil {
		return err
	}
	defer rc.Close()
	typ := l.Type
	if typ == "" {
		typ = info.ContentType
	}
	if typ == "" || typ == "application/octet-stream" {
		typ = mime.TypeByExtension(path.Ext(l.Key))
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	if showable(typ) {
		h.Set("Content-Type", typ)
		h.Set("Content-Disposition", "inline")
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "file" + path.Ext(l.Key)}))
	}
	// A large file on a slow phone takes longer than the API's usual answer.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.WarnContext(r.Context(), "storage: write deadline", "err", err)
	}
	http.ServeContent(w, r, "", info.ModTime, rc)
	return nil
}
