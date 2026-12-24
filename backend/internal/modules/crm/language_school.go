package crm

// The Korean language centres the student app lists (app.schools, kind language_school) and the one a D4 student
// picked (app.student_language_schools), MU-4. The choice lives only in our database: the consultant sees it on the
// student's card and sets the deal's D4 Сонгосон сургууль (UF_CRM_1787655271, list 55) in Bitrix24 themselves,
// because robot 265 makes the school item from that field when the deal is won (docs/bitrix-architecture).

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The deal's D4 Сонгосон сургууль and its list (fields.csv).
const (
	d4SchoolField = "UF_CRM_1787655271"
	d4SchoolList  = 55
)

type languageTerm struct {
	Term  string `json:"term"`  // Хавар, Зун, Намар, Өвөл
	Month string `json:"month"` // "3 сар"
}

type languageFees struct {
	Registration string `json:"registration,omitempty"`
	Tuition      string `json:"tuition,omitempty"`
	Dorm         string `json:"dorm,omitempty"`
}

// languageSchool: one language centre as the app shows it. Empty strings and nulls are not known yet: the app says
// to ask the consultant.
type languageSchool struct {
	ID           string         `json:"id"` // the school's slug
	Name         string         `json:"name"`
	ShortName    string         `json:"shortName"`
	FullName     string         `json:"fullName"`
	NameKo       *string        `json:"nameKo"`
	City         string         `json:"city"`
	District     string         `json:"district"`
	HasDorm      *bool          `json:"hasDorm"` // null: not known yet
	DormNote     string         `json:"dormNote"`
	Installments bool           `json:"installments"`
	Terms        []languageTerm `json:"terms"`
	OpenTerm     *string        `json:"openTerm"`
	Fees         languageFees   `json:"fees"`
	PaymentNote  string         `json:"paymentNote"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

// Korean language centres start four times a year; a row without its own terms has these.
var defaultTerms = []languageTerm{{"Хавар", "3 сар"}, {"Зун", "6 сар"}, {"Намар", "9 сар"}, {"Өвөл", "12 сар"}}

const languageSchoolCols = `s.id::text, s.slug, s.name, s.name_ko, s.city, s.has_dorm, s.details, s.updated_at`

// scanLanguageSchool reads languageSchoolCols, then any extra columns into extra.
func scanLanguageSchool(row interface{ Scan(...any) error }, extra ...any) (schoolID string, out languageSchool, err error) {
	var details []byte
	var hasDorm bool
	dest := append([]any{&schoolID, &out.ID, &out.Name, &out.NameKo, &out.City, &hasDorm, &details, &out.UpdatedAt}, extra...)
	if err = row.Scan(dest...); err != nil {
		return "", out, err
	}
	var d struct {
		ShortName    string         `json:"shortName"`
		FullName     string         `json:"fullName"`
		District     string         `json:"district"`
		DormNote     string         `json:"dormNote"`
		Installments bool           `json:"installments"`
		Terms        []languageTerm `json:"terms"`
		OpenTerm     string         `json:"openTerm"`
		Fees         languageFees   `json:"fees"`
		PaymentNote  string         `json:"paymentNote"`
		NoDorm       bool           `json:"noDorm"` // staff checked: no dorm (has_dorm false alone means not known)
	}
	if len(details) > 0 {
		if err := json.Unmarshal(details, &d); err != nil {
			return "", out, err
		}
	}
	if hasDorm || d.NoDorm {
		out.HasDorm = &hasDorm
	}
	out.ShortName, out.FullName, out.District = d.ShortName, d.FullName, d.District
	out.DormNote, out.Installments, out.Fees, out.PaymentNote = d.DormNote, d.Installments, d.Fees, d.PaymentNote
	if out.ShortName == "" {
		out.ShortName = out.Name
	}
	if out.FullName == "" {
		out.FullName = out.Name
	}
	out.Terms = d.Terms
	if len(out.Terms) == 0 {
		out.Terms = defaultTerms
	}
	if d.OpenTerm != "" {
		out.OpenTerm = &d.OpenTerm
	}
	return schoolID, out, nil
}

// GET /v1/language-schools → {items}: the published language centres, in the staff's order.
func (m *Module) languageSchools(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `select `+languageSchoolCols+` from app.schools s
		where s.kind = 'language_school' and s.published order by s.sort, s.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []languageSchool{}
	for rows.Next() {
		_, s, err := scanLanguageSchool(rows)
		if err != nil {
			return err
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

type languageChoice struct {
	School   languageSchool `json:"school"`
	Intake   string         `json:"intake"`
	ChosenAt time.Time      `json:"chosenAt"`
}

// The student's choice, or nil. A school staff have since hidden still shows: the student did pick it.
func languageChoiceOf(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, studentID string) (*languageChoice, error) {
	var c languageChoice
	var err error
	_, c.School, err = scanLanguageSchool(q.QueryRow(ctx, `select `+languageSchoolCols+`, c.intake, c.chosen_at
		from app.student_language_schools c join app.schools s on s.id = c.school_id where c.student_id = $1`, studentID),
		&c.Intake, &c.ChosenAt)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// GET /v1/language-school-choice → {choice}: the signed-in student's language centre, null before they pick one.
func (m *Module) studentLanguageChoice(w http.ResponseWriter, r *http.Request) error {
	c, err := languageChoiceOf(r.Context(), m.d.DB, auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"choice": c})
}

var errNoLanguageSchool = httpx.NewError(http.StatusBadRequest, "unknown_school", "Энэ хэлний төв олдсонгүй.")

// PUT /v1/language-school-choice {schoolId, intake} → {choice}: the student picks a language centre (one; a new pick
// replaces the old). schoolId is the id from /v1/language-schools; intake is one of its terms, or empty.
func (m *Module) putStudentLanguageChoice(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		SchoolID string `json:"schoolId"`
		Intake   string `json:"intake"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	studentID := auth.MustFrom(ctx).AccountID
	var isStudent bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.students where account_id = $1)`, studentID).Scan(&isStudent); err != nil {
		return err
	}
	if !isStudent {
		return httpx.ErrNotFound
	}
	schoolID, school, err := scanLanguageSchool(m.d.DB.QueryRow(ctx, `select `+languageSchoolCols+` from app.schools s
		where s.slug = $1 and s.kind = 'language_school' and s.published`, strings.TrimSpace(in.SchoolID)))
	if db.IsNoRows(err) {
		return errNoLanguageSchool
	}
	if err != nil {
		return err
	}
	intake := ""
	for _, t := range school.Terms {
		if t.Term == strings.TrimSpace(in.Intake) {
			intake = t.Term
		}
	}
	if _, err := m.d.DB.Exec(ctx, `
		insert into app.student_language_schools (student_id, school_id, intake) values ($1, $2, $3)
		on conflict (student_id) do update set school_id = excluded.school_id, intake = excluded.intake, chosen_at = now()`,
		studentID, schoolID, intake); err != nil {
		return err
	}
	c, err := languageChoiceOf(ctx, m.d.DB, studentID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"choice": c})
}

// GET /admin/v1/crm/record/{et}/{id}/language-school → {inApp, choice, deal}: the language centre the record's
// student picked in the app, and, for a D4 deal (C5), the school set on it in Bitrix24 (deal.school, ” when empty).
// deal is null when the record has no D4 deal.
func (m *Module) recordLanguageChoice(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	info, err := m.recordStudentRef(ctx, et, id)
	if err != nil {
		return err
	}
	student, err := m.studentByContact(ctx, info.contactID)
	if err != nil {
		return err
	}
	out := map[string]any{"inApp": student != nil, "choice": nil, "deal": nil}
	if student != nil {
		if out["choice"], err = languageChoiceOf(ctx, m.d.DB, student.ID); err != nil {
			return err
		}
	}
	if info.dealID != 0 {
		if deal, ref, err := m.pageItem(ctx, 2, info.dealID); err == nil && ref.CategoryID == bitrix.PipelineLanguage {
			out["deal"] = map[string]any{"id": info.dealID, "school": m.listName(ctx, d4SchoolList, deal[d4SchoolField])}
		}
	}
	return httpx.OK(w, out)
}

// listName: a list (iblock) field's value as its element's name; the id itself when the list can't be read.
func (m *Module) listName(ctx context.Context, list int, v any) string {
	id := str(v)
	if id == "" || id == "0" {
		return ""
	}
	opts, err := m.listOptions(ctx, list)
	if err != nil {
		logWarn(ctx, "crm: list "+strconv.Itoa(list), err)
		return id
	}
	for _, o := range opts {
		if o.ID == id {
			return o.Value
		}
	}
	return id
}
