package crm

// Routes for the university requirements (requirements.go): the lists themselves, the application forms, and where
// each document of a student's list stands on the student's Seoul university item (SPA 1050).

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The university item's "Элсэн орох хөтөлбөр" list (iblock 61: Бакалавр, Магистр …), docs/bitrix-architecture/fields.csv.
const programField = "UF_CRM_13_1788612651"

var (
	bachelorRe = regexp.MustCompile(`(?i)бак|bachelor|undergrad`)
	masterRe   = regexp.MustCompile(`(?i)магист|master`)
)

// degreeOf reads a programme name: "ba", "ma", or "" (doctorate, college, unknown).
func degreeOf(program string) string {
	switch {
	case bachelorRe.MatchString(program):
		return "ba"
	case masterRe.MatchString(program):
		return "ma"
	}
	return ""
}

var reqSectionLabels = map[string]string{
	"mn":                 "Монголоос бүрдүүлэх материал",
	"mn_plus":            "Онцгой тохиолдолд (MN+)",
	"kr":                 "Солонгосоос бүрдүүлэх материал",
	"kr_extra":           "Нэмэлт материал",
	"kr_after_interview": "Ярилцлагадаа тэнцсэний дараа",
	"kr_after_admission": "Сургуульдаа тэнцсэний дараа",
}

// Where a document can stand. No row means "required"; returned needs a note saying what to fix.
var reqStatuses = []string{"uploaded", "returned", "checked", "original_received", "in_translation", "translated",
	"notarised", "scanned", "shipped", "submitted", "not_needed"}

type reqSchoolRef struct {
	ID     string  `json:"-"`
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	NameKo *string `json:"nameKo"`
}

type reqDocOut struct {
	Code        string          `json:"code"`
	Position    int             `json:"position"`
	Section     string          `json:"section"`
	Kind        string          `json:"kind"`
	Number      string          `json:"number"`
	Title       string          `json:"title"`
	Conditional bool            `json:"conditional"`
	Lines       json.RawMessage `json:"lines"`
	Parts       []reqPartOut    `json:"parts"`
	Status      *reqStatusOut   `json:"status,omitempty"`
}

type reqPartOut struct {
	Code   string        `json:"code"`
	Title  string        `json:"title"`
	Lines  []reqLine     `json:"lines"`
	Status *reqStatusOut `json:"status,omitempty"`
}

type reqStatusOut struct {
	Status string `json:"status"`
	Note   string `json:"note"`
	By     string `json:"by"`
	At     string `json:"at"`
}

func sectionsOut() []map[string]string {
	out := []map[string]string{}
	for _, s := range reqSections {
		out = append(out, map[string]string{"key": s, "label": reqSectionLabels[s]})
	}
	return out
}

// GET /admin/v1/crm/requirements: every university with a list, how many documents each programme asks for, and
// the application forms.
func (m *Module) requirementSchools(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	rows, err := m.d.DB.Query(ctx, `
		select s.slug, s.name, s.name_ko, rs.degree, rs.source, rs.imported_at,
			count(*) filter (where q.kind = 'document'), count(*) filter (where q.kind = 'document' and q.conditional)
		from app.school_requirement_sets rs
		join app.schools s on s.id = rs.school_id
		left join app.school_requirements q on q.school_id = rs.school_id and q.degree = rs.degree
		group by s.slug, s.name, s.name_ko, rs.degree, rs.source, rs.imported_at
		order by s.name, rs.degree`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type degreeOut struct {
		Documents   int    `json:"documents"`
		Conditional int    `json:"conditional"`
		Source      string `json:"source"`
		ImportedAt  string `json:"importedAt"`
	}
	type schoolOut struct {
		reqSchoolRef
		Degrees map[string]degreeOut `json:"degrees"`
	}
	out := []*schoolOut{}
	for rows.Next() {
		var s reqSchoolRef
		var deg, source string
		var at time.Time
		var docs, cond int
		if err := rows.Scan(&s.Slug, &s.Name, &s.NameKo, &deg, &source, &at, &docs, &cond); err != nil {
			return err
		}
		if len(out) == 0 || out[len(out)-1].Slug != s.Slug {
			out = append(out, &schoolOut{reqSchoolRef: s, Degrees: map[string]degreeOut{}})
		}
		out[len(out)-1].Degrees[deg] = degreeOut{docs, cond, source, at.UTC().Format(time.RFC3339)}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	forms, err := m.applicationForms(ctx, false)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"schools": out, "sections": sectionsOut(), "statuses": reqStatuses, "forms": forms})
}

// GET /admin/v1/crm/requirements/forms: the questions asked for the university applications, with their options.
func (m *Module) requirementForms(w http.ResponseWriter, r *http.Request) error {
	forms, err := m.applicationForms(r.Context(), true)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"forms": forms, "formats": fieldFormats})
}

func (m *Module) applicationForms(ctx context.Context, withFields bool) ([]map[string]any, error) {
	rows, err := m.d.DB.Query(ctx, `select f.key, f.title, f.source, coalesce(json_agg(json_build_object(
			'code', x.code, 'number', x.number, 'label', x.label, 'type', x.type, 'sheetType', x.sheet_type, 'format', x.format, 'options', x.options)
			order by x.position) filter (where x.code is not null), '[]')
		from app.application_forms f left join app.application_form_fields x on x.form_key = f.key
		group by f.key order by f.position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var key, title, source string
		var fields json.RawMessage
		if err := rows.Scan(&key, &title, &source, &fields); err != nil {
			return nil, err
		}
		f := map[string]any{"key": key, "title": title, "source": source}
		if withFields {
			f["fields"] = fields
		} else {
			var n []json.RawMessage
			_ = json.Unmarshal(fields, &n)
			f["fields"] = len(n)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GET /admin/v1/crm/requirements/{slug}?degree=ba|ma: one university's lists (both programmes without degree).
func (m *Module) requirementList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	degree := r.URL.Query().Get("degree")
	if degree != "" && !slices.Contains(reqDegrees, degree) {
		return httpx.BadRequest("degree must be ba or ma")
	}
	s, err := m.schoolBySlug(ctx, cut(chi.URLParam(r, "slug"), 120))
	if err != nil {
		return err
	}
	lists := map[string][]reqDocOut{}
	for _, deg := range reqDegrees {
		if degree != "" && deg != degree {
			continue
		}
		docs, ok, err := m.requirementDocs(ctx, s.ID, deg)
		if err != nil {
			return err
		}
		if ok {
			lists[deg] = docs
		}
	}
	if degree != "" && lists[degree] == nil {
		return httpx.NewError(http.StatusNotFound, "no_list", "This university has no list for this programme.")
	}
	return httpx.OK(w, map[string]any{"school": s, "lists": lists, "sections": sectionsOut()})
}

func (m *Module) schoolBySlug(ctx context.Context, slug string) (reqSchoolRef, error) {
	var s reqSchoolRef
	err := m.d.DB.QueryRow(ctx, `select id::text, slug, name, name_ko from app.schools where slug = $1`, slug).Scan(&s.ID, &s.Slug, &s.Name, &s.NameKo)
	if db.IsNoRows(err) {
		return s, httpx.NewError(http.StatusNotFound, "no_school", "No such university.")
	}
	return s, err
}

// requirementDocs reads one list in order; ok is false when the university has no list for the programme.
func (m *Module) requirementDocs(ctx context.Context, schoolID, degree string) ([]reqDocOut, bool, error) {
	var one int
	err := m.d.DB.QueryRow(ctx, `select 1 from app.school_requirement_sets where school_id = $1 and degree = $2`, schoolID, degree).Scan(&one)
	if db.IsNoRows(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := m.d.DB.Query(ctx, `select code, position, section, kind, number, title, conditional, lines, parts
		from app.school_requirements where school_id = $1 and degree = $2 order by position`, schoolID, degree)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []reqDocOut{}
	for rows.Next() {
		var d reqDocOut
		var parts []byte
		if err := rows.Scan(&d.Code, &d.Position, &d.Section, &d.Kind, &d.Number, &d.Title, &d.Conditional, &d.Lines, &parts); err != nil {
			return nil, false, err
		}
		d.Parts = []reqPartOut{}
		_ = json.Unmarshal(parts, &d.Parts)
		for i := range d.Parts {
			d.Parts[i].Lines = nonNil(d.Parts[i].Lines)
		}
		out = append(out, d)
	}
	return out, true, rows.Err()
}

// itemSchool is what a university item says about its school and programme.
type itemSchool struct {
	Name    string // the Bitrix24 list value, or the typed name for "Бусад"
	Program string
}

// readItemSchool reads a Seoul university item's school (the first filled of the five slot fields: each slot's
// robot fills its own) and programme from Bitrix24.
func (m *Module) readItemSchool(ctx context.Context, it item) itemSchool {
	p := m.portalNow(ctx, false).Portal
	var out itemSchool
	for _, code := range sortedKeys(rules.Schools.OtherName["1050"]) {
		v := first(it[code])
		if isEmpty(v, "") {
			continue
		}
		out.Name = m.schoolName(ctx, p, spa(), code, v)
		if isOtherOption(out.Name) {
			out.Name = strings.TrimFunc(jsString(it[rules.KR.OtherName]), isJSSpace)
		}
		break
	}
	if v := first(it[programField]); !isEmpty(v, "") {
		out.Program = m.schoolName(ctx, p, spa(), programField, v)
	}
	return out
}

// matchSchool finds the app school a Bitrix24 school name means: none, one, or (if the name fits several) none
// with the candidates.
func (m *Module) matchSchool(ctx context.Context, name string) (*reqSchoolRef, []reqSchoolRef, error) {
	key := normSchool(name)
	if key == "" {
		return nil, nil, nil
	}
	rows, err := m.d.DB.Query(ctx, `select id::text, slug, name, name_ko from app.schools where $1 = any(match_names) order by slug`, key)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var found []reqSchoolRef
	for rows.Next() {
		var s reqSchoolRef
		if err := rows.Scan(&s.ID, &s.Slug, &s.Name, &s.NameKo); err != nil {
			return nil, nil, err
		}
		found = append(found, s)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(found) == 1 {
		return &found[0], nil, nil
	}
	return nil, found, nil
}

// GET /admin/v1/crm/flow/requirements/{et}/{id}?school=&degree=: a Seoul university item's document list and where
// each document stands. The university and programme come from the item; school (a slug) and degree override them,
// for an item whose university isn't recognised or whose programme isn't bachelor's or master's.
func (m *Module) itemRequirements(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	if et != spa() {
		return httpx.BadRequest("Only a university item (Үндсэн анги, SPA 1050) has a document list.")
	}
	ctx := r.Context()
	it, ref, err := m.loadItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !CanRead(personaFrom(ctx), ref) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "You can’t open this record.")
	}
	q := r.URL.Query()
	from := m.readItemSchool(ctx, it)
	part := ""
	switch int(num(it["categoryId"])) {
	case rules.KR.SPA["MN"]:
		part = "MN"
	case rules.KR.SPA["KR"]:
		part = "KR"
	}
	out := map[string]any{"item": map[string]any{"entityTypeId": et, "id": id, "categoryId": it["categoryId"], "part": part},
		"bitrixSchool": from.Name, "bitrixProgram": from.Program, "school": nil, "candidates": []reqSchoolRef{},
		"degree": nil, "degrees": []string{}, "documents": []reqDocOut{}, "summary": nil, "sections": sectionsOut()}

	var school *reqSchoolRef
	if slug := q.Get("school"); slug != "" {
		s, err := m.schoolBySlug(ctx, cut(slug, 120))
		if err != nil {
			return err
		}
		school = &s
		out["schoolFrom"] = "chosen"
	} else {
		s, candidates, err := m.matchSchool(ctx, from.Name)
		if err != nil {
			return err
		}
		school = s
		out["candidates"] = nonNil(candidates)
		out["schoolFrom"] = "bitrix"
	}
	if school == nil {
		return httpx.OK(w, out)
	}
	out["school"] = school

	have := []string{}
	if err := func() error {
		rows, err := m.d.DB.Query(ctx, `select degree from app.school_requirement_sets where school_id = $1 order by degree`, school.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				return err
			}
			have = append(have, d)
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	out["degrees"] = have
	degree := degreeOf(from.Program)
	out["degreeFrom"] = "bitrix"
	if d := q.Get("degree"); d != "" {
		if !slices.Contains(reqDegrees, d) {
			return httpx.BadRequest("degree must be ba or ma")
		}
		degree, out["degreeFrom"] = d, "chosen"
	}
	if degree == "" || !slices.Contains(have, degree) {
		return httpx.OK(w, out)
	}
	out["degree"] = degree
	docs, _, err := m.requirementDocs(ctx, school.ID, degree)
	if err != nil {
		return err
	}
	statuses, err := m.requirementStatuses(ctx, et, id, school.ID, degree)
	if err != nil {
		return err
	}
	summary := map[string]int{"required": 0}
	documents := 0
	for i := range docs {
		d := &docs[i]
		d.Status = statuses[d.Code]
		for j := range d.Parts {
			d.Parts[j].Status = statuses[d.Parts[j].Code]
		}
		if d.Kind != "document" {
			continue
		}
		documents++
		if d.Status == nil {
			summary["required"]++
		} else {
			summary[d.Status.Status]++
		}
	}
	out["documents"] = docs
	out["summary"] = map[string]any{"documents": documents, "byStatus": summary}
	return httpx.OK(w, out)
}

func (m *Module) requirementStatuses(ctx context.Context, et int, id int64, schoolID, degree string) (map[string]*reqStatusOut, error) {
	rows, err := m.d.DB.Query(ctx, `select code, status, note, updated_by, updated_at from app.crm_requirement_status
		where entity_type_id = $1 and item_id = $2 and school_id = $3 and degree = $4`, et, id, schoolID, degree)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*reqStatusOut{}
	for rows.Next() {
		var code string
		var s reqStatusOut
		var at time.Time
		if err := rows.Scan(&code, &s.Status, &s.Note, &s.By, &at); err != nil {
			return nil, err
		}
		s.At = at.UTC().Format(d1Time)
		out[code] = &s
	}
	return out, rows.Err()
}

// PUT /admin/v1/crm/flow/requirements/{et}/{id} {school, degree, code, status, note}: where one document (or one
// paper of a bundle) stands. status "required" clears it; "returned" needs a note saying what to fix.
func (m *Module) putItemRequirement(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	if et != spa() {
		return httpx.BadRequest("Only a university item (Үндсэн анги, SPA 1050) has a document list.")
	}
	var in struct {
		School string `json:"school"`
		Degree string `json:"degree"`
		Code   string `json:"code"`
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Note = utf16Cut(strings.TrimFunc(in.Note, isJSSpace), 1000)
	if !slices.Contains(reqDegrees, in.Degree) {
		return httpx.BadRequest("degree must be ba or ma")
	}
	if in.Status != "required" && !slices.Contains(reqStatuses, in.Status) {
		return httpx.BadRequest("Unknown status.")
	}
	if in.Status == "returned" && in.Note == "" {
		return httpx.NewError(http.StatusBadRequest, "note_required", "Say what to fix when you return a document.")
	}
	ctx := r.Context()
	_, ref, err := m.loadItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	school, err := m.schoolBySlug(ctx, cut(in.School, 120))
	if err != nil {
		return err
	}
	var title string
	err = m.d.DB.QueryRow(ctx, `select coalesce((select p->>'title' from jsonb_array_elements(parts) p where p->>'code' = $3 limit 1), title)
		from app.school_requirements
		where school_id = $1 and degree = $2 and kind = 'document'
			and (code = $3 or parts @> jsonb_build_array(jsonb_build_object('code', $3::text)))`,
		school.ID, in.Degree, in.Code).Scan(&title)
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusNotFound, "no_document", "This document isn’t on the university’s list.")
	}
	if err != nil {
		return err
	}
	var before any
	var prevStatus, prevNote string
	err = m.d.DB.QueryRow(ctx, `select status, note from app.crm_requirement_status
		where entity_type_id = $1 and item_id = $2 and school_id = $3 and degree = $4 and code = $5`,
		et, id, school.ID, in.Degree, in.Code).Scan(&prevStatus, &prevNote)
	if err == nil {
		before = map[string]string{"status": prevStatus, "note": prevNote}
	} else if !db.IsNoRows(err) {
		return err
	}
	var after any
	if in.Status == "required" {
		if _, err := m.d.DB.Exec(ctx, `delete from app.crm_requirement_status
			where entity_type_id = $1 and item_id = $2 and school_id = $3 and degree = $4 and code = $5`,
			et, id, school.ID, in.Degree, in.Code); err != nil {
			return err
		}
	} else {
		a := actualFrom(ctx)
		by := a.Name
		if by == "" {
			by = a.Email
		}
		if _, err := m.d.DB.Exec(ctx, `insert into app.crm_requirement_status (entity_type_id, item_id, school_id, degree, code, status, note, updated_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8)
			on conflict (entity_type_id, item_id, school_id, degree, code) do update
			set status = excluded.status, note = excluded.note, updated_by = excluded.updated_by, updated_at = now()`,
			et, id, school.ID, in.Degree, in.Code, in.Status, in.Note, by); err != nil {
			return err
		}
		after = map[string]string{"status": in.Status, "note": in.Note}
	}
	if before != nil || after != nil {
		m.logAction(ctx, "requirement.status", et, id, LogData{Title: school.Name, Via: "person",
			Changes: []Change{{Code: "REQ." + in.Degree + "." + in.Code, Label: utf16Cut(title, 200), Before: before, After: after}}})
	}
	return httpx.OK(w, map[string]any{"ok": true})
}
