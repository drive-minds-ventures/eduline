// Package documents — the student's document box: what their current Bitrix24 stage still needs
// (checklist.go) and the files they've uploaded for it. Files go to our S3 bucket; staff tick the line in
// Bitrix24 once they've checked the document. Owner: Bel.
package documents

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// MaxSize is the largest file the app may upload (the picker refuses bigger ones first).
const MaxSize = 10 << 20

var allowedExt = map[string]bool{".pdf": true, ".jpg": true, ".jpeg": true, ".png": true, ".heic": true, ".webp": true}

type Module struct {
	d *deps.Deps
	// items reads the student's smart-process items, found by their contact. A field so tests can replace it.
	items func(ctx context.Context, contactID int64) ([]bxItem, error)
}

func New(d *deps.Deps) *Module {
	m := &Module{d: d}
	m.items = m.bitrixItems
	return m
}

func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/documents", httpx.H(m.list))
		r.Post("/documents/uploads", httpx.H(m.startUpload))
		r.Post("/documents/{id}/complete", httpx.H(m.complete))
		r.Get("/documents/{id}/file", httpx.H(m.fileURL))
		r.Delete("/documents/{id}", httpx.H(m.remove))
	})
}

func (m *Module) AdminRoutes(chi.Router) {}

/* ───────────── list ───────────── */

type fileOut struct {
	ID         string     `json:"id"`
	Filename   string     `json:"filename"`
	SizeBytes  *int64     `json:"sizeBytes"`
	UploadedAt *time.Time `json:"uploadedAt"`
}

type lineOut struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Section  string    `json:"section"`
	Received bool      `json:"received"`
	Files    []fileOut `json:"files"`
}

type groupOut struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Stage string    `json:"stage"`
	Items []lineOut `json:"items"`
}

type listOut struct {
	Linked bool       `json:"linked"`
	Groups []groupOut `json:"groups"`
	// Lines with neither a staff tick nor an uploaded file: the badge on the box icon.
	Outstanding int `json:"outstanding"`
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	files, err := m.files(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	groups, linked, err := m.checklist(r.Context(), p.AccountID, files)
	if err != nil {
		return err
	}
	out := listOut{Linked: linked, Groups: []groupOut{}}
	for _, g := range groups {
		og := groupOut{ID: g.ID, Title: g.Title, Stage: g.Stage, Items: []lineOut{}}
		for _, l := range g.Lines {
			ol := lineOut{ID: l.ID, Label: l.Label, Section: l.Section, Received: l.Received, Files: files[l.ID]}
			if ol.Files == nil {
				ol.Files = []fileOut{}
			}
			if !ol.Received && len(ol.Files) == 0 {
				out.Outstanding++
			}
			og.Items = append(og.Items, ol)
		}
		out.Groups = append(out.Groups, og)
	}
	return httpx.OK(w, out)
}

// checklist is the student's list: the Bitrix24 checklist of their open items, or the app's own step 3/4
// list while Bitrix24 has none yet (applist.go). When the Bitrix24 list has taken over, app lines the student
// already sent files for stay visible (files: line id → uploads; nil hides them).
// linked=false: no deal yet (or Bitrix24 isn't set up here).
func (m *Module) checklist(ctx context.Context, studentID string, files map[string][]fileOut) ([]Group, bool, error) {
	var group, applyFrom *string
	var dealID, contactID *int64
	var onStep3 bool
	err := m.d.DB.QueryRow(ctx, `select group_id, apply_from, bitrix_deal_id, bitrix_contact_id,
		  coalesce(demo_journey_step >= 3, false)
		  or exists (select 1 from app.student_forms f where f.student_id = s.account_id)
		  or exists (select 1 from app.student_school_choices c where c.student_id = s.account_id)
		from app.students s where account_id = $1`, studentID).
		Scan(&group, &applyFrom, &dealID, &contactID, &onStep3)
	if err != nil && !db.IsNoRows(err) {
		return nil, false, err
	}
	var groups []Group
	linked := dealID != nil && m.d.Bitrix.Configured()
	if linked && contactID != nil {
		items, err := m.items(ctx, *contactID)
		if err != nil {
			slog.ErrorContext(ctx, "documents: bitrix items", "contact", *contactID, "err", err)
			return nil, true, httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
		}
		groups = loadIndex().checklist(items)
	}
	// The app's own list belongs to step 3 ("Мэдээлэл ба бичиг баримт"): before the student has chosen a school
	// or opened the form, it would ask for visa papers out of nowhere. Files already sent still show.
	app := appChecklist(deref(group), deref(applyFrom))
	if app != nil && !onStep3 {
		app = sentOnly(app, files)
	}
	switch {
	case app == nil:
	case len(groups) == 0:
		groups = append(groups, *app)
	default:
		kept := app.Lines[:0]
		for _, l := range app.Lines {
			if len(files[l.ID]) > 0 {
				kept = append(kept, l)
			}
		}
		if len(kept) > 0 {
			app.Lines, app.Title = kept, "Өмнө илгээсэн"
			groups = append(groups, *app)
		}
	}
	return groups, linked, nil
}

// sentOnly keeps the lines the student already sent files for; nil when there are none.
func sentOnly(g *Group, files map[string][]fileOut) *Group {
	kept := []Requirement{}
	for _, l := range g.Lines {
		if len(files[l.ID]) > 0 {
			kept = append(kept, l)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	out := *g
	out.Lines = kept
	return &out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// bitrixItems: one uncached batch (staff tick lines while the student watches), one list per smart process.
// The items are found by the student's contact: deals and smart-process items share the contact and are not
// linked by parentId2 (docs/bitrix-architecture/bitrix24-dev-dictionary.md §3), and 1042 refuses that filter.
// Only items in a working stage count (checklist.go), so an old deal's closed items stay out. A smart process
// that answers with an error is logged and left out, so one bad list doesn't empty the whole box; only a
// failed batch is an error.
func (m *Module) bitrixItems(ctx context.Context, contactID int64) ([]bxItem, error) {
	ix := loadIndex()
	cmds := map[string]bitrix.Cmd{}
	for _, et := range checklistTypes {
		sel := append([]string{"id", "title", "stageId", "categoryId"}, ix.codesByET[et]...)
		cmds[fmt.Sprint(et)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
			"entityTypeId": et, "filter": map[string]any{"contactId": contactID}, "select": sel, "useOriginalUfNames": "Y"}}
	}
	res, err := m.d.Bitrix.Batch(ctx, cmds)
	if err != nil {
		return nil, err
	}
	var out []bxItem
	for _, et := range checklistTypes {
		if msg := res.Errors[fmt.Sprint(et)]; msg != "" {
			slog.ErrorContext(ctx, "documents: bitrix items", "entityTypeId", et, "contact", contactID, "err", msg)
			continue
		}
		out = append(out, decodeItems(et, res.Results[fmt.Sprint(et)])...)
	}
	return out, nil
}

func (m *Module) files(ctx context.Context, studentID string) (map[string][]fileOut, error) {
	rows, err := m.d.DB.Query(ctx, `select id, requirement, filename, size_bytes, uploaded_at from app.student_documents
		where student_id = $1 and status = 'uploaded' and deleted_at is null order by uploaded_at`, studentID)
	if err != nil {
		return nil, err
	}
	out := map[string][]fileOut{}
	for rows.Next() {
		var f fileOut
		var req string
		if err := rows.Scan(&f.ID, &req, &f.Filename, &f.SizeBytes, &f.UploadedAt); err != nil {
			return nil, err
		}
		out[req] = append(out[req], f)
	}
	return out, rows.Err()
}

/* ───────────── upload: presign → PUT to the bucket → complete ───────────── */

// POST /v1/documents/uploads {"requirement","filename","contentType","sizeBytes"} → {id, url, headers}
func (m *Module) startUpload(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Requirement string `json:"requirement"`
		Filename    string `json:"filename"`
		ContentType string `json:"contentType"`
		SizeBytes   int64  `json:"sizeBytes"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Filename = strings.TrimSpace(path.Base(strings.ReplaceAll(in.Filename, `\`, "/")))
	if in.Filename == "" || in.Filename == "." || len(in.Filename) > 200 {
		return httpx.BadRequest("filename is required (max 200 characters)")
	}
	if !allowedExt[strings.ToLower(path.Ext(in.Filename))] {
		return httpx.BadRequest("only PDF or image files (pdf, jpg, png, heic, webp)")
	}
	if in.SizeBytes > MaxSize {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "too_large", "max 10 MB")
	}
	// The line must be on the student's own, current checklist.
	groups, _, err := m.checklist(r.Context(), p.AccountID, nil)
	if err != nil {
		return err
	}
	label := ""
	for _, g := range groups {
		for _, l := range g.Lines {
			if l.ID == in.Requirement {
				label = l.Label
			}
		}
	}
	if label == "" {
		return httpx.NewError(http.StatusUnprocessableEntity, "unknown_requirement", "This document isn't on your list.")
	}

	key := storage.Key("students", p.AccountID, in.Filename)
	url, err := m.d.Storage.PresignPut(r.Context(), key, 15*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	var id string
	if err := m.d.DB.QueryRow(r.Context(), `insert into app.student_documents (student_id, requirement, label, object_key, filename, content_type)
		values ($1, $2, $3, $4, $5, $6) returning id`, p.AccountID, in.Requirement, label, key, in.Filename, in.ContentType).Scan(&id); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"id": id, "url": url, "method": "PUT"})
}

// POST /v1/documents/{id}/complete: the app finished the PUT. We check the object is really there.
func (m *Module) complete(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	id := chi.URLParam(r, "id")
	var key, req, label, status string
	err := m.d.DB.QueryRow(r.Context(), `select object_key, requirement, label, status from app.student_documents
		where id = $1 and student_id = $2 and deleted_at is null`, id, p.AccountID).Scan(&key, &req, &label, &status)
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "uploaded" {
		return httpx.OK(w, map[string]any{"id": id, "status": status})
	}
	size, err := m.d.Storage.Size(r.Context(), key)
	if err != nil {
		return httpx.NewError(http.StatusConflict, "not_uploaded", "The file hasn't reached storage yet.")
	}
	if size > MaxSize {
		_ = m.d.Storage.Delete(r.Context(), key)
		_, _ = m.d.DB.Exec(r.Context(), `update app.student_documents set deleted_at = now() where id = $1`, id)
		return httpx.NewError(http.StatusRequestEntityTooLarge, "too_large", "max 10 MB")
	}
	if err := pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `update app.student_documents set status = 'uploaded', size_bytes = $2, uploaded_at = now()
			where id = $1`, id, size); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.AccountID, "document.upload", id, map[string]any{"requirement": req, "label": label, "size": size})
	}); err != nil {
		return err
	}
	// TODO(Bel): tell the consultant in Bitrix24. Planned: a timeline comment on the smart-process item
	// (crm.timeline.comment.add, ENTITY_TYPE "dynamic_<et>") with the label and a link to the file in the
	// staff dashboard, which presigns a fresh URL on open. Not the presigned URL itself: it expires in
	// minutes and would leak the file to anyone who sees the comment. Don't write the yes/no field: ticking
	// it is the staff's "checked and accepted", and some of these fields are watched by triggers.
	return httpx.OK(w, map[string]any{"id": id, "status": "uploaded"})
}

// GET /v1/documents/{id}/file → {url}: a short-lived link to view the student's own file.
func (m *Module) fileURL(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var key string
	err := m.d.DB.QueryRow(r.Context(), `select object_key from app.student_documents
		where id = $1 and student_id = $2 and status = 'uploaded' and deleted_at is null`, chi.URLParam(r, "id"), p.AccountID).Scan(&key)
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	url, err := m.d.Storage.PresignGet(r.Context(), key, 5*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	return httpx.OK(w, map[string]string{"url": url})
}

// DELETE /v1/documents/{id}: the student takes a wrong file back. Soft delete; the object is removed.
func (m *Module) remove(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	id := chi.URLParam(r, "id")
	var key string
	err := pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `update app.student_documents set deleted_at = now()
			where id = $1 and student_id = $2 and deleted_at is null returning object_key`, id, p.AccountID).Scan(&key); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.AccountID, "document.delete", id, nil)
	})
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := m.d.Storage.Delete(r.Context(), key); err != nil {
		slog.WarnContext(r.Context(), "documents: delete object", "key", key, "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// isBadUUID: a malformed id in the path is a 404, not a 500.
func isBadUUID(err error) bool {
	return err != nil && !errors.Is(err, pgx.ErrNoRows) && strings.Contains(err.Error(), "invalid input syntax for type uuid")
}
