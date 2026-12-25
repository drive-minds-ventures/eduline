package crm

// D4 students in Korea, term by term (1 to 8): attendance, passed or not, the grade (app.korea_terms). Bitrix24 has fields
// for terms 1-4 only. What is typed here for those is written there too, and what is only there is shown here.

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const d4KoreaCategory = 43

// d4TermStages: terms 1-8 in pipeline 43.
var d4TermStages = []string{"DT1042_43:NEW", "DT1042_43:UC_B2PLD6", "DT1042_43:UC_NO8FO5", "DT1042_43:UC_75D61X",
	"DT1042_43:UC_F7CJBG", "DT1042_43:UC_HV72R8", "DT1042_43:UC_5XGBMF", "DT1042_43:UC_ZRMNIE"}

// d4TermFields: n-р улирлын ирц, тэнцсэн эсэх, дүн.
var d4TermFields = []struct {
	attendance, passed, grade string
}{
	{"UF_CRM_9_1790892224280", "UF_CRM_9_1790892204605", "UF_CRM_9_1790892234779"},
	{"UF_CRM_9_1790893284549", "UF_CRM_9_1790893239889", "UF_CRM_9_1790893296720"},
	{"UF_CRM_9_1790893365277", "UF_CRM_9_1790893353362", "UF_CRM_9_1790893375294"},
	{"UF_CRM_9_1790893432284", "UF_CRM_9_1790893422358", "UF_CRM_9_1790893441405"},
}

type koreaTerm struct {
	Term        int        `json:"term"`
	Attendance  *float64   `json:"attendance"`
	Passed      *bool      `json:"passed"`
	Grade       string     `json:"grade"`
	Note        string     `json:"note"`
	Level       string     `json:"level"` // "" | warn | urgent | legal
	ContactedAt *time.Time `json:"contactedAt"`
}

var percentRe = regexp.MustCompile(`\d+(?:[.,]\d+)?`)

// percentOf reads attendance as staff wrote it in Bitrix24: "85", "85.5%", "ирц 85%". nil when there is no sensible one.
func percentOf(v any) *float64 {
	n, err := strconv.ParseFloat(strings.Replace(percentRe.FindString(jsString(v)), ",", ".", 1), 64)
	if err != nil || n < 0 || n > 100 {
		return nil
	}
	return &n
}

// passOption: the list's option for passed (ТЭНЦСЭН) or not (ТЭНЦЭЭГҮЙ), "" when the portal has none.
func passOption(p *Portal, code string, passed bool) string {
	if d := p.Fields[strconv.Itoa(spD4)][code]; d != nil {
		for _, o := range d.Items {
			if strings.Contains(strings.ToUpper(o.Value), "ТЭНЦЭЭГҮЙ") != passed {
				return o.ID
			}
		}
	}
	return ""
}

// termsOf: the terms something is known about, from the item's fields and our rows. Ours wins.
func termsOf(p *Portal, it item, ours map[int]koreaTerm, l attendanceLimits) []koreaTerm {
	out := []koreaTerm{}
	for n := 1; n <= len(d4TermStages); n++ {
		t, known := ours[n]
		t.Term = n
		if n <= len(d4TermFields) {
			f := d4TermFields[n-1]
			if t.Attendance == nil {
				t.Attendance = percentOf(it[f.attendance])
			}
			if t.Passed == nil && !bxEmpty(it[f.passed]) {
				yes := jsString(first(it[f.passed])) == passOption(p, f.passed, true)
				t.Passed = &yes
			}
			if t.Grade == "" {
				t.Grade = strings.TrimSpace(jsString(it[f.grade]))
			}
		}
		t.Level = l.level(t.Attendance)
		if known || t.Attendance != nil || t.Passed != nil || t.Grade != "" {
			out = append(out, t)
		}
	}
	return out
}

func (m *Module) ourTerms(ctx context.Context, items []int64) (map[int64]map[int]koreaTerm, error) {
	rows, err := m.d.DB.Query(ctx, `select item_id, term, attendance::float8, passed, grade, note, contacted_at from app.korea_terms where item_id = any($1)`, items)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]map[int]koreaTerm{}
	for rows.Next() {
		var id int64
		var t koreaTerm
		if err := rows.Scan(&id, &t.Term, &t.Attendance, &t.Passed, &t.Grade, &t.Note, &t.ContactedAt); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[int]koreaTerm{}
		}
		out[id][t.Term] = t
	}
	return out, rows.Err()
}

// koreaItem: a D4 student in Korea this person may work on, and the term of the path.
func (m *Module) koreaItem(r *http.Request) (item, int, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, 0, err
	}
	n, err := strconv.Atoi(chi.URLParam(r, "term"))
	if err != nil || n < 1 || n > len(d4TermStages) {
		return nil, 0, httpx.BadRequest("term must be 1 to 8")
	}
	it, ref, err := m.ownItem(r.Context(), spD4, id)
	if err != nil {
		return nil, 0, err
	}
	if !CanEdit(personaFrom(r.Context()), ref) {
		return nil, 0, errCantEdit
	}
	if ref.CategoryID != d4KoreaCategory {
		return nil, 0, httpx.NewError(http.StatusBadRequest, "bad_stage", "This student is not in Korea yet.")
	}
	return it, n, nil
}

// PUT /admin/v1/crm/terms/{id}/{term}  {attendance, passed, grade, note}: the term as it should be. A new attendance asks
// for the family to be contacted again. Saying whether the student passed ends the term: the card goes on to the next.
func (m *Module) putTerm(w http.ResponseWriter, r *http.Request) error {
	it, n, err := m.koreaItem(r)
	if err != nil {
		return err
	}
	var in struct {
		Attendance *float64 `json:"attendance"`
		Passed     *bool    `json:"passed"`
		Grade      string   `json:"grade"`
		Note       string   `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if in.Attendance != nil && (*in.Attendance < 0 || *in.Attendance > 100) {
		return httpx.NewError(http.StatusBadRequest, "bad_value", "Ирц 0–100 хувь байна.")
	}
	in.Grade, in.Note = textIn(in.Grade, 200), textIn(in.Note, 1000)
	ctx, id := r.Context(), num(it["id"])
	portal := m.portalNow(ctx, false).Portal

	label := strconv.Itoa(n) + "-р улирлын "
	changes := []Change{}
	fields := map[string]any{}
	if n <= len(d4TermFields) {
		f := d4TermFields[n-1]
		put := func(code string, v any) {
			if portal.Fields[strconv.Itoa(spD4)][code] != nil && jsString(first(it[code])) != jsString(v) {
				fields[code] = v
			}
		}
		// An emptied value empties the field too; a text there that is no number ("сайн") is kept until one is typed.
		if in.Attendance != nil {
			put(f.attendance, strconv.FormatFloat(*in.Attendance, 'f', -1, 64)+"%")
		} else if percentOf(it[f.attendance]) != nil {
			put(f.attendance, "")
		}
		put(f.grade, in.Grade)
		if in.Passed != nil {
			put(f.passed, passOption(portal, f.passed, *in.Passed))
		} else {
			put(f.passed, "")
		}
	}
	if in.Passed != nil && n < len(d4TermStages) && str(it["stageId"]) == d4TermStages[n-1] {
		fields["stageId"] = d4TermStages[n]
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into app.korea_terms (item_id, term, attendance, passed, grade, note, updated_by)
			values ($1, $2, $3, $4, $5, $6, nullif($7, '')::uuid)
			on conflict (item_id, term) do update set passed = excluded.passed, grade = excluded.grade, note = excluded.note,
				contacted_at = case when korea_terms.attendance is not distinct from excluded.attendance then korea_terms.contacted_at end,
				contacted_by = case when korea_terms.attendance is not distinct from excluded.attendance then korea_terms.contacted_by end,
				attendance = excluded.attendance, updated_by = excluded.updated_by, updated_at = now()`,
			id, n, in.Attendance, in.Passed, in.Grade, in.Note, actualFrom(ctx).AccountID)
		if err != nil {
			return err
		}
		if in.Attendance != nil {
			changes = append(changes, Change{Code: "TERM", Label: label + "ирц", After: strconv.FormatFloat(*in.Attendance, 'f', -1, 64) + "%"})
		}
		if in.Passed != nil {
			changes = append(changes, Change{Code: "TERM", Label: label + "дүн", After: map[bool]string{true: "Тэнцсэн", false: "Тэнцээгүй"}[*in.Passed]})
		}
		return m.logTx(ctx, tx, "update", spD4, id, LogData{Title: str(it["title"]), Via: "person", Changes: changes})
	})
	if err != nil {
		return err
	}
	saved := true
	if len(fields) > 0 && m.d.Bitrix.WriteEnabled() {
		saved = m.systemUpdate(ctx, portal, spD4, it, fields, label+"ирц, дүн")
	}
	m.Bump(spD4)
	return httpx.OK(w, map[string]any{"ok": true, "bitrixSaved": saved})
}

// POST /admin/v1/crm/terms/{id}/{term}/contacted  {note?}: the student and the family were told; the warning goes.
func (m *Module) termContacted(w http.ResponseWriter, r *http.Request) error {
	it, n, err := m.koreaItem(r)
	if err != nil {
		return err
	}
	var in struct {
		Note string `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx, id := r.Context(), num(it["id"])
	// The attendance the family was told about, when only Bitrix24 has it: another one later asks again.
	ours, err := m.ourTerms(ctx, []int64{id})
	if err != nil {
		return err
	}
	var now *float64
	for _, t := range termsOf(m.portalNow(ctx, false).Portal, it, ours[id], attendanceLimits{}) {
		if t.Term == n {
			now = t.Attendance
		}
	}
	note := textIn(in.Note, 1000)
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.korea_terms (item_id, term, attendance, note, contacted_at, contacted_by, updated_by)
			values ($1, $2, $3, $4, now(), nullif($5, '')::uuid, nullif($5, '')::uuid)
			on conflict (item_id, term) do update set contacted_at = now(), contacted_by = excluded.contacted_by, attendance = excluded.attendance,
				note = case when excluded.note = '' then korea_terms.note else excluded.note end, updated_at = now()`,
			id, n, now, note, actualFrom(ctx).AccountID); err != nil {
			return err
		}
		return m.logTx(ctx, tx, "update", spD4, id, LogData{Title: str(it["title"]), Via: "person",
			Changes: []Change{{Code: "TERM", Label: strconv.Itoa(n) + "-р улирлын ирц", After: "Сурагч, гэр бүлтэй нь холбогдсон"}}})
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}
