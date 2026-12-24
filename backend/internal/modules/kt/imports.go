package kt

// KT's monthly sheet: upload → the column map (guessed, or the one used last) → review (matched, not matched,
// warnings, students missing from the sheet) → the KT agent links or ignores what needs a decision → publish,
// which makes the month's bills and tells each student. A second upload for a month that is already published is
// a draft beside it, shown with what changes, and replaces it when published.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

const maxSheetBytes = 20 << 20

type importInfo struct {
	ID             string     `json:"id"`
	BillMonth      string     `json:"billMonth"` // YYYY-MM
	FileName       string     `json:"fileName"`
	FileSHA256     string     `json:"fileSha256"`
	FileSize       int64      `json:"fileSize"`
	FileDeleted    bool       `json:"fileDeleted"`
	Sheets         []string   `json:"sheets,omitempty"`
	ColumnMap      ColumnMap  `json:"columnMap"`
	Status         string     `json:"status"`
	RowsTotal      int        `json:"rowsTotal"`
	RowsMatched    int        `json:"rowsMatched"`
	UploadedBy     *string    `json:"uploadedBy"`
	UploadedAt     time.Time  `json:"uploadedAt"`
	PublishedBy    *string    `json:"publishedBy"`
	PublishedAt    *time.Time `json:"publishedAt"`
	WithdrawnAt    *time.Time `json:"withdrawnAt"`
	WithdrawReason string     `json:"withdrawReason"`
	ReplacesID     *string    `json:"replacesId"`

	month   time.Time
	fileKey string
}

const importSelect = `
	select i.id::text, i.bill_month, i.file_name, i.file_sha256, i.file_size, i.file_deleted_at is not null, i.column_map,
	       i.status, i.rows_total, i.rows_matched,
	       (select coalesce(nullif(s.display_name, ''), a.email) from app.accounts a left join app.staff_members s on s.account_id = a.id where a.id = i.uploaded_by),
	       i.uploaded_at,
	       (select coalesce(nullif(s.display_name, ''), a.email) from app.accounts a left join app.staff_members s on s.account_id = a.id where a.id = i.published_by),
	       i.published_at, i.withdrawn_at, i.withdraw_reason, i.replaces_id::text, i.file_key
	from app.kt_imports i`

func scanImport(row pgx.Row) (importInfo, error) {
	var x importInfo
	var cm json.RawMessage
	err := row.Scan(&x.ID, &x.month, &x.FileName, &x.FileSHA256, &x.FileSize, &x.FileDeleted, &cm, &x.Status, &x.RowsTotal,
		&x.RowsMatched, &x.UploadedBy, &x.UploadedAt, &x.PublishedBy, &x.PublishedAt, &x.WithdrawnAt, &x.WithdrawReason,
		&x.ReplacesID, &x.fileKey)
	if err != nil {
		return x, err
	}
	x.BillMonth = x.month.Format("2006-01")
	x.ColumnMap = ColumnMap{Phone: -1, Amount: -1, DueDate: -1, Name: -1}
	if err := json.Unmarshal(cm, &x.ColumnMap); err != nil {
		return x, err
	}
	return x, nil
}

func (m *Module) loadImport(ctx context.Context, q querier, id string, lock bool) (importInfo, error) {
	if _, err := uuid.Parse(id); err != nil {
		return importInfo{}, httpx.ErrNotFound
	}
	sql := importSelect + ` where i.id = $1`
	if lock {
		sql += ` for update of i`
	}
	x, err := scanImport(q.QueryRow(ctx, sql, id))
	if db.IsNoRows(err) {
		return x, httpx.ErrNotFound
	}
	return x, err
}

func parseMonth(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01", strings.TrimSpace(s))
	if err != nil || t.Year() < 2020 || t.Year() > 2100 {
		return time.Time{}, false
	}
	return t, true
}

/* ───────────── Upload ───────────── */

// POST /admin/v1/kt/imports (multipart: file, month=YYYY-MM)
func (m *Module) uploadImport(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetBytes+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "the sheet must be 20 MB or less")
		}
		return httpx.BadRequest("expected a multipart form with the file and the month")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	month, ok := parseMonth(r.FormValue("month"))
	if !ok {
		return httpx.BadRequest("month must be YYYY-MM")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer file.Close()
	if header.Size > maxSheetBytes {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "the sheet must be 20 MB or less")
	}
	b, err := io.ReadAll(io.LimitReader(file, maxSheetBytes+1))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return httpx.BadRequest("the file is empty")
	}
	name := cleanFileName(header.Filename)
	wb, err := readWorkbook(name, b)
	if err != nil {
		return httpx.NewError(http.StatusUnprocessableEntity, "unreadable_sheet", err.Error())
	}
	sum := sha256.Sum256(b)
	sha := hex.EncodeToString(sum[:])

	ctx := r.Context()
	s, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	sh, cm := pickSheet(wb, s.Sheet)

	id := uuid.NewString()
	key := storage.Key("kt-sheets", id, name)
	if err := m.d.Storage.Put(ctx, key, strings.NewReader(string(b)), int64(len(b)), sheetContentType(name, b)); err != nil {
		slog.WarnContext(ctx, "kt: sheet storage failed", "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "the file couldn't be stored; try again")
	}

	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			insert into app.kt_imports (id, bill_month, file_key, file_name, file_sha256, file_size, sheet_name, column_map, uploaded_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, month, key, name, sha, len(b), sh.Name, cm, a.AccountID); err != nil {
			return err
		}
		if err := insertRows(ctx, tx, id, sh); err != nil {
			return err
		}
		if err := m.recompute(ctx, tx, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.import.upload", id, map[string]any{
			"month": month.Format("2006-01"), "file": name, "sha256": sha, "size": len(b)})
	})
	if err != nil {
		return err
	}
	return m.writeReview(w, r, id, http.StatusCreated)
}

func cleanFileName(n string) string {
	n = path.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, n)
	n = strings.TrimSpace(n)
	if rs := []rune(n); len(rs) > 120 {
		n = string(rs[:120])
	}
	if n == "" || n == "." || n == ".." {
		n = "sheet"
	}
	return n
}

func sheetContentType(name string, b []byte) string {
	if strings.HasPrefix(string(b[:min(4, len(b))]), "PK") {
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	if strings.HasSuffix(strings.ToLower(name), ".csv") {
		return "text/csv"
	}
	return "application/octet-stream"
}

// pickSheet: the remembered column map when its sheet is there and its number column still holds numbers,
// otherwise a guess on the first sheet.
func pickSheet(wb workbook, remembered ColumnMap) (sheet, ColumnMap) {
	if remembered.complete() {
		sh, ok := wb.sheet(remembered.Sheet)
		if !ok && len(wb.Sheets) > 0 {
			sh, ok = wb.Sheets[0], true
		}
		if ok && phoneShare(sh, remembered) >= 0.5 {
			remembered.Sheet = sh.Name
			return sh, remembered
		}
	}
	sh := wb.Sheets[0]
	return sh, guessColumns(sh)
}

func phoneShare(s sheet, cm ColumnMap) float64 {
	filled, phones := 0, 0
	for i, row := range s.Rows {
		if i < cm.HeaderRow {
			continue
		}
		v := cell(row, cm.Phone)
		if v == "" {
			continue
		}
		filled++
		if NormalizePhone(v) != "" {
			phones++
		}
	}
	if filled == 0 {
		return 0
	}
	return float64(phones) / float64(filled)
}

// insertRows stores every non-empty row of the sheet as read.
func insertRows(ctx context.Context, tx pgx.Tx, importID string, sh sheet) error {
	if _, err := tx.Exec(ctx, `delete from app.kt_import_rows where import_id = $1`, importID); err != nil {
		return err
	}
	rows := [][]any{}
	for i, raw := range sh.Rows {
		if emptyRow(raw) {
			continue
		}
		if raw == nil {
			raw = []string{}
		}
		rows = append(rows, []any{importID, i + 1, raw})
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"app", "kt_import_rows"}, []string{"import_id", "row_no", "raw"}, pgx.CopyFromRows(rows))
	return err
}

/* ───────────── Matching ───────────── */

// loadIndex reads every deal (with the student's name) and the numbers deals had before.
func loadIndex(ctx context.Context, q querier) (numberIndex, error) {
	rows, err := q.Query(ctx, `
		select d.id::text, d.student_id::text, s.first_name, s.last_name, d.status, coalesce(d.korean_number, '')
		from app.kt_deals d join app.students s on s.account_id = d.student_id
		order by d.created_at, d.id`)
	if err != nil {
		return numberIndex{}, err
	}
	deals, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dealRef, error) {
		var d dealRef
		err := r.Scan(&d.ID, &d.StudentID, &d.First, &d.Last, &d.Status, &d.Number)
		return d, err
	})
	if err != nil {
		return numberIndex{}, err
	}
	prow, err := q.Query(ctx, `select number, deal_id::text from app.kt_numbers order by id`)
	if err != nil {
		return numberIndex{}, err
	}
	defer prow.Close()
	past := map[string][]string{}
	for prow.Next() {
		var n, id string
		if err := prow.Scan(&n, &id); err != nil {
			return numberIndex{}, err
		}
		past[n] = append(past[n], id)
	}
	if err := prow.Err(); err != nil {
		return numberIndex{}, err
	}
	return newIndex(deals, past), nil
}

// matchImport reads the import's rows through its column map and matches them, without saving anything.
func (m *Module) matchImport(ctx context.Context, q querier, x importInfo) ([]rowOut, error) {
	rows, err := q.Query(ctx, `
		select row_no, raw, coalesce(linked_deal_id::text, ''), ignored
		from app.kt_import_rows where import_id = $1 order by row_no`, x.ID)
	if err != nil {
		return nil, err
	}
	in, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rowIn, error) {
		var v rowIn
		err := r.Scan(&v.RowNo, &v.Raw, &v.LinkedDealID, &v.Ignored)
		return v, err
	})
	if err != nil {
		return nil, err
	}
	ix, err := loadIndex(ctx, q)
	if err != nil {
		return nil, err
	}
	return computeRows(in, x.ColumnMap, x.month, m.today(), ix), nil
}

// recompute matches a draft's rows again (deals change, the column map changes) and saves the result.
func (m *Module) recompute(ctx context.Context, tx pgx.Tx, importID string) error {
	x, err := m.loadImport(ctx, tx, importID, true)
	if err != nil {
		return err
	}
	out, err := m.matchImport(ctx, tx, x)
	if err != nil {
		return err
	}
	total, matched := 0, 0
	b := &pgx.Batch{}
	for _, r := range out {
		var dealID *string
		if r.Deal != nil {
			dealID = &r.Deal.ID
		}
		if r.Match != "header" && r.Match != "skipped" {
			total++
		}
		if r.Match == "matched" {
			matched++
		}
		var phone *string
		if r.Phone != "" {
			phone = &r.Phone
		}
		b.Queue(`update app.kt_import_rows set phone_raw = $3, phone = $4, amount_krw = $5, due_on = $6, name_raw = $7,
			match = $8, deal_id = $9, warnings = $10 where import_id = $1 and row_no = $2`,
			importID, r.RowNo, r.PhoneRaw, phone, r.Amount, r.DueOn, r.NameRaw, r.Match, dealID, r.Warnings)
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update app.kt_imports set rows_total = $2, rows_matched = $3 where id = $1`, importID, total, matched)
	return err
}

/* ───────────── Review ───────────── */

type review struct {
	Import importInfo     `json:"import"`
	Rows   []rowOut       `json:"rows"`
	Counts map[string]int `json:"counts"` // matched, unmatched, duplicate, ignored, skipped, warnings, needsDecision
	// NeedsDecision: row numbers that must be linked or ignored before publishing.
	NeedsDecision []int `json:"needsDecision"`
	// Missing: students with a KT number on a signed or handed-over deal who aren't on this sheet.
	Missing []dealRef `json:"missing"`
	// Published: the sheet already published for this month, if this one would replace it, and what changes.
	Published *importInfo  `json:"published"`
	Changes   []billChange `json:"changes"`
	// SameFileAs: an earlier sheet with exactly the same file. Publishing it again needs a yes.
	SameFileAs *importInfo `json:"sameFileAs"`
	// Columns: the sheet's columns, each with its letter, heading and a few values, for the column map step.
	Columns []columnInfo `json:"columns"`
}

type billChange struct {
	StudentID string     `json:"studentId"`
	Name      string     `json:"name"`
	Kind      string     `json:"kind"` // added | removed | amount | due
	OldAmount *int64     `json:"oldAmountKrw"`
	NewAmount *int64     `json:"newAmountKrw"`
	OldDue    *time.Time `json:"oldDueOn"`
	NewDue    *time.Time `json:"newDueOn"`
	// LosesPaidMark: the student marked less than the new amount paid (or the paid bill goes away). Paid is how much.
	LosesPaidMark bool   `json:"losesPaidMark"`
	Paid          *int64 `json:"paidKrw"`
}

type columnInfo struct {
	Index   int      `json:"index"`
	Letter  string   `json:"letter"`
	Heading string   `json:"heading"`
	Samples []string `json:"samples"`
}

// GET /admin/v1/kt/imports/{id}
func (m *Module) getImport(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).canSeeDeals() {
		return httpx.ErrForbidden
	}
	return m.writeReview(w, r, chi.URLParam(r, "id"), http.StatusOK)
}

func (m *Module) writeReview(w http.ResponseWriter, r *http.Request, id string, status int) error {
	ctx := r.Context()
	var out review
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		x, err := m.loadImport(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if x.Status == "draft" {
			if err := m.recompute(ctx, tx, id); err != nil {
				return err
			}
			if x, err = m.loadImport(ctx, tx, id, false); err != nil {
				return err
			}
		}
		out, err = m.buildReview(ctx, tx, x)
		return err
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, out)
}

func (m *Module) buildReview(ctx context.Context, q querier, x importInfo) (review, error) {
	out := review{Import: x, Counts: map[string]int{}, NeedsDecision: []int{}, Missing: []dealRef{}, Changes: []billChange{}, Columns: []columnInfo{}}
	rows, err := m.matchImport(ctx, q, x)
	if err != nil {
		return out, err
	}
	out.Rows = rows
	seen := map[string]bool{}
	for _, r := range rows {
		out.Counts[r.Match]++
		if len(r.Warnings) > 0 && r.Match != "header" && r.Match != "skipped" {
			out.Counts["warnings"]++
		}
		if r.needsDecision() {
			out.NeedsDecision = append(out.NeedsDecision, r.RowNo)
		}
		if r.Deal != nil && r.Match == "matched" {
			seen[r.Deal.StudentID] = true
		}
	}
	out.Counts["needsDecision"] = len(out.NeedsDecision)
	out.Columns = columnsOf(rows, x.ColumnMap.HeaderRow)

	// Students with a working KT number who aren't on the sheet: no bill is made for them.
	mrows, err := q.Query(ctx, `
		select d.id::text, d.student_id::text, s.first_name, s.last_name, d.status, d.korean_number
		from app.kt_deals d join app.students s on s.account_id = d.student_id
		where d.status in ('signed', 'sim_handed') and d.korean_number is not null
		order by s.last_name, s.first_name`)
	if err != nil {
		return out, err
	}
	all, err := pgx.CollectRows(mrows, func(r pgx.CollectableRow) (dealRef, error) {
		var d dealRef
		err := r.Scan(&d.ID, &d.StudentID, &d.First, &d.Last, &d.Status, &d.Number)
		return d, err
	})
	if err != nil {
		return out, err
	}
	for _, d := range all {
		if !seen[d.StudentID] {
			out.Missing = append(out.Missing, d)
		}
	}

	// The sheet published for this month, when this draft would replace it.
	if x.Status == "draft" {
		pub, err := scanImport(q.QueryRow(ctx, importSelect+` where i.bill_month = $1 and i.status = 'published'`, x.month))
		if err != nil && !db.IsNoRows(err) {
			return out, err
		}
		if err == nil {
			out.Published = &pub
		}
		if out.Changes, err = m.changesAgainst(ctx, q, x.month, pub.ID, rows); err != nil {
			return out, err
		}
		same, err := scanImport(q.QueryRow(ctx, importSelect+`
			where i.file_sha256 = $1 and i.id <> $2 and i.status in ('published', 'replaced')
			order by i.uploaded_at desc limit 1`, x.FileSHA256, x.ID))
		if err != nil && !db.IsNoRows(err) {
			return out, err
		}
		if err == nil {
			out.SameFileAs = &same
		}
	}
	return out, nil
}

// changesAgainst lists what publishing these rows would change in the month's bills: the published sheet's (its id,
// or "" when there is none) and the ones made by hand. New bills are listed only when a sheet is replaced: for a
// month's first sheet they are the whole sheet.
func (m *Module) changesAgainst(ctx context.Context, q querier, month time.Time, publishedID string, rows []rowOut) ([]billChange, error) {
	type old struct {
		amount int64
		due    *time.Time
		state  string
		marked bool
		before *int64
		ours   bool // from the sheet this one replaces
		name   string
	}
	prev := map[string]old{}
	brows, err := q.Query(ctx, `
		select b.student_id::text, b.amount_krw, b.due_on, b.state, b.marked_paid_at is not null, b.paid_before_krw,
		       coalesce(b.import_id::text, '') = $2 and $2 <> '', trim(concat_ws(' ', s.last_name, s.first_name))
		from app.kt_bills b join app.students s on s.account_id = b.student_id
		where b.bill_month = $1 and (b.state <> 'withdrawn' or b.marked_paid_at is not null)`, month, publishedID)
	if err != nil {
		return nil, err
	}
	defer brows.Close()
	for brows.Next() {
		var id string
		var o old
		if err := brows.Scan(&id, &o.amount, &o.due, &o.state, &o.marked, &o.before, &o.ours, &o.name); err != nil {
			return nil, err
		}
		prev[id] = o
	}
	if err := brows.Err(); err != nil {
		return nil, err
	}
	out := []billChange{}
	now := map[string]bool{}
	for _, r := range rows {
		if r.Match != "matched" || r.Deal == nil || r.Amount == nil {
			continue
		}
		sid := r.Deal.StudentID
		now[sid] = true
		name := strings.TrimSpace(r.Deal.Last + " " + r.Deal.First)
		o, had := prev[sid]
		var paid *int64
		if p := paidSoFar(o.amount, o.before, o.marked); p > 0 {
			paid = &p
		}
		loses := paid != nil && *r.Amount > *paid
		switch {
		case !had && publishedID == "":
		case !had || (o.state == "withdrawn" && o.amount == *r.Amount):
			out = append(out, billChange{StudentID: sid, Name: name, Kind: "added", NewAmount: r.Amount, NewDue: r.DueOn, Paid: paid})
		case o.amount != *r.Amount:
			a := o.amount
			out = append(out, billChange{StudentID: sid, Name: name, Kind: "amount", OldAmount: &a, NewAmount: r.Amount,
				OldDue: o.due, NewDue: r.DueOn, LosesPaidMark: loses, Paid: paid})
		case !sameDay(o.due, r.DueOn):
			a := o.amount
			out = append(out, billChange{StudentID: sid, Name: name, Kind: "due", OldAmount: &a, NewAmount: r.Amount, OldDue: o.due, NewDue: r.DueOn})
		}
	}
	for sid, o := range prev {
		if !now[sid] && o.ours && o.state != "withdrawn" {
			a := o.amount
			c := billChange{StudentID: sid, Name: o.name, Kind: "removed", OldAmount: &a, OldDue: o.due}
			if p := paidSoFar(o.amount, o.before, o.marked); p > 0 {
				c.LosesPaidMark, c.Paid = true, &p
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func sameDay(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Format("2006-01-02") == b.Format("2006-01-02")
}

func columnsOf(rows []rowOut, headerRow int) []columnInfo {
	width := 0
	for _, r := range rows {
		width = max(width, len(r.Raw))
	}
	out := make([]columnInfo, 0, width)
	for c := 0; c < width; c++ {
		ci := columnInfo{Index: c, Letter: columnName(c), Samples: []string{}}
		for _, r := range rows {
			v := cell(r.Raw, c)
			if r.RowNo == headerRow {
				ci.Heading = v
				continue
			}
			if r.RowNo > headerRow && v != "" && len(ci.Samples) < 3 {
				ci.Samples = append(ci.Samples, v)
			}
		}
		out = append(out, ci)
	}
	return out
}

/* ───────────── List, file, column map, decisions ───────────── */

// GET /admin/v1/kt/imports?month=YYYY-MM
func (m *Module) listImports(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).canSeeDeals() {
		return httpx.ErrForbidden
	}
	sql := importSelect
	args := []any{}
	if v := r.URL.Query().Get("month"); v != "" {
		month, ok := parseMonth(v)
		if !ok {
			return httpx.BadRequest("month must be YYYY-MM")
		}
		sql += ` where i.bill_month = $1`
		args = append(args, month)
	}
	rows, err := m.d.DB.Query(r.Context(), sql+` order by i.bill_month desc, i.uploaded_at desc limit 200`, args...)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (importInfo, error) { return scanImport(r) })
	if err != nil {
		return err
	}
	if list == nil {
		list = []importInfo{}
	}
	return httpx.OK(w, map[string]any{"items": list})
}

// GET /admin/v1/kt/imports/{id}/file → a link to the original file, for 10 minutes.
func (m *Module) importFile(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).canSeeDeals() {
		return httpx.ErrForbidden
	}
	x, err := m.loadImport(r.Context(), m.d.DB, chi.URLParam(r, "id"), false)
	if err != nil {
		return err
	}
	if x.FileDeleted {
		return httpx.NewError(http.StatusGone, "file_deleted", "the original file was deleted 13 months after upload")
	}
	url, err := m.d.Storage.PresignGet(r.Context(), x.fileKey, 10*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	return httpx.OK(w, map[string]string{"url": url, "fileName": x.FileName})
}

// PUT /admin/v1/kt/imports/{id}/columns {sheet, headerRow, phone, amount, dueDate, name, fixedDueOn}
func (m *Module) putColumns(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var cm ColumnMap
	if err := httpx.Decode(r, &cm); err != nil {
		return err
	}
	if !cm.valid() {
		return httpx.BadRequest("columns must be -1 (none) or 0 to 59, headerRow 0 to 20, fixedDueOn YYYY-MM-DD")
	}
	if cm.Phone < 0 || cm.Amount < 0 {
		return httpx.BadRequest("choose the number column and the amount column")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		x, err := m.loadImport(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if x.Status != "draft" {
			return httpx.NewError(http.StatusConflict, "not_draft", "only a sheet not yet published can be changed")
		}
		if cm.Sheet != x.ColumnMap.Sheet {
			// Another sheet of the workbook: read the original again. Decisions were about the old rows.
			b, err := m.d.Storage.Get(ctx, x.fileKey, maxSheetBytes)
			if err != nil {
				return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
			}
			wb, err := readWorkbook(x.FileName, b)
			if err != nil {
				return httpx.NewError(http.StatusUnprocessableEntity, "unreadable_sheet", err.Error())
			}
			sh, ok := wb.sheet(cm.Sheet)
			if !ok {
				return httpx.BadRequest("the file has no sheet named " + strconv.Quote(cm.Sheet))
			}
			if err := insertRows(ctx, tx, id, sh); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update app.kt_imports set column_map = $2, sheet_name = $3 where id = $1`, id, cm, cm.Sheet); err != nil {
			return err
		}
		if err := m.recompute(ctx, tx, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.import.columns", id, cm)
	})
	if err != nil {
		return err
	}
	return m.writeReview(w, r, id, http.StatusOK)
}

// POST /admin/v1/kt/imports/{id}/rows/{row}/decision {action: link|ignore|clear, dealId, note}
func (m *Module) decideRow(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		Action string `json:"action"`
		DealID string `json:"dealId"`
		Note   string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	rowNo, err := strconv.Atoi(chi.URLParam(r, "row"))
	if err != nil || rowNo < 1 {
		return httpx.ErrNotFound
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 500 {
		return httpx.BadRequest("note must have at most 500 characters")
	}
	switch in.Action {
	case "link":
		if _, err := uuid.Parse(in.DealID); err != nil {
			return httpx.BadRequest("dealId is required to link a row")
		}
	case "ignore":
		if in.Note == "" {
			return httpx.BadRequest("say why the row is ignored")
		}
	case "clear":
	default:
		return httpx.BadRequest("action must be link, ignore or clear")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		x, err := m.loadImport(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if x.Status != "draft" {
			return httpx.NewError(http.StatusConflict, "not_draft", "only a sheet not yet published can be changed")
		}
		var linked *string
		ignored := false
		switch in.Action {
		case "link":
			if _, err := uuid.Parse(in.DealID); err != nil {
				return httpx.BadRequest("no such KT number")
			}
			var status string
			err := tx.QueryRow(ctx, `select status from app.kt_deals where id = $1`, in.DealID).Scan(&status)
			if db.IsNoRows(err) {
				return httpx.BadRequest("no such KT number")
			}
			if err != nil {
				return err
			}
			if status == "cancelled" {
				return httpx.NewError(http.StatusConflict, "deal_cancelled", "this KT number was cancelled: a bill can't go to it")
			}
			linked = &in.DealID
		case "ignore":
			ignored = true
		}
		tag, err := tx.Exec(ctx, `
			update app.kt_import_rows set linked_deal_id = $3, ignored = $4, decided_by = $5, decided_note = $6
			where import_id = $1 and row_no = $2`, id, rowNo, linked, ignored, a.AccountID, in.Note)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		if err := m.recompute(ctx, tx, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.import.decide", fmt.Sprintf("%s#%d", id, rowNo), in)
	})
	if err != nil {
		return err
	}
	return m.writeReview(w, r, id, http.StatusOK)
}

// Dates go out as calendar days (YYYY-MM-DD), like every other KT date, never as a moment that a browser
// would shift into its own time zone.
func (r rowOut) MarshalJSON() ([]byte, error) {
	type plain rowOut
	return json.Marshal(struct {
		plain
		DueOn *string `json:"dueOn"`
	}{plain(r), dateStr(r.DueOn)})
}

func (c billChange) MarshalJSON() ([]byte, error) {
	type plain billChange
	return json.Marshal(struct {
		plain
		OldDue *string `json:"oldDueOn"`
		NewDue *string `json:"newDueOn"`
	}{plain(c), dateStr(c.OldDue), dateStr(c.NewDue)})
}
