package schools

// Editing the papers a university asks for (app.school_requirements: one list for bachelor's, one for master's). The
// student app and the consultants' checklists read the same rows, so a save shows everywhere at once.
//
// A document's code is what students' uploads and progress hang on, and the same document has the same code in every
// university's list (it is uploaded once for all of them). So a save keeps the codes it is given, and a new document
// takes the code of the same document elsewhere, or a new one from its title.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The list's sections, in the order they are shown (reqSections in crm/requirements.go).
var reqSections = []string{"mn", "mn_plus", "kr", "kr_extra", "kr_after_interview", "kr_after_admission"}

type reqLine struct {
	Form  string `json:"form"`
	How   string `json:"how"`
	Where string `json:"where"`
}

type reqPart struct {
	Code  string    `json:"code"`
	Title string    `json:"title"`
	Lines []reqLine `json:"lines"`
}

// reqDoc is one row of a list (SchoolRequirement in openapi.yaml).
type reqDoc struct {
	Code        string    `json:"code"`
	Section     string    `json:"section"`
	Kind        string    `json:"kind"`
	Number      string    `json:"number"`
	Title       string    `json:"title"`
	Conditional bool      `json:"conditional"`
	Lines       []reqLine `json:"lines"`
	Parts       []reqPart `json:"parts"`
}

type reqList struct {
	Degree string `json:"degree"`
	// UpdatedAt is empty while the school has no list for this degree.
	UpdatedAt string   `json:"updatedAt"`
	Documents []reqDoc `json:"documents"`
}

func loadRequirements(ctx context.Context, q querier, schoolID, degree string) (reqList, error) {
	out := reqList{Degree: degree, Documents: []reqDoc{}}
	var at *time.Time
	err := q.QueryRow(ctx, `select rs.imported_at from app.schools s
		left join app.school_requirement_sets rs on rs.school_id = s.id and rs.degree = $2 where s.id = $1`, schoolID, degree).Scan(&at)
	if db.IsNoRows(err) {
		return out, httpx.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if at != nil {
		out.UpdatedAt = at.UTC().Format(time.RFC3339Nano)
	}
	rows, err := q.Query(ctx, `select code, section, kind, number, title, conditional, lines, parts
		from app.school_requirements where school_id = $1 and degree = $2 order by position`, schoolID, degree)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var d reqDoc
		if err := rows.Scan(&d.Code, &d.Section, &d.Kind, &d.Number, &d.Title, &d.Conditional, &d.Lines, &d.Parts); err != nil {
			return out, err
		}
		d.fill()
		out.Documents = append(out.Documents, d)
	}
	return out, rows.Err()
}

// fill makes the lists non-nil, so they are [] in JSON.
func (d *reqDoc) fill() {
	d.Lines, d.Parts = nonNilOf(d.Lines), nonNilOf(d.Parts)
	for i := range d.Parts {
		d.Parts[i].Lines = nonNilOf(d.Parts[i].Lines)
	}
}

func reqParams(r *http.Request) (id, degree string, err error) {
	id, degree = chi.URLParam(r, "id"), chi.URLParam(r, "degree")
	if uuid.Validate(id) != nil || (degree != "ba" && degree != "ma") {
		return "", "", httpx.ErrNotFound
	}
	return id, degree, nil
}

// GET /admin/v1/schools/{id}/requirements/{degree} → SchoolRequirements
func (m *Module) adminGetRequirements(w http.ResponseWriter, r *http.Request) error {
	id, degree, err := reqParams(r)
	if err != nil {
		return err
	}
	out, err := loadRequirements(r.Context(), m.d.DB, id, degree)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// PUT /admin/v1/schools/{id}/requirements/{degree} {updatedAt, documents} → SchoolRequirements (editor): the whole
// list, in order. A list saved since updatedAt answers 409 changed_since.
func (m *Module) adminPutRequirements(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id, degree, err := reqParams(r)
	if err != nil {
		return err
	}
	var in struct {
		UpdatedAt string   `json:"updatedAt"`
		Documents []reqDoc `json:"documents"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	out, err := saveRequirements(ctx, tx, id, degree, in.Documents, &in.UpdatedAt, 0)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func saveRequirements(ctx context.Context, tx pgx.Tx, schoolID, degree string, docs []reqDoc, seen *string, undo int64) (reqList, error) {
	var slug string
	err := tx.QueryRow(ctx, `select slug from app.schools where id = $1 for update`, schoolID).Scan(&slug) // one save at a time
	if db.IsNoRows(err) {
		return reqList{}, httpx.ErrNotFound
	}
	if err != nil {
		return reqList{}, err
	}
	now, err := loadRequirements(ctx, tx, schoolID, degree)
	if err != nil {
		return now, err
	}
	if seen != nil && *seen != now.UpdatedAt {
		return now, errChangedSince
	}
	docs = nonNilOf(docs)
	if err := checkRequirements(docs); err != nil {
		return now, err
	}
	slices.SortStableFunc(docs, func(a, b reqDoc) int {
		return slices.Index(reqSections, a.Section) - slices.Index(reqSections, b.Section)
	})
	if err := giveCodes(ctx, tx, docs); err != nil {
		return now, err
	}
	if same(docs, now.Documents) {
		return now, nil
	}
	if _, err := tx.Exec(ctx, `insert into app.school_requirement_sets (school_id, degree, source, imported_at) values ($1, $2, 'dashboard', clock_timestamp())
		on conflict (school_id, degree) do update set imported_at = excluded.imported_at`, schoolID, degree); err != nil {
		return now, err
	}
	if _, err := tx.Exec(ctx, `delete from app.school_requirements where school_id = $1 and degree = $2`, schoolID, degree); err != nil {
		return now, err
	}
	raw, err := json.Marshal(docs)
	if err != nil {
		return now, err
	}
	if _, err := tx.Exec(ctx, `insert into app.school_requirements (school_id, degree, code, position, section, kind, number, title, conditional, lines, parts)
		select $1, $2, d->>'code', n, d->>'section', d->>'kind', d->>'number', d->>'title', (d->>'conditional')::boolean, d->'lines', d->'parts'
		from jsonb_array_elements($3::jsonb) with ordinality x(d, n)`, schoolID, degree, string(raw)); err != nil {
		return now, err
	}
	if err := logChange(ctx, tx, actionRequirements, "school_requirements:"+slug+":"+degree, now.Documents, docs, undo); err != nil {
		return now, err
	}
	return loadRequirements(ctx, tx, schoolID, degree)
}

func checkRequirements(docs []reqDoc) error {
	c := &checker{}
	c.count("documents", len(docs), 200)
	lines := func(ls []reqLine) {
		c.count("lines for one document", len(ls), 30)
		for i := range ls {
			for _, s := range []*string{&ls[i].Form, &ls[i].How, &ls[i].Where} {
				c.text("document line", s, false, longText)
			}
		}
	}
	for i := range docs {
		d := &docs[i]
		d.fill()
		c.text("document title", &d.Title, d.Kind == "document", longText)
		c.text("document number", &d.Number, false, 50)
		c.text("document code", &d.Code, false, 300)
		c.oneOf("document section", d.Section, reqSections...)
		c.oneOf("document kind", d.Kind, "document", "note")
		c.count("parts for one document", len(d.Parts), 50)
		lines(d.Lines)
		for j := range d.Parts {
			c.text("part title", &d.Parts[j].Title, true, longText)
			c.text("part code", &d.Parts[j].Code, false, 300)
			lines(d.Parts[j].Lines)
		}
	}
	return c.err
}

var codeRE = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// giveCodes fills in the codes of new documents and parts, and refuses a code used twice.
func giveCodes(ctx context.Context, tx pgx.Tx, docs []reqDoc) error {
	used := map[string]bool{}
	for _, d := range docs {
		if d.Code != "" && used[d.Code] {
			return httpx.BadRequest("the same document is in the list twice: " + d.Title)
		}
		used[d.Code] = true
	}
	for i := range docs {
		d := &docs[i]
		if d.Code == "" {
			err := tx.QueryRow(ctx, `select code from app.school_requirements where section = $1 and kind = $2 and title = $3
				group by code order by count(*) desc, code limit 1`, d.Section, d.Kind, d.Title).Scan(&d.Code)
			if err != nil && !db.IsNoRows(err) {
				return err
			}
			if d.Code == "" || used[d.Code] {
				title := []rune(strings.Trim(codeRE.ReplaceAllString(strings.ToLower(d.Title), "-"), "-"))
				base := d.Section + "." + strings.Trim(string(title[:min(len(title), 48)]), "-")
				d.Code = base
				for n := 2; ; n++ {
					// Another document's code would share its uploads, so a new document needs one nobody has.
					var taken bool
					if err := tx.QueryRow(ctx, `select exists (select 1 from app.school_requirements where code = $1)`, d.Code).Scan(&taken); err != nil {
						return err
					}
					if !taken && !used[d.Code] {
						break
					}
					d.Code = fmt.Sprintf("%s-%d", base, n)
				}
			}
			used[d.Code] = true
		}
		parts := map[string]bool{}
		for _, p := range d.Parts {
			if p.Code != "" && parts[p.Code] {
				return httpx.BadRequest("the same part is in a document twice: " + p.Title)
			}
			parts[p.Code] = true
		}
		n := 1
		for j := range d.Parts {
			for ; d.Parts[j].Code == ""; n++ {
				if code := fmt.Sprintf("%s/%d", d.Code, n); !parts[code] {
					d.Parts[j].Code = code
				}
			}
		}
	}
	return nil
}
