// Package documents — the student's document box: what their current Bitrix24 stage still needs
// (checklist.go) and the files they've uploaded for it. Files go to our S3 bucket; staff tick the line in
// Bitrix24 once they've checked the document. Owner: Bel.
package documents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/consent"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// MaxSize is the largest file the app may upload (the picker refuses bigger ones first).
const MaxSize = 10 << 20

var allowedExt = map[string]bool{".pdf": true, ".jpg": true, ".jpeg": true, ".png": true, ".heic": true, ".webp": true}

type Module struct {
	d   *deps.Deps
	crm bitrix.Reader // our copy of the CRM where it can answer, else Bitrix24
	// items reads the student's smart-process items, found by their contact. A field so tests can replace it.
	items func(ctx context.Context, contactID int64) ([]bxItem, error)
	tell  *crm.Activity // tells the consultant what the student sent
	gate  *consent.Gate // identity documents of someone under 18 wait for a parent
}

func New(d *deps.Deps, bx bitrix.Reader, tell *crm.Activity, gate *consent.Gate) *Module {
	m := &Module{d: d, crm: bx, tell: tell, gate: gate}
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

type BoxFile struct {
	stale      bool
	Verified   bool       `json:"verified"`
	ID         string     `json:"id"`
	Filename   string     `json:"filename"`
	SizeBytes  *int64     `json:"sizeBytes"`
	UploadedAt *time.Time `json:"uploadedAt"`
}

type BoxLine struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Section   string    `json:"section"`
	Received  bool      `json:"received"`
	Files     []BoxFile `json:"files"`
	Detail    string    `json:"detail"`
	NeededFor []string  `json:"neededFor"`
	Optional  bool      `json:"optional"`
	// Requested: a consultant asked for it and no file has come since (app.document_requests).
	Requested bool `json:"requested"`
}

type BoxGroup struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Stage string `json:"stage"`
	Hint  string `json:"hint"`
	Later bool   `json:"later"`
	// Past: its time is over. Only the dashboard gets such a group with lines the student never sent.
	Past  bool      `json:"past"`
	Items []BoxLine `json:"items"`
}

type Box struct {
	Checklist crm.Checklist `json:"checklist"`
	Linked    bool          `json:"linked"`
	Groups    []BoxGroup    `json:"groups"`
	// Lines with neither a staff tick nor an uploaded file, leaving out optional lines and later groups: the badge
	// on the box icon.
	Outstanding int `json:"outstanding"`
}

// PapersMissing is Outstanding without the payment receipts: sending the forms doesn't wait for a payment.
func (b Box) PapersMissing() int {
	n := b.Outstanding
	for _, g := range b.Groups {
		if !strings.HasSuffix(g.ID, receiptSuffix) || g.Past {
			continue
		}
		for _, l := range g.Items {
			if !l.Optional && !l.Received && len(l.Files) == 0 {
				n--
			}
		}
	}
	return n
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	out, err := m.Box(r.Context(), auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// Box is a student's document box as the app shows it: GET /v1/documents, and the dashboard's student card
// (crm/app.go), so staff see the same groups, lines and files as the student.
func (m *Module) Box(ctx context.Context, studentID string) (Box, error) {
	return m.buildBox(ctx, studentID, false, false)
}

// StaffBox is the student's box and, marked past, the lines they never sent for a stage that is over, so staff can
// still ask for one. cumulative includes previous and upcoming requirements, for progress reporting only.
func (m *Module) StaffBox(ctx context.Context, studentID string, cumulative bool) (Box, error) {
	return m.buildBox(ctx, studentID, cumulative, true)
}

func (m *Module) buildBox(ctx context.Context, studentID string, cumulative, staff bool) (Box, error) {
	files, papers, err := m.files(ctx, studentID)
	if err != nil {
		return Box{}, err
	}
	groups, linked, err := m.checklist(ctx, studentID, files, cumulative)
	if err != nil {
		return Box{}, err
	}
	requested, err := m.requests(ctx, studentID)
	if err != nil {
		return Box{}, err
	}
	groups = joinTwins(groups, files, requested, papers)
	agreed, err := consent.Of(ctx, m.d.DB, studentID)
	if err != nil {
		return Box{}, err
	}
	out := Box{Checklist: crm.Checklist{Rows: []crm.ChecklistRow{}}, Linked: linked, Groups: []BoxGroup{}}
	for _, g := range groups {
		og := BoxGroup{ID: g.ID, Title: g.Title, Stage: g.Stage, Hint: g.Hint, Later: g.Later, Past: g.Past, Items: []BoxLine{}}
		for _, l := range g.Lines {
			ol := BoxLine{ID: l.ID, Label: l.Label, Section: l.Section, Received: l.Received, Files: files[l.ID],
				Detail: l.Detail, NeededFor: l.NeededFor, Optional: l.Optional}
			if ol.Files == nil {
				ol.Files = []BoxFile{}
			}
			if ol.NeededFor == nil {
				ol.NeededFor = []string{}
			}
			if agreed.Blocks() && !ol.Received && len(ol.Files) == 0 && consent.Identity(l.Label) {
				// The installed app shows an upload's refusal as "check your internet", so the line itself says why.
				ol.Detail = strings.TrimSpace(consent.LineNote + "\n" + ol.Detail)
			}
			if !ol.Received && len(ol.Files) > 0 {
				ol.Received = true
				for _, file := range ol.Files {
					if !file.Verified {
						ol.Received = false
						break
					}
				}
			}
			for _, file := range ol.Files {
				if file.stale {
					ol.Received = false
					break
				}
			}
			if at, ok := requested[l.ID]; ok && !ol.Received {
				ol.Requested = !slices.ContainsFunc(ol.Files, func(f BoxFile) bool { return f.UploadedAt != nil && f.UploadedAt.After(at) })
			}
			if g.Past && !staff && !ol.Received && !ol.Requested && len(ol.Files) == 0 {
				continue
			}
			// The app group without a purpose contains historical uploads.
			if !l.Optional && !g.Later && (!g.Past || ol.Requested) && (g.ID != appGroupID || g.Hint != "") {
				out.Checklist.Add(l.ID, l.Label, ol.Received || len(ol.Files) > 0)
			}
			og.Items = append(og.Items, ol)
		}
		if len(og.Items) > 0 {
			out.Groups = append(out.Groups, og)
		}
	}
	out.Outstanding = out.Checklist.Total - out.Checklist.Done
	return out, nil
}

// checklist is the student's list: the Bitrix24 checklist of their open items, or the app's own step 3/4
// list while Bitrix24 has none yet (applist.go). When the Bitrix24 list has taken over, app lines the student
// already sent files for stay visible (files: line id → uploads; nil hides them).
// linked=false: no deal yet (or Bitrix24 isn't set up here).
func (m *Module) checklist(ctx context.Context, studentID string, files map[string][]BoxFile, cumulative bool) ([]Group, bool, error) {
	var group, applyFrom, degree *string
	var dealID, contactID *int64
	var onStep3 bool
	err := m.d.DB.QueryRow(ctx, `select group_id, apply_from, degree, bitrix_deal_id, bitrix_contact_id,
		  coalesce(demo_journey_step >= 3, false)
		  or exists (select 1 from app.student_forms f where f.student_id = s.account_id)
		  or exists (select 1 from app.student_school_choices c where c.student_id = s.account_id)
		from app.students s where account_id = $1`, studentID).
		Scan(&group, &applyFrom, &degree, &dealID, &contactID, &onStep3)
	if err != nil && !db.IsNoRows(err) {
		return nil, false, err
	}
	var groups, receipts []Group
	var at phase
	linked := dealID != nil && m.d.Bitrix.Configured()
	if linked && contactID != nil {
		items, err := m.items(ctx, *contactID)
		if err != nil {
			slog.ErrorContext(ctx, "documents: bitrix items", "contact", *contactID, "err", err)
			return nil, true, httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
		}
		groups = loadIndex().checklist(items, cumulative)
		fees, err := crm.AgencyFees(ctx, m.d.DB, m.crm, *contactID, dealID)
		if err != nil {
			slog.ErrorContext(ctx, "documents: agency fee", "contact", *contactID, "err", err)
			return nil, true, httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
		}
		agency := map[string]bool{}
		for _, f := range fees {
			agency[fmt.Sprintf("%d:%d", f.EntityTypeID, f.ItemID)] = true
		}
		receipts = receiptGroups(m.d.Config, items, agency, files)
		at = loadIndex().phaseOf(items, *dealID, deref(group), deref(applyFrom))
	}
	// Before Bitrix24 has a checklist (until the contract), the box is the app's own list (the student's papers
	// and the sponsor's) and what the chosen universities ask for (schools.go). It belongs to step 3 ("Мэдээлэл
	// ба бичиг баримт"): before the student has chosen a school or opened the form it would ask for visa papers
	// out of nowhere, so only files already sent show. Once Bitrix24's lists take over, lines with files stay
	// visible under "Өмнө илгээсэн".
	early := appChecklist(deref(group), deref(applyFrom))
	var schools []Group
	if deref(group) == "higher" {
		schools, err = m.schoolGroups(ctx, studentID, deref(applyFrom), deref(degree))
		if err != nil {
			return nil, linked, err
		}
	}
	if !cumulative {
		for i := range schools {
			schools[i].at(at.school(schools[i].ID))
		}
		for i := range early {
			early[i].at(at.early())
		}
	}
	// Keep the same application and school line IDs across the handoff to CRM.
	// Do not also add sentLines: that would repeat each earlier upload.
	if cumulative {
		return append(append(early, schools...), groups...), linked, nil
	}
	// Payment receipts come first, and don't count as Bitrix24's checklist having taken over.
	if !onStep3 || len(groups) > 0 || at.early() == duePast {
		// Chosen schools keep their own upload lines as the CRM workflow advances.
		// Only the generic early checklist moves into upload history.
		if onStep3 {
			groups = append(groups, schools...)
		}
		if sent := sentLines(early, files); len(sent) > 0 {
			title := "Өмнө илгээсэн"
			if len(groups) == 0 {
				title = "Илгээсэн бичиг баримт"
			}
			groups = append(groups, Group{ID: appGroupID, Title: title, Lines: sent})
		}
		return append(receipts, groups...), linked, nil
	}
	return append(receipts, append(early, schools...)...), linked, nil
}

// sentLines: the lines of gs the student already sent files for.
func sentLines(gs []Group, files map[string][]BoxFile) []Requirement {
	var out []Requirement
	for _, g := range gs {
		for _, l := range g.Lines {
			if len(files[l.ID]) > 0 {
				out = append(out, l)
			}
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// bitrixItems: one batch, one list per smart process, from our copy of the CRM (kept current by Bitrix24's events,
// so a line staff tick shows within seconds) or, when the copy can't answer, from Bitrix24 uncached.
// The items are found by the student's contact: deals and smart-process items share the contact and are not
// linked by parentId2 (docs/bitrix-architecture/bitrix24-dev-dictionary.md §3), and 1042 refuses that filter.
// Only items in a working stage count (checklist.go), so an old deal's closed items stay out. A smart process
// that answers with an error is logged and left out, so one bad list doesn't empty the whole box; only a
// failed batch is an error.
func (m *Module) bitrixItems(ctx context.Context, contactID int64) ([]bxItem, error) {
	ix := loadIndex()
	cmds := map[string]bitrix.Cmd{}
	for _, et := range checklistTypes {
		sel := append([]string{"id", "title", "stageId", "categoryId", "parentId2"}, ix.codesByET[et]...)
		cmds[fmt.Sprint(et)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
			"entityTypeId": et, "filter": map[string]any{"contactId": contactID}, "select": sel, "useOriginalUfNames": "Y"}}
	}
	res, err := m.crm.Batch(ctx, cmds)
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

// requests: when a consultant last asked for each line.
func (m *Module) requests(ctx context.Context, studentID string) (map[string]time.Time, error) {
	rows, err := m.d.DB.Query(ctx, `select requirement, requested_at from app.document_requests where student_id = $1`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var req string
		var at time.Time
		if err := rows.Scan(&req, &at); err != nil {
			return nil, err
		}
		out[req] = at
	}
	return out, rows.Err()
}

// files are the student's uploads by line, and the paper (twins.go) each of those lines is for.
func (m *Module) files(ctx context.Context, studentID string) (map[string][]BoxFile, map[string]string, error) {
	rows, err := m.d.DB.Query(ctx, `select id, requirement, label, filename, size_bytes, uploaded_at, verified, stale from app.document_ocr_reviews where student_id = $1 order by uploaded_at`, studentID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out, papers := map[string][]BoxFile{}, map[string]string{}
	for rows.Next() {
		var f BoxFile
		var req, label string
		if err := rows.Scan(&f.ID, &req, &label, &f.Filename, &f.SizeBytes, &f.UploadedAt, &f.Verified, &f.stale); err != nil {
			return nil, nil, err
		}
		out[req] = append(out[req], f)
		list, _, _ := strings.Cut(req, ".")
		papers[req] = paperOf(Group{ID: list}, Requirement{ID: req, Label: label})
	}
	return out, papers, rows.Err()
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
	groups, _, err := m.checklist(r.Context(), p.AccountID, nil, false)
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
	if consent.Identity(label) {
		if err := m.gate.Check(r.Context(), p.AccountID, label); err != nil {
			return err
		}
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
	tellStaff := m.tell.PaperSent(r.Context(), p.AccountID, label)
	if err := pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `update app.student_documents set status='uploaded',size_bytes=$2, uploaded_at=now(),ocr_reason='pending'
 where id=$1 and student_id=$3 and status='uploading' and deleted_at is null`, id, size, p.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			// A concurrent completion may have committed while we checked storage.
			var uploaded bool
			if err := tx.QueryRow(r.Context(), `select exists(select 1 from app.student_documents
				where id=$1 and student_id=$2 and status='uploaded' and deleted_at is null)`, id, p.AccountID).Scan(&uploaded); err != nil {
				return err
			}
			if uploaded {
				return nil
			}
			return httpx.ErrNotFound
		}
		if err := jobs.EnqueueTx(r.Context(), tx, jobs.KindDocumentOCR, id); err != nil {
			return err
		}
		if err := jobs.EnqueueTx(r.Context(), tx, kindSeal, id); err != nil {
			return err
		}
		if err := tellStaff(tx); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.AccountID, "document.upload", id, map[string]any{"requirement": req, "label": label, "size": size})
	}); err != nil {
		return err
	}
	// Don't write the Bitrix24 yes/no field: ticking it is the staff's "checked and accepted", and triggers watch some.
	return httpx.OK(w, map[string]any{"id": id, "status": "uploaded"})
}

// kindSeal encrypts a file the phone sent straight to the bucket (storage/sealed.go; nothing to do when that is off).
const kindSeal = "document.seal"

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(kindSeal, func(ctx context.Context, payload json.RawMessage) error {
		var id string
		if err := json.Unmarshal(payload, &id); err != nil {
			return nil //nolint:nilerr // a broken payload can't be retried into shape: drop it
		}
		var key string
		err := m.d.DB.QueryRow(ctx, `select object_key from app.student_documents where id = $1 and deleted_at is null`, id).Scan(&key)
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := storage.SealObject(ctx, m.d.Storage, key); err != nil && !errors.Is(err, storage.ErrNotFound) {
			return err
		}
		// Taken back while it was being sealed: the sealed copy goes too.
		var gone bool
		if err := m.d.DB.QueryRow(ctx, `select not exists (select 1 from app.student_documents where id = $1 and deleted_at is null)`, id).Scan(&gone); err != nil || !gone {
			return err
		}
		return m.d.Storage.Delete(ctx, key)
	})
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
	var key, label, status string
	err := pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `update app.student_documents set deleted_at = now()
			where id = $1 and student_id = $2 and deleted_at is null returning object_key, label, status`, id, p.AccountID).Scan(&key, &label, &status); err != nil {
			return err
		}
		if status == "uploaded" {
			if err := m.tell.PaperRemoved(r.Context(), tx, p.AccountID, label); err != nil {
				return err
			}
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
