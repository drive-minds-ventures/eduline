package schools

// MU-6: adding a school and editing what the student app shows. The app reads app.school_pages (summary for the
// list, detail for the page), not the app.schools row, and a page's name is often the school's with its campus
// ("Hanyang University (Seoul)"). So the dashboard edits each page's own fields, and those changes reach the app
// directly; the school row keeps the name the checklists and Bitrix24 matching use.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The regions the app knows (apps/student/src/data/types.ts Region). A page's region must be one of them.
var regions = []string{"Seoul", "Incheon", "Gyeonggi", "Daegu", "Busan", "Daejeon", "Chungnam", "Gyeongbuk"}

var kinds = []string{"university", "college", "language_school", "academy"}

// adminPage names one of a school's app pages (AdminSchoolPage in openapi.yaml); pages.go reads and saves its content.
type adminPage struct {
	ID    string `json:"id"`
	Level string `json:"level"`
	Name  string `json:"name"`
}

// adminSchoolDetail: one school with its pages and (language centres) the details the app shows.
type adminSchoolDetail struct {
	adminSchool
	NameKo  *string         `json:"nameKo"`
	Details json.RawMessage `json:"details"`
	Pages   []adminPage     `json:"pages"`
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (m *Module) loadDetail(ctx context.Context, q querier, id string) (adminSchoolDetail, error) {
	var out adminSchoolDetail
	s, err := scanAdmin(q.QueryRow(ctx, adminCols+` where id = $1`, id))
	if db.IsNoRows(err) {
		return out, httpx.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	out.adminSchool = s
	if err := q.QueryRow(ctx, `select name_ko, details from app.schools where id = $1`, id).Scan(&out.NameKo, &out.Details); err != nil {
		return out, err
	}
	rows, err := q.Query(ctx, `select id, level, coalesce(summary->>'name', id) from app.school_pages where school_id = $1 order by position, id`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Pages = []adminPage{}
	for rows.Next() {
		var p adminPage
		if err := rows.Scan(&p.ID, &p.Level, &p.Name); err != nil {
			return out, err
		}
		out.Pages = append(out.Pages, p)
	}
	return out, rows.Err()
}

// GET /admin/v1/schools/{id} → AdminSchoolDetail
func (m *Module) adminGet(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	d, err := m.loadDetail(r.Context(), m.d.DB, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, d)
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(name string) string {
	s := strings.Trim(slugRE.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	return s
}

// levelsFor: the app pages a new school gets, from its kind and degrees.
func levelsFor(kind string, degrees []string) []string {
	switch kind {
	case "college":
		return []string{"college"}
	case "university":
		var out []string
		if len(degrees) == 0 || slices.Contains(degrees, "ba") {
			out = append(out, "undergrad")
		}
		if slices.Contains(degrees, "ma") || slices.Contains(degrees, "phd") {
			out = append(out, "grad")
		}
		return out
	}
	return nil // language centres and academies have no university page
}

var levelPrefix = map[string]string{"undergrad": "u-", "grad": "g-", "college": "c-"}

// newPage: an empty page in the shape the app reads (University and UniversityDetail in the app's types.ts):
// no programmes, fees or rounds yet. Staff fill in the fields the dashboard edits; the rest stays empty.
func newPage(id, slug, level, name, nameKo, region string) (summary, detail map[string]any) {
	summary = map[string]any{
		"id": id, "slug": slug, "name": name, "level": level, "region": region, "rounds": []any{},
		"tuitionMin": nil, "tuitionMax": nil, "appFee": nil, "agencyFee": nil, "scholMax": 0, "fullScholarship": false,
		"womenOnly": false, "interview": "no", "english": false, "topikNotRequired": false, "dormMin": nil,
		"hasDormFees": false, "fields": []any{}, "programCount": 0, "scholarshipCount": 0, "related": []any{},
		"maps": []any{}, "search": strings.ToLower(name),
		"lang": map[string]any{"topik": nil, "level": nil, "ielts": nil, "grad": nil, "route": nil, "noScore": false,
			"atStart": false, "ieltsSomePrograms": false},
	}
	overview := map[string]any{"University": name}
	if nameKo != "" {
		summary["koreanName"] = nameKo
		overview["Korean name"] = nameKo
	}
	detail = map[string]any{"id": id, "overview": overview, "programs": []any{}, "tuition": []any{}, "scholarships": []any{}, "dorms": []any{}}
	return summary, detail
}

// POST /admin/v1/schools {name, nameKo?, city, kind, degrees?} → AdminSchoolDetail (editor). The school starts
// hidden; a university or college gets an empty app page per level (its region is the city, one of the app's
// regions), which staff fill in before showing it.
func (m *Module) adminCreate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var in struct {
		Name    string   `json:"name"`
		NameKo  string   `json:"nameKo"`
		City    string   `json:"city"`
		Kind    string   `json:"kind"`
		Degrees []string `json:"degrees"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Name, in.NameKo, in.City = strings.TrimSpace(in.Name), strings.TrimSpace(in.NameKo), strings.TrimSpace(in.City)
	if in.Kind == "" {
		in.Kind = "university"
	}
	switch {
	case in.Name == "" || len(in.Name) > 200:
		return httpx.BadRequest("name must be 1 to 200 characters")
	case !slices.Contains(kinds, in.Kind):
		return httpx.BadRequest("kind must be university, college, language_school or academy")
	case in.City == "":
		return httpx.BadRequest("city is required")
	}
	for _, d := range in.Degrees {
		if !slices.Contains([]string{"ba", "ma", "phd", "d4", "college"}, d) {
			return httpx.BadRequest("degrees: ba, ma, phd, d4 or college")
		}
	}
	levels := levelsFor(in.Kind, in.Degrees)
	if len(levels) > 0 && !slices.Contains(regions, in.City) {
		return httpx.BadRequest("a university or college's city must be one of the app's regions: " + strings.Join(regions, ", "))
	}
	base := slugify(in.Name)
	if base == "" {
		base = "school"
	}
	if in.Kind == "language_school" && !strings.HasSuffix(base, "-klc") {
		base += "-klc"
	}

	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	slug := base
	for n := 2; ; n++ {
		var taken bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.schools where slug = $1)
			or exists (select 1 from app.school_pages where id = any($2))`, slug, pageIDs(slug, levels)).Scan(&taken); err != nil {
			return err
		}
		if !taken {
			break
		}
		slug = fmt.Sprintf("%s-%d", base, n)
	}
	var id string
	// match_names: what the consultants' checklists find the school by when Bitrix24 names it.
	names := []string{}
	for _, n := range []string{in.Name, in.NameKo} {
		if n = crm.NormalizeSchoolName(n); n != "" {
			names = append(names, n)
		}
	}
	if err := tx.QueryRow(ctx, `insert into app.schools (slug, name, name_ko, city, kind, degrees, match_names, published, sort)
		values ($1, $2, nullif($3, ''), $4, $5, $6, $7, false, coalesce((select max(sort) + 10 from app.schools), 0)) returning id`,
		slug, in.Name, in.NameKo, in.City, in.Kind, nonNilOf(in.Degrees), names).Scan(&id); err != nil {
		return err
	}
	for _, level := range levels {
		if err := insertPage(ctx, tx, id, slug, level, in.Name, in.NameKo, in.City); err != nil {
			return err
		}
	}
	out, err := m.loadDetail(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "school.create", "school:"+slug, map[string]any{"after": out}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

// insertPage adds an empty app page and links it with the school's other pages (the app's "bachelor's page",
// "master's page" links).
func insertPage(ctx context.Context, tx pgx.Tx, schoolID, slug, level, name, nameKo, region string) error {
	pid := levelPrefix[level] + slug
	summary, detail := newPage(pid, slug, level, name, nameKo, region)
	if _, err := tx.Exec(ctx, `insert into app.school_pages (id, school_id, level, position, summary, detail)
		values ($1, $2, $3, coalesce((select max(position) + 1 from app.school_pages), 0),
			$4::jsonb || jsonb_build_object('related', coalesce((select jsonb_agg(id order by position, id) from app.school_pages where school_id = $2), '[]')), $5)`,
		pid, schoolID, level, summary, detail); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update app.school_pages set summary = jsonb_set(summary, '{related}', coalesce(summary->'related', '[]') || to_jsonb($2::text))
		where school_id = $1 and id <> $2`, schoolID, pid)
	return err
}

// POST /admin/v1/schools/{id}/pages {level} → AdminSchoolDetail (editor): an empty app page for a university or
// college that has none for this level. Its region starts as Seoul unless the school's city is one of the app's.
func (m *Module) adminAddPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	var in struct {
		Level string `json:"level"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if levelPrefix[in.Level] == "" {
		return httpx.BadRequest("level must be undergrad, grad or college")
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var slug, name, nameKo, city, kind string
	err = tx.QueryRow(ctx, `select slug, name, coalesce(name_ko, ''), city, kind from app.schools where id = $1 for update`, id).
		Scan(&slug, &name, &nameKo, &city, &kind)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if kind != "university" && kind != "college" {
		return httpx.BadRequest("only a university or college has app pages")
	}
	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.school_pages where (school_id = $1 and level = $2) or id = $3)`,
		id, in.Level, levelPrefix[in.Level]+slug).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return httpx.NewError(http.StatusConflict, "page_exists", "This school already has a page for this level.")
	}
	if !slices.Contains(regions, city) {
		city = regions[0]
	}
	if err := insertPage(ctx, tx, id, slug, in.Level, name, nameKo, city); err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "school.page.create", "school_page:"+levelPrefix[in.Level]+slug, nil); err != nil {
		return err
	}
	out, err := m.loadDetail(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func pageIDs(slug string, levels []string) []string {
	out := []string{}
	for _, l := range levels {
		out = append(out, levelPrefix[l]+slug)
	}
	return out
}

// languageDetails checks a PATCH's details: only for a language centre, only the keys the app reads, each the
// right type. It returns what to merge and the keys to remove (sent as null).
func languageDetails(kind string, in map[string]json.RawMessage) (merge map[string]json.RawMessage, drop []string, err error) {
	merge, drop = map[string]json.RawMessage{}, []string{}
	if len(in) == 0 {
		return merge, drop, nil
	}
	if kind != "language_school" {
		return nil, nil, httpx.BadRequest("details are only for language centres")
	}
	for k, v := range in {
		if len(v) == 0 || string(v) == "null" { // a JSON null decodes to an empty RawMessage
			drop = append(drop, k)
			continue
		}
		var ok bool
		switch k {
		case "shortName", "fullName", "district", "openTerm", "dormNote", "paymentNote":
			var s string
			ok = json.Unmarshal(v, &s) == nil && len(s) <= 300
		case "installments", "noDorm":
			var b bool
			ok = json.Unmarshal(v, &b) == nil
		case "terms":
			var t []struct {
				Term  string `json:"term"`
				Month string `json:"month"`
			}
			ok = json.Unmarshal(v, &t) == nil && len(t) <= 8
		case "fees":
			var f map[string]string
			ok = json.Unmarshal(v, &f) == nil
			for fk := range f {
				ok = ok && slices.Contains([]string{"registration", "tuition", "dorm"}, fk)
			}
		default:
			return nil, nil, httpx.BadRequest("unknown detail " + k)
		}
		if !ok {
			return nil, nil, httpx.BadRequest("details." + k + " has the wrong type")
		}
		merge[k] = v
	}
	return merge, drop, nil
}
