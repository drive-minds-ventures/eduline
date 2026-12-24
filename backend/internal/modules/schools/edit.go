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
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The regions the app knows (apps/student/src/data/types.ts Region). A page's region must be one of them.
var regions = []string{"Seoul", "Incheon", "Gyeonggi", "Daegu", "Busan", "Daejeon", "Chungnam", "Gyeongbuk"}

var kinds = []string{"university", "college", "language_school", "academy"}

// adminPage is the part of a page the dashboard edits (AdminSchoolPage in openapi.yaml).
type adminPage struct {
	ID            string  `json:"id"`
	Level         string  `json:"level"`
	Name          string  `json:"name"`
	KoreanName    string  `json:"koreanName"`
	Region        string  `json:"region"`
	Campus        string  `json:"campus"`
	Intake        string  `json:"intake"`
	SemesterStart string  `json:"semesterStart"`
	TuitionMin    *int64  `json:"tuitionMin"`
	TuitionMax    *int64  `json:"tuitionMax"`
	AppFee        *int64  `json:"appFee"`
	AgencyFee     *int64  `json:"agencyFee"`
	Position      int     `json:"position"`
	UpdatedAt     *string `json:"updatedAt"`
	// From the page's detail (the app's Тойм and Төлбөр tabs), not its summary
	AppFeeText string       `json:"appFeeText"`
	Tuition    []tuitionRow `json:"tuition"`
}

// One row of a page's Төлбөр tab (detail.tuition). The list's tuition range (summary) comes from these rows.
type tuitionRow struct {
	Group       string `json:"group"`
	AppliesTo   string `json:"appliesTo,omitempty"`
	PerSemester *int64 `json:"perSemester"`
	OneTime     *int64 `json:"oneTime"`
	Basis       string `json:"basis,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

// The detail.overview label the app shows the application fee under (Тойм tab).
const appFeeLabel = "Application fee (KRW)"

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
	rows, err := q.Query(ctx, `select id, level, position, summary, to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		  coalesce(detail->'overview'->>$2, ''), coalesce(detail->'tuition', '[]')
		from app.school_pages where school_id = $1 order by position, id`, id, appFeeLabel)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Pages = []adminPage{}
	for rows.Next() {
		var p adminPage
		var summary, tuition []byte
		var appFeeText string
		if err := rows.Scan(&p.ID, &p.Level, &p.Position, &summary, &p.UpdatedAt, &appFeeText, &tuition); err != nil {
			return out, err
		}
		if err := json.Unmarshal(summary, &p); err != nil {
			return out, err
		}
		p.AppFeeText = appFeeText
		p.Tuition = []tuitionRow{}
		if err := json.Unmarshal(tuition, &p.Tuition); err != nil {
			return out, err
		}
		p.ID = strings.TrimSpace(p.ID)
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
	if err := tx.QueryRow(ctx, `insert into app.schools (slug, name, name_ko, city, kind, degrees, published, sort)
		values ($1, $2, nullif($3, ''), $4, $5, $6, false, coalesce((select max(sort) + 10 from app.schools), 0)) returning id`,
		slug, in.Name, in.NameKo, in.City, in.Kind, nonNil(in.Degrees)).Scan(&id); err != nil {
		return err
	}
	for _, level := range levels {
		pid := levelPrefix[level] + slug
		summary, detail := newPage(pid, slug, level, in.Name, in.NameKo, in.City)
		if _, err := tx.Exec(ctx, `insert into app.school_pages (id, school_id, level, position, summary, detail)
			values ($1, $2, $3, coalesce((select max(position) + 1 from app.school_pages), 0), $4, $5)`,
			pid, id, level, summary, detail); err != nil {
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

func pageIDs(slug string, levels []string) []string {
	out := []string{}
	for _, l := range levels {
		out = append(out, levelPrefix[l]+slug)
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// The page fields the dashboard edits, and the overview label (detail.overview) each one is also shown under.
var pageOverview = map[string]string{
	"name": "University", "koreanName": "Korean name", "campus": "Campus / location", "intake": "Intake",
	"semesterStart": "Semester start",
}

// PATCH /admin/v1/schools/{id}/pages/{pageID} {name?, koreanName?, region?, campus?, intake?, semesterStart?,
// appFee?, appFeeText?, agencyFee?, tuition?} → AdminSchoolDetail (editor). Writes the page's summary (the app's
// list) and the same text in its detail's overview (the app's page). An empty text clears it; a fee may be null.
// The list and the page must agree, so: tuition (the Төлбөр tab's rows) also sets the list's tuition range, and
// appFee also sets the Тойм tab's application fee text, unless appFeeText says what that text is.
func (m *Module) adminPatchPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id, pageID := chi.URLParam(r, "id"), chi.URLParam(r, "pageID")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	var raw map[string]json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return err
	}
	set := map[string]any{}      // summary fields
	overview := map[string]any{} // detail.overview labels (nil removes)
	var tuition []tuitionRow     // detail.tuition, when given
	feeText, hasFeeText := "", false
	for k, v := range raw {
		switch k {
		case "name", "koreanName", "region", "campus", "intake", "semesterStart":
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return httpx.BadRequest(k + " must be text")
			}
			s = strings.TrimSpace(s)
			switch {
			case k == "name" && (s == "" || len(s) > 200):
				return httpx.BadRequest("name must be 1 to 200 characters")
			case k == "region" && !slices.Contains(regions, s):
				return httpx.BadRequest("region must be one of " + strings.Join(regions, ", "))
			case len(s) > 300:
				return httpx.BadRequest(k + " is too long")
			}
			if s == "" && k != "name" && k != "region" {
				set[k] = nil
			} else {
				set[k] = s
			}
			if label, ok := pageOverview[k]; ok {
				overview[label] = set[k]
			}
		case "appFee", "agencyFee":
			var n *int64
			if err := json.Unmarshal(v, &n); err != nil || !won(n) {
				return httpx.BadRequest(k + " must be a whole number of won, or null")
			}
			set[k] = n
		case "appFeeText":
			if err := json.Unmarshal(v, &feeText); err != nil {
				return httpx.BadRequest("appFeeText must be text")
			}
			feeText, hasFeeText = strings.TrimSpace(feeText), true
			if len(feeText) > 300 {
				return httpx.BadRequest("appFeeText is too long")
			}
		case "tuition":
			rows, err := tuitionRows(v)
			if err != nil {
				return err
			}
			tuition = rows
			set["tuitionMin"], set["tuitionMax"] = tuitionRange(rows)
		default:
			return httpx.BadRequest("unknown field " + k)
		}
	}
	if fee, ok := set["appFee"]; ok && !hasFeeText {
		feeText, hasFeeText = wonText(fee.(*int64)), true
	}
	if hasFeeText {
		overview[appFeeLabel] = nilIfEmpty(feeText)
	}
	if len(set) == 0 && len(overview) == 0 {
		return httpx.BadRequest("nothing to change")
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var before []byte
	err = tx.QueryRow(ctx, `select summary from app.school_pages where id = $1 and school_id = $2 for update`, pageID, id).Scan(&before)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	// jsonb_strip_nulls only on the patch's own text fields would lose explicit nulls for fees, so: merge, then drop
	// the keys set to null that the app reads as optional text.
	if _, err := tx.Exec(ctx, `
		update app.school_pages set
		  summary = (summary || $3::jsonb) - (select coalesce(array_agg(k), '{}') from jsonb_each($3::jsonb) e(k, v)
		                                        where v = 'null' and k in ('koreanName', 'campus', 'intake', 'semesterStart')),
		  detail = jsonb_set(jsonb_set(detail, '{overview}', jsonb_strip_nulls(coalesce(detail->'overview', '{}') || $4::jsonb)),
		                     '{tuition}', coalesce($5::jsonb, detail->'tuition', '[]'))
		where id = $1 and school_id = $2`, pageID, id, set, overview, tuitionJSON(tuition)); err != nil {
		return err
	}
	out, err := m.loadDetail(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "school.page.update", "school_page:"+pageID,
		map[string]any{"before": json.RawMessage(before), "change": set, "overview": overview, "tuition": tuition}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, out)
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

func won(n *int64) bool { return n == nil || (*n >= 0 && *n <= 1_000_000_000) }

// wonText: 123000 → "123,000" (how the Тойм tab writes amounts); nil → "".
func wonText(n *int64) string {
	if n == nil {
		return ""
	}
	d := strconv.FormatInt(*n, 10)
	for i := len(d) - 3; i > 0; i -= 3 {
		d = d[:i] + "," + d[i:]
	}
	return d
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// tuitionRows checks the Төлбөр tab's rows: each has a group (its name), amounts are whole won or null.
func tuitionRows(v json.RawMessage) ([]tuitionRow, error) {
	var rows []tuitionRow
	if err := json.Unmarshal(v, &rows); err != nil {
		return nil, httpx.BadRequest("tuition must be a list of rows")
	}
	if len(rows) > 50 {
		return nil, httpx.BadRequest("tuition has too many rows")
	}
	out := make([]tuitionRow, 0, len(rows))
	for i, r := range rows {
		r.Group, r.AppliesTo, r.Basis, r.Notes = strings.TrimSpace(r.Group), strings.TrimSpace(r.AppliesTo), strings.TrimSpace(r.Basis), strings.TrimSpace(r.Notes)
		row := strconv.Itoa(i + 1)
		switch {
		case r.Group == "" || len(r.Group) > 200:
			return nil, httpx.BadRequest("tuition row " + row + " needs a name of up to 200 characters")
		case len(r.AppliesTo) > 300 || len(r.Basis) > 300 || len(r.Notes) > 500:
			return nil, httpx.BadRequest("tuition row " + row + " has too long a text")
		case !won(r.PerSemester) || !won(r.OneTime):
			return nil, httpx.BadRequest("tuition row " + row + ": amounts must be whole numbers of won, or empty")
		}
		out = append(out, r)
	}
	return out, nil
}

// tuitionRange: the lowest and highest per-semester fee of the rows (nil when none has one), for the list.
func tuitionRange(rows []tuitionRow) (lo, hi *int64) {
	for _, r := range rows {
		if r.PerSemester == nil {
			continue
		}
		if lo == nil || *r.PerSemester < *lo {
			lo = r.PerSemester
		}
		if hi == nil || *r.PerSemester > *hi {
			hi = r.PerSemester
		}
	}
	return lo, hi
}

// tuitionJSON: the rows to write, or nil to keep the page's rows.
func tuitionJSON(rows []tuitionRow) []byte {
	if rows == nil {
		return nil
	}
	b, _ := json.Marshal(rows) //nolint:errchkjson // plain struct of strings and numbers
	return b
}
