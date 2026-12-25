package crm

// Files on a record's file fields (the tuition invoice, the flight ticket, the admission letter). Staff upload them
// on the dashboard card: the file is kept here (app.crm_files, object storage) and the record's field is saved with
// {"appFile": <id>, "name": <file name>}, first in our copy when it saves first, then sent to Bitrix24 as the file
// itself (ResolveAppFiles). Files on a field that isn't on the list for Bitrix24 stay here (kept.go). Bitrix24 answers with the id it gave the file (NoteFilesSent), so the card and the
// e-mails know which of the field's files are ours and read them from here, not from the portal.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// maxCRMFile: one file. An e-mail takes 40 MB in all after Base64, and Bitrix24 takes the file inside the update.
const maxCRMFile = 25 << 20

// FileView is one file of a file field, as the card shows it. ID is "app:<uuid>" for a file uploaded here, or
// "bx:<id>" for one Bitrix24 has from elsewhere (its name is only known when it's opened).
type FileView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Size       int64      `json:"size,omitempty"`
	UploadedAt *time.Time `json:"uploadedAt,omitempty"`
	// Pending: kept here, Bitrix24 doesn't have it yet.
	Pending bool `json:"pending,omitempty"`
	// Kept: it stays here, Bitrix24 never gets it (kept.go).
	Kept bool `json:"kept,omitempty"`
}

// appFileOf reads a field value that names a file uploaded here.
func appFileOf(v any) (id, name string, ok bool) {
	m, _ := v.(map[string]any)
	id = str(m["appFile"])
	return id, str(m["name"]), id != ""
}

type crmFile struct {
	ID, Field, Name, ContentType, Key string
	Size                              int64
	UploadedAt                        time.Time
	SentAt                            *time.Time
	BitrixID                          *int64
}

func recordFiles(ctx context.Context, q *pgxpool.Pool, et int, id int64) (map[string][]crmFile, error) {
	rows, err := q.Query(ctx, `select id::text, field, filename, content_type, object_key, size, uploaded_at, sent_at, bitrix_file_id
		from app.crm_files where entity_type_id = $1 and item_id = $2 order by uploaded_at, id`, et, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]crmFile{}
	for rows.Next() {
		var f crmFile
		if err := rows.Scan(&f.ID, &f.Field, &f.Name, &f.ContentType, &f.Key, &f.Size, &f.UploadedAt, &f.SentAt, &f.BitrixID); err != nil {
			return nil, err
		}
		out[f.Field] = append(out[f.Field], f)
	}
	return out, rows.Err()
}

// bitrixFileIDs: the ids of the files Bitrix24 shows in a file field ({id, url, urlMachine}, or a list of them).
func bitrixFileIDs(v any) []int64 {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	var out []int64
	for _, x := range list {
		m, _ := x.(map[string]any)
		if _, _, ours := appFileOf(m); m != nil && !ours && num(m["id"]) > 0 {
			out = append(out, num(m["id"]))
		}
	}
	return out
}

// fileViews: the field's files for the card. Bitrix24's links are never shown (they hold a token). kept: the field's
// files added here stay here.
func fileViews(multiple, kept bool, v any, ours []crmFile) []FileView {
	view := func(f crmFile, pending bool) FileView {
		at := f.UploadedAt
		return FileView{ID: "app:" + f.ID, Name: f.Name, Size: f.Size, UploadedAt: &at, Pending: pending && !kept, Kept: pending && kept}
	}
	out := []FileView{}
	for _, bx := range bitrixFileIDs(v) {
		fv := FileView{ID: "bx:" + strconv.FormatInt(bx, 10)}
		for _, f := range ours {
			if f.BitrixID != nil && *f.BitrixID == bx {
				fv = view(f, false)
			}
		}
		out = append(out, fv)
	}
	for _, f := range ours {
		if f.SentAt != nil {
			continue
		}
		if !multiple {
			out = out[:0] // a new file replaces the field's
		}
		out = append(out, view(f, true))
	}
	return out
}

// fileFieldViews puts the record's file fields into the card's values as FileView lists.
func (m *Module) fileFieldViews(ctx context.Context, p *Portal, et int, id int64, values map[string]any) error {
	var ours map[string][]crmFile
	for code, d := range p.Fields[strconv.Itoa(et)] {
		v, shown := values[code]
		if d.Type != "file" || !shown {
			continue
		}
		if ours == nil {
			var err error
			if ours, err = recordFiles(ctx, m.d.DB, et, id); err != nil {
				return err
			}
		}
		values[code] = fileViews(d.Multiple, FileStaysHere(et, code), v, ours[code])
	}
	return nil
}

// ResolveAppFiles turns the fields' files uploaded here into what Bitrix24 takes: ["name", "<base64>"]. A multiple
// field (Bitrix24 shows it as a list) keeps the files it has ({"id": n} each, read from Bitrix24 now) and gets the new
// one too. A file is only found on the record and field it was uploaded to. id is our number for the record; live
// reads it from Bitrix24 under Bitrix24's (Module.live, crmsync's Sync.LiveReader).
func ResolveAppFiles(ctx context.Context, d *deps.Deps, bx Reader, et int, id int64, fields map[string]any) (map[string]any, error) {
	var out, live map[string]any
	for code, v := range fields {
		fileID, _, ok := appFileOf(v)
		if !ok {
			continue
		}
		if FileStaysHere(et, code) {
			return nil, fmt.Errorf("crm file %s: field %s stays here, not sent to Bitrix24", fileID, code)
		}
		var key, name string
		err := d.DB.QueryRow(ctx, `select object_key, filename from app.crm_files
			where id::text = $1 and entity_type_id = $2 and item_id = $3 and field = $4`, fileID, et, id, code).Scan(&key, &name)
		if db.IsNoRows(err) {
			return nil, httpx.BadRequest("That file isn't on this record.")
		}
		if err != nil {
			return nil, err
		}
		b, err := d.Storage.Get(ctx, key, maxCRMFile)
		if err != nil {
			return nil, fmt.Errorf("crm file %s: %w", fileID, err)
		}
		if out == nil {
			out = maps.Clone(fields)
			var got struct {
				Item map[string]any `json:"item"`
			}
			if err := bx.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
				return nil, err
			}
			live = got.Item
		}
		upload := []any{name, base64.StdEncoding.EncodeToString(b)}
		if _, multiple := live[code].([]any); multiple {
			keep := []any{}
			for _, bx := range bitrixFileIDs(live[code]) {
				keep = append(keep, map[string]any{"id": bx})
			}
			out[code] = append(keep, upload)
		} else {
			out[code] = upload
		}
	}
	if out == nil {
		return fields, nil
	}
	return out, nil
}

// NoteFilesSent: Bitrix24 has the fields' files uploaded here; its answer (the record after the update) gives each its
// id there. A file it didn't answer for is still marked sent, so it no longer shows as waiting.
func NoteFilesSent(ctx context.Context, d *deps.Deps, et int, id int64, fields map[string]any, after map[string]any) {
	for code, v := range fields {
		fileID, _, ok := appFileOf(v)
		if !ok {
			continue
		}
		var bx *int64
		var known []int64
		rows, err := d.DB.Query(ctx, `select bitrix_file_id from app.crm_files where entity_type_id = $1 and item_id = $2 and field = $3 and bitrix_file_id is not null`, et, id, code)
		if err == nil {
			for rows.Next() {
				var n int64
				if rows.Scan(&n) == nil {
					known = append(known, n)
				}
			}
			rows.Close()
		}
		// The new file is the one Bitrix24 shows that we didn't know yet: the field's only file, or the last new one.
		for _, n := range bitrixFileIDs(after[code]) {
			if !slices.Contains(known, n) {
				x := n
				bx = &x
			}
		}
		if _, err := d.DB.Exec(ctx, `update app.crm_files set sent_at = now(), bitrix_file_id = coalesce($2, bitrix_file_id) where id::text = $1`, fileID, bx); err != nil {
			logWarn(ctx, "crm: file sent", err)
		}
	}
}

// storeCRMFile keeps a file here for a record's field; more, when given, runs in the same transaction.
func (m *Module) storeCRMFile(ctx context.Context, et int, id int64, field, name, contentType string, data []byte, more func(tx pgx.Tx) error) (fileID, key string, err error) {
	key = storage.Key("crm-files", fmt.Sprintf("%d-%d", et, id), name)
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
		return "", "", httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be uploaded right now.")
	}
	fileID = uuid.NewString()
	var by any
	if a := actualFrom(ctx).AccountID; a != "" {
		by = a
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.crm_files (id, entity_type_id, item_id, field, filename, content_type, size, object_key, uploaded_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, fileID, et, id, field, name, contentType, len(data), key, by); err != nil || more == nil {
			return err
		}
		return more(tx)
	})
	if err != nil {
		_ = m.d.Storage.Delete(ctx, key)
		return "", "", err
	}
	return fileID, key, nil
}

// putRecordFile keeps a file here and puts it in the record's field, as a change to the record. For a field whose
// files go to Bitrix24.
func (m *Module) putRecordFile(ctx context.Context, portal *Portal, et int, id int64, field, name, contentType string, data []byte) (string, *writeResult, error) {
	fileID, key, err := m.storeCRMFile(ctx, et, id, field, name, contentType, data, nil)
	if err != nil {
		return "", nil, err
	}
	res, err := m.writeRecord(ctx, portal, et, id, map[string]any{field: map[string]any{"appFile": fileID, "name": name}}, "", writeOpts{saveFirst: true})
	if err != nil {
		// Nothing points at it: neither the record here nor Bitrix24 has it.
		_, _ = m.d.DB.Exec(ctx, `delete from app.crm_files where id::text = $1`, fileID)
		_ = m.d.Storage.Delete(ctx, key)
		return "", nil, err
	}
	return fileID, res, nil
}

/* ───────────── routes ───────────── */

// POST /admin/v1/crm/record/{et}/{id}/file/{field} (multipart "file") → the file is kept here and put in the field,
// as a change to the record (saved first where the record saves first, else sent to Bitrix24 now). A field whose files
// stay here (kept.go) only gets the file.
func (m *Module) uploadFile(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	field := chi.URLParam(r, "field")
	portal := m.portalNow(ctx, false).Portal
	d := portal.Fields[strconv.Itoa(et)][field]
	if d == nil || d.Type != "file" || HiddenFor(portal, personaFrom(ctx), et)[field] {
		return httpx.NewError(http.StatusBadRequest, "bad_fields", "Files can't be added to that field here.")
	}
	if !storage.Configured(m.d.Storage) {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be uploaded right now.")
	}
	kept := FileStaysHere(et, field)
	var title string
	if kept {
		// The record itself doesn't change, so writeRecord's check on who may change it is made here.
		it, ref, err := m.ownItem(ctx, et, id)
		if err != nil {
			return err
		}
		if !CanEdit(personaFrom(ctx), ref) {
			return errCantEdit
		}
		title = str(it["title"])
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCRMFile+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "The file is over 25 MB.")
		}
		return httpx.BadRequest("expected a multipart file")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, header, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxCRMFile+1))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return httpx.BadRequest("file is empty or unreadable")
	}
	if len(data) > maxCRMFile {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "The file is over 25 MB.")
	}
	contentType := http.DetectContentType(data)
	if !fileTypeAllowed(contentType) {
		return httpx.NewError(http.StatusUnsupportedMediaType, "unsupported_file", "That kind of file can't be added.")
	}
	name := cleanFileName(header.Filename)
	if kept {
		fileID, _, err := m.storeCRMFile(ctx, et, id, field, name, contentType, data, func(tx pgx.Tx) error {
			return m.logTx(ctx, tx, "update", et, id, LogData{Title: title, Changes: []Change{{Code: field, Label: d.Label, After: name}}, Via: "person"})
		})
		if err != nil {
			return err
		}
		m.Bump(et)
		at := time.Now()
		return httpx.OK(w, map[string]any{"ok": true, "via": "person",
			"file": FileView{ID: "app:" + fileID, Name: name, Size: int64(len(data)), UploadedAt: &at, Kept: true}})
	}
	fileID, res, err := m.putRecordFile(ctx, portal, et, id, field, name, contentType, data)
	if err != nil {
		return err
	}
	ours, err := recordFiles(ctx, m.d.DB, et, id)
	if err != nil {
		return err
	}
	var sent *crmFile
	for i, f := range ours[field] {
		if f.ID == fileID {
			sent = &ours[field][i]
		}
	}
	out := FileView{ID: "app:" + fileID, Name: name, Size: int64(len(data))}
	if sent != nil {
		at := sent.UploadedAt
		out.UploadedAt, out.Pending = &at, sent.SentAt == nil
	}
	return httpx.OK(w, map[string]any{"ok": true, "file": out, "via": res.Via})
}

// GET /admin/v1/crm/record/{et}/{id}/file/{field}/{fileID} → the file itself ("app:<uuid>" from here, "bx:<id>" from
// Bitrix24, read through the API so its link never reaches the browser).
func (m *Module) downloadFile(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	field, fileID := chi.URLParam(r, "field"), chi.URLParam(r, "fileID")
	portal := m.portalNow(ctx, false).Portal
	if d := portal.Fields[strconv.Itoa(et)][field]; d == nil || d.Type != "file" || HiddenFor(portal, personaFrom(ctx), et)[field] {
		return httpx.ErrNotFound
	}
	it, ref, err := m.pageItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !CanRead(personaFrom(ctx), ref) {
		return errCantOpen
	}
	var data []byte
	var name, contentType string
	switch {
	case strings.HasPrefix(fileID, "app:"):
		var key string
		err := m.d.DB.QueryRow(ctx, `select object_key, filename, content_type from app.crm_files
			where id::text = $1 and entity_type_id = $2 and item_id = $3 and field = $4`, strings.TrimPrefix(fileID, "app:"), et, id, field).Scan(&key, &name, &contentType)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if data, err = m.d.Storage.Get(ctx, key, maxCRMFile); err != nil {
			return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be opened right now.")
		}
	case strings.HasPrefix(fileID, "bx:"):
		want, _ := strconv.ParseInt(strings.TrimPrefix(fileID, "bx:"), 10, 64)
		if want <= 0 || !slices.Contains(bitrixFileIDs(it[field]), want) {
			return httpx.ErrNotFound
		}
		if data, name, contentType, err = m.bitrixFile(ctx, et, id, field, want); err != nil {
			return bitrixUnavailable(err)
		}
	default:
		return httpx.ErrNotFound
	}
	m.logAction(ctx, "file.open", et, id, LogData{Title: str(it["title"]), Changes: []Change{{Code: field, Label: portal.Fields[strconv.Itoa(et)][field].Label, After: name}}})
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mimeAttachment(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, err = w.Write(data) //nolint:gosec // G705: sent as an attachment with nosniff, never shown as a page
	return err
}

// bitrixFile is a file Bitrix24 has on the record's field. The first time it is opened (or attached to an e-mail) it
// is read from Bitrix24 and kept here (app.crm_files, sent: Bitrix24 has it), so later opens don't ask Bitrix24.
func (m *Module) bitrixFile(ctx context.Context, et int, id int64, field string, bxID int64) (data []byte, name, contentType string, err error) {
	var key string
	err = m.d.DB.QueryRow(ctx, `select object_key, filename, content_type from app.crm_files
		where entity_type_id = $1 and item_id = $2 and field = $3 and bitrix_file_id = $4 and sent_at is not null
		order by uploaded_at desc limit 1`, et, id, field, bxID).Scan(&key, &name, &contentType)
	if err == nil {
		if data, err = m.d.Storage.Get(ctx, key, maxCRMFile); err == nil {
			return data, name, contentType, nil
		}
		slog.WarnContext(ctx, "crm: kept file unreadable, asking Bitrix24", "et", et, "id", id, "err", err)
	} else if !db.IsNoRows(err) {
		return nil, "", "", err
	}
	link, err := m.bitrixFileLink(ctx, et, id, field, bxID)
	if err != nil {
		return nil, "", "", err
	}
	if data, name, err = m.portalFile(ctx, link); err != nil {
		return nil, "", "", err
	}
	contentType = http.DetectContentType(data)
	if name = cleanFileName(name); name == "" || name == "file" {
		name = "file-" + strconv.FormatInt(bxID, 10)
	}
	m.keepBitrixFile(ctx, et, id, field, bxID, data, name, contentType)
	return data, name, contentType, nil
}

// keepBitrixFile stores a file read from Bitrix24. Best effort: without it the next open asks Bitrix24 again.
func (m *Module) keepBitrixFile(ctx context.Context, et int, id int64, field string, bxID int64, data []byte, name, contentType string) {
	if m.d.Storage == nil {
		return
	}
	key := storage.Key("crm-files", fmt.Sprintf("%d-%d", et, id), name)
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
		slog.WarnContext(ctx, "crm: Bitrix24 file not kept", "et", et, "id", id, "err", err)
		return
	}
	tag, err := m.d.DB.Exec(ctx, `insert into app.crm_files (id, entity_type_id, item_id, field, filename, content_type, size, object_key, sent_at, bitrix_file_id)
		select $1, $2, $3, $4, $5, $6, $7, $8, now(), $9
		where not exists (select 1 from app.crm_files where entity_type_id = $2 and item_id = $3 and field = $4 and bitrix_file_id = $9)`,
		uuid.NewString(), et, id, field, name, contentType, len(data), key, bxID)
	if err != nil || tag.RowsAffected() == 0 {
		_ = m.d.Storage.Delete(ctx, key) // kept already (another open got there first), or not recorded
	}
	if err != nil {
		slog.WarnContext(ctx, "crm: Bitrix24 file not recorded", "et", et, "id", id, "err", err)
	}
}

// bitrixFileLink reads the field's file link from Bitrix24 now (its links expire).
func (m *Module) bitrixFileLink(ctx context.Context, et int, id int64, field string, fileID int64) (string, error) {
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := m.live().Call(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
		return "", err
	}
	list, ok := got.Item[field].([]any)
	if !ok {
		list = []any{got.Item[field]}
	}
	for _, x := range list {
		if f, _ := x.(map[string]any); f != nil && num(f["id"]) == fileID {
			return str(f["urlMachine"]), nil
		}
	}
	return "", errors.New("the file is no longer on the record in Bitrix24")
}

// fileTypeAllowed: anything but what a browser would run as a page.
func fileTypeAllowed(contentType string) bool {
	ct := strings.SplitN(contentType, ";", 2)[0]
	return ct != "text/html" && ct != "text/xml" && ct != "image/svg+xml"
}

func cleanFileName(s string) string {
	name := path.Base(strings.ReplaceAll(s, "\\", "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' {
			return -1
		}
		return r
	}, name))
	for utf8.RuneCountInString(name) > 150 {
		_, size := utf8.DecodeLastRuneInString(strings.TrimSuffix(name, path.Ext(name)))
		ext := path.Ext(name)
		name = strings.TrimSuffix(name, ext)
		name = name[:len(name)-size] + ext
	}
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	return name
}

func mimeAttachment(name string) string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": name})
}
