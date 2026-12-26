package crm

// Writing the University lists (unilists.go): the blanks of a row, the students who aren't in Bitrix24, rows pasted
// from the spreadsheet, and the list prepared for a university. Everything stays in our database; the exam number of a
// Seoul application goes to its admissions details, where the student's card shows it.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func (m *Module) uniListRoutes(r chi.Router, write func(http.Handler) http.Handler) {
	r.Get("/uni-lists", httpx.H(m.uniLists))
	r.Get("/uni-lists/missing", httpx.H(m.uniListsMissing))
	r.With(write).Post("/uni-lists/sheet", httpx.H(m.uniPrepare))
	r.With(write).Post("/uni-lists/import", httpx.H(m.uniImport))
	r.With(write).Patch("/uni-lists/rows/{key}", httpx.H(m.uniPatchRow))
	r.With(write).Post("/uni-lists/students", httpx.H(m.uniAddStudent))
	r.With(write).Get("/uni-lists/students/{id}", httpx.H(m.uniStudent))
	r.With(write).Patch("/uni-lists/students/{id}", httpx.H(m.uniPatchStudent))
	r.With(write).Delete("/uni-lists/students/{id}", httpx.H(m.uniDeleteStudent))
	r.With(write).Post("/uni-lists/students/{id}/applications", httpx.H(m.uniAddApplication))
	r.With(write).Delete("/uni-lists/applications/{id}", httpx.H(m.uniDeleteApplication))
}

func uniTarget(student int64) string { return "uni:student:" + strconv.FormatInt(student, 10) }

func adUniPassport(student int64) []byte {
	return fmt.Appendf(nil, "uni_students/%d/passport", student)
}

/* ───────────── reading our own students ───────────── */

func (m *Module) uniOwnRows(ctx context.Context) ([]uniRow, error) {
	rows, err := m.d.DB.Query(ctx, `select a.id, a.school, a.intake, s.id, s.name, s.name_ko, s.gender, coalesce(to_char(s.birth_date, 'YYYY-MM-DD'), ''),
		s.nationality, s.passport_sealed is not null, coalesce(s.assigned_to::text, ''), f.bitrix_user_id,
		coalesce(nullif(f.display_name, ''), split_part(c.email, '@', 1), s.consultant_name)
		from app.uni_applications a join app.uni_students s on s.id = a.student_id
		left join app.accounts c on c.id = s.assigned_to left join app.staff_members f on f.account_id = s.assigned_to
		where a.deleted_at is null and s.deleted_at is null order by a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uniRow
	for rows.Next() {
		r := uniRow{Values: map[string]string{}}
		var app int64
		var ko, account string
		var bitrixUser *int64
		if err := rows.Scan(&app, &r.School, &r.Intake, &r.StudentID, &r.Name, &ko, &r.Gender, &r.BirthDate, &r.Nationality, &r.HasPassport,
			&account, &bitrixUser, &r.Consultant.Name); err != nil {
			return nil, err
		}
		r.Key, r.person = fmt.Sprintf("own-%d", app), fmt.Sprintf("s%d", r.StudentID)
		switch {
		case bitrixUser != nil: // the same person as on Bitrix24 students
			r.Consultant.ID = fmt.Sprintf("b:%d", *bitrixUser)
		case account != "":
			r.Consultant.ID = "a:" + account
		}
		if ko != "" {
			r.Values["nameKo"] = ko
			r.Locked = append(r.Locked, "nameKo") // changed on the student, not on one application
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (m *Module) uniOwnPassports(ctx context.Context) (map[int64]string, error) {
	out := map[int64]string{}
	box, err := m.secretsBox()
	if box == nil || err != nil {
		return out, err
	}
	rows, err := m.d.DB.Query(ctx, `select id, passport_sealed from app.uni_students where passport_sealed is not null and deleted_at is null`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var sealed []byte
		if err := rows.Scan(&id, &sealed); err != nil {
			return nil, err
		}
		if plain, err := box.Open(sealed, adUniPassport(id)); err == nil {
			out[id] = string(plain)
		}
	}
	return out, rows.Err()
}

// uniStaff: who an own student can be given to: the D2 teams.
func (m *Module) uniStaff(ctx context.Context) ([]uniStaff, error) {
	rows, err := m.d.DB.Query(ctx, `select a.id::text, coalesce(nullif(s.display_name, ''), split_part(a.email, '@', 1), '')
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and s.teams && '{d2mn,d2kr}'::text[] order by 2`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (uniStaff, error) {
		var s uniStaff
		return s, row.Scan(&s.ID, &s.Name)
	})
}

/* ───────────── what people type ───────────── */

var (
	uniNations = map[string]string{"몽골": "MN", "mongolia": "MN", "монгол": "MN", "mongolian": "MN", "베트남": "VN", "하남": "VN", "vietnam": "VN", "вьетнам": "VN", "vietnamese": "VN",
		"미얀마": "MM", "myanmar": "MM", "мьянмар": "MM", "우즈베키스탄": "UZ", "uzbekistan": "UZ", "중국": "CN", "china": "CN", "카자흐스탄": "KZ", "네팔": "NP", "인도네시아": "ID", "필리핀": "PH", "캄보디아": "KH"}
	// The words of the spreadsheet, without spaces, in small letters.
	uniWords = map[string]map[string]string{
		"degree":  {"학부": "bachelor", "학사": "bachelor", "대학원": "master", "석사": "master", "박사": "doctor", "전문대": "college", "전문학사": "college", "어학원": "language", "어학당": "language"},
		"entry":   {"신입학": "new", "신입생": "new", "신입": "new", "편입학": "transfer", "편입": "transfer", "편입(3학년)": "transfer"},
		"result":  {"합격": "accepted", "최종합격": "accepted", "불합격": "rejected"},
		"enrol":   {"입학": "yes", "최종입학": "yes", "입학포기": "no", "포기": "no"},
		"visa":    {"허가": "approved", "불허": "refused", "비자변경중": "pending", "심사중": "pending"},
		"ownTest": {"합격": "passed", "불합격": "failed"},
		"final":   {"최종입학": "yes", "입학": "yes", "입학포기": "no", "포기": "no", "자퇴": "left", "자퇴신청함": "left"},
	}
	uniDateRe   = regexp.MustCompile(`^(\d{4})[-./년 ]{1,2}(\d{1,2})[-./월 ]{1,2}(\d{1,2})\D*$`)
	uniDate8Re  = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
	uniIntakeRe = regexp.MustCompile(`^\d{4}-(spring|fall)$`)
	uniRoundRe  = regexp.MustCompile(`^([1-5])(차|$|-)`)
)

func uniWord(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }

func uniNation(s string) string {
	s = strings.TrimSpace(s)
	if c := uniNations[strings.ToLower(s)]; c != "" {
		return c
	}
	if len(s) == 2 {
		return strings.ToUpper(s)
	}
	return cut(s, 40)
}

// uniDate reads 2004-01-31, 2004.1.31, 20040131 and the like; false when it isn't a day.
func uniDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	p := uniDateRe.FindStringSubmatch(s)
	if p == nil {
		p = uniDate8Re.FindStringSubmatch(s)
	}
	if p == nil {
		return "", false
	}
	mo, _ := strconv.Atoi(p[2])
	d, _ := strconv.Atoi(p[3])
	day := fmt.Sprintf("%s-%02d-%02d", p[1], mo, d)
	t, err := time.Parse("2006-01-02", day)
	return day, err == nil && t.Year() >= 1940 && t.Before(time.Now())
}

// uniClean is a value as it is kept ("" empties the cell); false when it isn't one of the column's choices.
func uniClean(field, v string) (string, bool) {
	options, known := uniFields[field]
	if !known {
		return "", false
	}
	v = textIn(v, 300)
	if v == "" || options == nil || slices.Contains(options, v) {
		return v, true
	}
	w := uniWord(v)
	if x := uniWords[field][w]; x != "" {
		return x, true
	}
	if field == "round" {
		if p := uniRoundRe.FindStringSubmatch(w); p != nil {
			return p[1], true
		}
	}
	return "", false
}

func uniBad(what string) error {
	return httpx.NewError(http.StatusBadRequest, "bad_value", what)
}

// uniPlace checks an intake and a university.
func uniPlace(school, intake string) (string, string, error) {
	school = shortSchool(textIn(school, 120))
	if _, ok := uniStart(intake); !ok || !uniIntakeRe.MatchString(intake) {
		return "", "", uniBad("Choose an intake.")
	}
	if school == "" {
		return "", "", uniBad("Choose a university.")
	}
	return school, intake, nil
}

/* ───────────── one row ───────────── */

// setUniAnswer keeps one answer; over marks a manager's correction, which goes before what the student's card says.
func setUniAnswer(ctx context.Context, tx pgx.Tx, subject, field, value, by string, over bool) error {
	if value == "" {
		_, err := tx.Exec(ctx, `delete from app.uni_answers where subject = $1 and field = $2`, subject, field)
		return err
	}
	_, err := tx.Exec(ctx, `insert into app.uni_answers (subject, field, value, updated_by, over) values ($1, $2, $3, $4::uuid, $5)
		on conflict (subject, field) do update set value = excluded.value, updated_by = excluded.updated_by, over = excluded.over, updated_at = now()`, subject, field, value, by, over)
	return err
}

func (m *Module) uniRowOf(ctx context.Context, key string) (uniRow, error) {
	rows, _, err := m.uniRows(ctx)
	if err != nil {
		return uniRow{}, err
	}
	i := slices.IndexFunc(rows, func(r uniRow) bool { return r.Key == key })
	if i < 0 {
		return uniRow{}, httpx.ErrNotFound
	}
	return rows[i], nil
}

// PATCH /admin/v1/crm/uni-lists/rows/{key}  {fields: {result: "accepted", …}}
func (m *Module) uniPatchRow(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Fields map[string]string `json:"fields"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	row, err := m.uniRowOf(ctx, chi.URLParam(r, "key"))
	if err != nil {
		return err
	}
	if !row.CanEdit {
		return errCantEdit
	}
	next := map[string]string{}
	for f, v := range in.Fields {
		c, ok := uniClean(f, v)
		if !ok {
			return uniBad("This can’t be saved here.")
		}
		// The auto-filled reason sent back, or a value Bitrix24 answers: nothing to save.
		if c == row.Values[f] {
			continue
		}
		// A manager may correct what the card says; clearing the correction brings the card's answer back.
		if slices.Contains(row.Locked, f) && !EditsAll(personaFrom(ctx)) {
			return httpx.NewError(http.StatusConflict, "from_card", "This comes from the student’s card. Change it there.")
		}
		next[f] = c
	}
	if len(next) > 0 {
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error { return m.uniSaveRow(ctx, tx, row, next, "") }); err != nil {
			return err
		}
		m.Bump(spD2KR) // the exam number is part of the item's cached row
	}
	if row, err = m.uniRowOf(ctx, row.Key); err != nil {
		return err
	}
	return httpx.OK(w, row)
}

// uniSaveRow writes a row's answers with their log line.
func (m *Module) uniSaveRow(ctx context.Context, tx pgx.Tx, row uniRow, next map[string]string, via string) error {
	by := actualFrom(ctx).AccountID
	var changes []Change
	for _, f := range sortedKeys(next) {
		changes = append(changes, Change{Code: "uni." + f, Label: f, Before: nilIfBlank(row.Values[f]), After: nilIfBlank(next[f])})
		if row.StudentID != 0 {
			if err := setUniAnswer(ctx, tx, strings.Replace(row.Key, "-", ":", 1), f, next[f], by, slices.Contains(row.Locked, f)); err != nil {
				return err
			}
			continue
		}
		if f == "examNo" && row.examItem != 0 {
			if err := m.uniExamNo(ctx, tx, row, next[f]); err != nil {
				return err
			}
			continue
		}
		// Whichever of the application's items an earlier answer was given on, one answer stays.
		for _, id := range row.items {
			if err := setUniAnswer(ctx, tx, fmt.Sprintf("crm:%d:%d", row.EntityTypeID, id), f, "", by, false); err != nil {
				return err
			}
		}
		if err := setUniAnswer(ctx, tx, fmt.Sprintf("crm:%d:%d", row.EntityTypeID, row.items[0]), f, next[f], by, slices.Contains(row.Locked, f)); err != nil {
			return err
		}
	}
	d := LogData{Title: row.Name + " · " + row.School, Via: "person", Changes: changes, Reason: via}
	if row.StudentID == 0 {
		return m.logTx(ctx, tx, "update", row.EntityTypeID, row.ItemID, d)
	}
	return audit.Log(ctx, tx, by, "uni.update", uniTarget(row.StudentID), d)
}

// uniExamNo saves the exam number in the Seoul item's admissions details (applicationNo), the rest of them untouched.
func (m *Module) uniExamNo(ctx context.Context, tx pgx.Tx, row uniRow, no string) error {
	item := row.examItem
	by := actualFrom(ctx).Name
	if by == "" {
		by = actualFrom(ctx).Email
	}
	_, err := tx.Exec(ctx, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values ($1, $2, 'admissions', jsonb_build_object('applicationNo', $3::text), $4)
		on conflict (entity_type_id, item_id, key) do update set value = (app.crm_extras.value::jsonb || excluded.value::jsonb), updated_by = excluded.updated_by, updated_at = now()`,
		row.EntityTypeID, item, no, by)
	return err
}

/* ───────────── students who aren't in Bitrix24 ───────────── */

type uniStudentIn struct {
	Name        *string `json:"name"`
	NameKo      *string `json:"nameKo"`
	Gender      *string `json:"gender"`
	BirthDate   *string `json:"birthDate"`
	Nationality *string `json:"nationality"`
	Passport    *string `json:"passport"`
	Phone       *string `json:"phone"`
	AssignedTo  *string `json:"assignedTo"`
}

type uniStudentRec struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	NameKo      string `json:"nameKo"`
	Gender      string `json:"gender"`
	BirthDate   string `json:"birthDate"`
	Nationality string `json:"nationality"`
	Passport    string `json:"passport"`
	Phone       string `json:"phone"`
	AssignedTo  string `json:"assignedTo"`
	sealed      []byte
}

func loadUniStudent(ctx context.Context, q oneRow, id int64) (uniStudentRec, error) {
	var s uniStudentRec
	err := q.QueryRow(ctx, `select id, name, name_ko, gender, coalesce(to_char(birth_date, 'YYYY-MM-DD'), ''), nationality, phone, coalesce(assigned_to::text, ''), passport_sealed
		from app.uni_students where id = $1 and deleted_at is null for update`, id).
		Scan(&s.ID, &s.Name, &s.NameKo, &s.Gender, &s.BirthDate, &s.Nationality, &s.Phone, &s.AssignedTo, &s.sealed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s, httpx.ErrNotFound
		}
		return s, err
	}
	return s, nil
}

// uniOwn: the student, if this person may change them.
func (m *Module) uniOwn(ctx context.Context, q oneRow, id int64) (uniStudentRec, error) {
	acc := uniAccessOf(personaFrom(ctx))
	if !acc.Add {
		return uniStudentRec{}, httpx.ErrForbidden
	}
	s, err := loadUniStudent(ctx, q, id)
	if err != nil || acc.All {
		return s, err
	}
	p := personaFrom(ctx)
	if p.ViewAs == nil && s.AssignedTo == actualFrom(ctx).AccountID {
		return s, nil
	}
	var same bool
	if s.AssignedTo != "" && p.BitrixUserID != nil {
		if err := q.QueryRow(ctx, `select exists (select 1 from app.staff_members where account_id = $1::uuid and bitrix_user_id = $2)`, s.AssignedTo, *p.BitrixUserID).Scan(&same); err != nil {
			return s, err
		}
	}
	if !same {
		return s, httpx.ErrNotFound // someone else's student: as if there were none
	}
	return s, nil
}

// apply puts what was typed onto the student and lists what changed (a passport number only as "changed").
func (in uniStudentIn) apply(ctx context.Context, m *Module, tx pgx.Tx, s *uniStudentRec) ([]Change, error) {
	var changes []Change
	set := func(code string, to *string, v string) {
		if *to != v {
			changes = append(changes, Change{Code: "uni." + code, Label: code, Before: nilIfBlank(*to), After: nilIfBlank(v)})
			*to = v
		}
	}
	if in.Name != nil {
		n := textIn(*in.Name, 120)
		if n == "" {
			return nil, uniBad("The student needs a name.")
		}
		set("name", &s.Name, n)
	}
	if in.NameKo != nil {
		set("nameKo", &s.NameKo, textIn(*in.NameKo, 60))
	}
	if in.Gender != nil {
		g := strings.ToLower(strings.TrimSpace(*in.Gender))
		if g != "" && g != "m" && g != "f" {
			return nil, uniBad("Choose the gender.")
		}
		set("gender", &s.Gender, g)
	}
	if in.BirthDate != nil {
		d := ""
		if strings.TrimSpace(*in.BirthDate) != "" {
			var ok bool
			if d, ok = uniDate(*in.BirthDate); !ok {
				return nil, uniBad("Check the date of birth.")
			}
		}
		set("birthDate", &s.BirthDate, d)
	}
	if in.Nationality != nil {
		set("nationality", &s.Nationality, uniNation(*in.Nationality))
	}
	if in.Phone != nil {
		set("phone", &s.Phone, textIn(*in.Phone, 40))
	}
	if in.AssignedTo != nil && *in.AssignedTo != s.AssignedTo {
		if !uniAccessOf(personaFrom(ctx)).All && s.AssignedTo != "" {
			return nil, httpx.NewError(http.StatusForbidden, "forbidden", "Only a manager can give a student to someone else.")
		}
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.staff_members where account_id::text = $1 and active)`, *in.AssignedTo).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok && *in.AssignedTo != "" {
			return nil, uniBad("Choose the consultant.")
		}
		set("assignedTo", &s.AssignedTo, *in.AssignedTo)
	}
	return changes, nil
}

// uniSavePassport seals the number; without CRM_TOKEN_KEY it can't be kept.
func (m *Module) uniSavePassport(ctx context.Context, q execer, id int64, no string) error {
	no = uniPassportNo(no)
	if no == "" {
		_, err := q.Exec(ctx, `update app.uni_students set passport_sealed = null where id = $1`, id)
		return err
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	if box == nil {
		return httpx.NewError(http.StatusServiceUnavailable, "no_key", "Passport numbers can’t be saved on this server yet (CRM_TOKEN_KEY is not set). Leave it empty for now.")
	}
	_, err = q.Exec(ctx, `update app.uni_students set passport_sealed = $2 where id = $1`, id, box.Seal([]byte(no), adUniPassport(id)))
	return err
}

func storeUniStudent(ctx context.Context, q execer, s uniStudentRec) error {
	_, err := q.Exec(ctx, `update app.uni_students set name = $2, name_ko = $3, gender = $4, birth_date = nullif($5, '')::date, nationality = $6, phone = $7,
		assigned_to = nullif($8, '')::uuid, consultant_name = case when $8 = '' then consultant_name else '' end where id = $1`,
		s.ID, s.Name, s.NameKo, s.Gender, s.BirthDate, s.Nationality, s.Phone, s.AssignedTo)
	return err
}

// addUniApplication puts a student on a university's list. A second application to the same one needs a round or a
// major that tells it from the first (fields).
func addUniApplication(ctx context.Context, tx pgx.Tx, student int64, school, intake string, fields map[string]string) (int64, error) {
	if _, err := tx.Exec(ctx, `select 1 from app.uni_students where id = $1 for update`, student); err != nil { // one at a time
		return 0, err
	}
	rows, err := tx.Query(ctx, `select coalesce(r.value, ''), coalesce(m.value, '') from app.uni_applications a
		left join app.uni_answers r on r.subject = 'own:' || a.id and r.field = 'round'
		left join app.uni_answers m on m.subject = 'own:' || a.id and m.field = 'major'
		where a.student_id = $1 and lower(a.school) = lower($2) and a.intake = $3 and a.deleted_at is null`, student, school, intake)
	if err != nil {
		return 0, err
	}
	there, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (map[string]string, error) {
		var round, major string
		err := row.Scan(&round, &major)
		return map[string]string{"round": round, "major": major}, err
	})
	if err != nil {
		return 0, err
	}
	if slices.ContainsFunc(there, func(v map[string]string) bool { return uniNoOther(fields, v) }) {
		return 0, httpx.NewError(http.StatusConflict, "already_there", "This student is already on that university’s list. For a second application, give its round or its major.")
	}
	var id int64
	return id, tx.QueryRow(ctx, `insert into app.uni_applications (student_id, school, intake) values ($1, $2, $3) returning id`, student, school, intake).Scan(&id)
}

// uniNoOther: nothing in next says it is another application than the one with these values.
func uniNoOther(next, there map[string]string) bool {
	return !slices.ContainsFunc([]string{"round", "major"}, func(f string) bool { return next[f] != "" && uniWord(next[f]) != uniWord(there[f]) })
}

// POST /admin/v1/crm/uni-lists/students  {student, school, intake, fields}
func (m *Module) uniAddStudent(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Student uniStudentIn      `json:"student"`
		School  string            `json:"school"`
		Intake  string            `json:"intake"`
		Fields  map[string]string `json:"fields"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	acc := uniAccessOf(personaFrom(ctx))
	if !acc.Add {
		return httpx.ErrForbidden
	}
	school, intake, err := uniPlace(in.School, in.Intake)
	if err != nil {
		return err
	}
	if in.Student.Name == nil {
		return uniBad("The student needs a name.")
	}
	if !acc.All || in.Student.AssignedTo == nil { // a consultant adds their own students
		me := actualFrom(ctx).AccountID
		in.Student.AssignedTo = &me
	}
	fields, err := uniFilled(in.Fields)
	if err != nil {
		return err
	}
	var app int64
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		_, app, err = m.uniCreate(ctx, tx, in.Student, "", school, intake, fields)
		return err
	})
	if err != nil {
		return err
	}
	row, err := m.uniRowOf(ctx, fmt.Sprintf("own-%d", app))
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, row)
}

// uniFilled checks the columns typed with a new application.
func uniFilled(in map[string]string) (map[string]string, error) {
	fields := map[string]string{}
	for f, v := range in {
		c, ok := uniClean(f, v)
		if !ok {
			return nil, uniBad("This can’t be saved here.")
		}
		if c != "" {
			fields[f] = c
		}
	}
	return fields, nil
}

func (m *Module) uniCreate(ctx context.Context, tx pgx.Tx, in uniStudentIn, consultant, school, intake string, fields map[string]string) (student, app int64, err error) {
	by := actualFrom(ctx).AccountID
	var s uniStudentRec
	changes, err := in.apply(ctx, m, tx, &s)
	if err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(ctx, `insert into app.uni_students (name, consultant_name, created_by) values ($1, $2, $3::uuid) returning id`, s.Name, consultant, by).Scan(&s.ID); err != nil {
		return 0, 0, err
	}
	if err := storeUniStudent(ctx, tx, s); err != nil {
		return 0, 0, err
	}
	if in.Passport != nil && uniPassportNo(*in.Passport) != "" {
		if err := m.uniSavePassport(ctx, tx, s.ID, *in.Passport); err != nil {
			return 0, 0, err
		}
	}
	if app, err = addUniApplication(ctx, tx, s.ID, school, intake, fields); err != nil {
		return 0, 0, err
	}
	for _, f := range sortedKeys(fields) {
		if err := setUniAnswer(ctx, tx, fmt.Sprintf("own:%d", app), f, fields[f], by, false); err != nil {
			return 0, 0, err
		}
	}
	return s.ID, app, audit.Log(ctx, tx, by, "uni.add", uniTarget(s.ID), map[string]any{"title": s.Name + " · " + school, "intake": intake, "changes": changes, "fields": fields})
}

// GET /admin/v1/crm/uni-lists/students/{id}: one of our own students, for the edit form.
func (m *Module) uniStudent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	s, err := m.uniOwn(ctx, m.d.DB, id)
	if err != nil {
		return err
	}
	if box, err := m.secretsBox(); err == nil && box != nil && s.sealed != nil && slices.Contains(SensitiveGroupsFor(personaFrom(ctx)), "identity") {
		if plain, err := box.Open(s.sealed, adUniPassport(id)); err == nil {
			s.Passport = string(plain)
		}
	}
	return httpx.OK(w, s)
}

// PATCH /admin/v1/crm/uni-lists/students/{id}
func (m *Module) uniPatchStudent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in uniStudentIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		s, err := m.uniOwn(ctx, tx, id)
		if err != nil {
			return err
		}
		changes, err := in.apply(ctx, m, tx, &s)
		if err != nil {
			return err
		}
		if in.Passport != nil {
			if !slices.Contains(SensitiveGroupsFor(personaFrom(ctx)), "identity") {
				return httpx.ErrForbidden
			}
			if err := m.uniSavePassport(ctx, tx, id, *in.Passport); err != nil {
				return err
			}
			changes = append(changes, Change{Code: "uni.passport", Label: "passport", After: "•••"})
		}
		if len(changes) == 0 {
			return nil
		}
		if err := storeUniStudent(ctx, tx, s); err != nil {
			return err
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "uni.update", uniTarget(id), LogData{Title: s.Name, Via: "person", Changes: changes})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// DELETE /admin/v1/crm/uni-lists/students/{id}: off every list. The record stays, marked deleted.
func (m *Module) uniDeleteStudent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		s, err := m.uniOwn(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.uni_students set deleted_at = now() where id = $1`, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "uni.delete", uniTarget(id), LogData{Title: s.Name, Via: "person"})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// POST /admin/v1/crm/uni-lists/students/{id}/applications  {school, intake, fields}: another university for one of our
// own students, or the same one again with another round or major in fields.
func (m *Module) uniAddApplication(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		School string            `json:"school"`
		Intake string            `json:"intake"`
		Fields map[string]string `json:"fields"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	school, intake, err := uniPlace(in.School, in.Intake)
	if err != nil {
		return err
	}
	fields, err := uniFilled(in.Fields)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var app int64
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		s, err := m.uniOwn(ctx, tx, id)
		if err != nil {
			return err
		}
		if app, err = addUniApplication(ctx, tx, id, school, intake, fields); err != nil {
			return err
		}
		by := actualFrom(ctx).AccountID
		var changes []Change
		for _, f := range sortedKeys(fields) {
			if err := setUniAnswer(ctx, tx, fmt.Sprintf("own:%d", app), f, fields[f], by, false); err != nil {
				return err
			}
			changes = append(changes, Change{Code: "uni." + f, Label: f, After: fields[f]})
		}
		return audit.Log(ctx, tx, by, "uni.apply", uniTarget(id), LogData{Title: s.Name + " · " + school, Via: "person", Changes: changes})
	})
	if err != nil {
		return err
	}
	row, err := m.uniRowOf(ctx, fmt.Sprintf("own-%d", app))
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, row)
}

// DELETE /admin/v1/crm/uni-lists/applications/{id}: off this university's list; the student goes too with their last one.
func (m *Module) uniDeleteApplication(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var student int64
		var school string
		if err := tx.QueryRow(ctx, `select student_id, school from app.uni_applications where id = $1 and deleted_at is null`, id).Scan(&student, &school); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.ErrNotFound
			}
			return err
		}
		s, err := m.uniOwn(ctx, tx, student)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.uni_applications set deleted_at = now() where id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.uni_students set deleted_at = now() where id = $1
			and not exists (select 1 from app.uni_applications where student_id = $1 and deleted_at is null)`, student); err != nil {
			return err
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "uni.withdraw", uniTarget(student), LogData{Title: s.Name + " · " + school, Via: "person"})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

/* ───────────── the list for a university ───────────── */

type uniSheetRow struct {
	uniRow
	Passport string `json:"passport"`
}

// POST /admin/v1/crm/uni-lists/sheet  {intake, school, keys?}: the rows with their passport numbers, for the Excel file
// that goes to the university. Each one is logged, since it opens the numbers.
func (m *Module) uniPrepare(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Intake string   `json:"intake"`
		School string   `json:"school"`
		Keys   []string `json:"keys"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	school, intake, err := uniPlace(in.School, in.Intake)
	if err != nil {
		return err
	}
	acc := uniAccessOf(personaFrom(ctx))
	if acc.Add && !CanExport(personaFrom(ctx), false) {
		return ErrExport
	}
	if !acc.Add || !slices.Contains(SensitiveGroupsFor(personaFrom(ctx)), "identity") {
		return httpx.ErrForbidden
	}
	rows, _, err := m.uniRows(ctx)
	if err != nil {
		return err
	}
	only := map[string]bool{}
	out := []uniSheetRow{}
	for _, x := range rows {
		if x.Intake != intake || uniSchoolKey(x.School) != uniSchoolKey(school) || (in.Keys != nil && !slices.Contains(in.Keys, x.Key)) {
			continue
		}
		out = append(out, uniSheetRow{uniRow: x})
		for _, k := range uniPassportKeys(x) {
			only[k] = true
		}
	}
	if len(out) == 0 {
		return uniBad("There is nobody on this list.")
	}
	crm, err := m.uniPassports(ctx, only)
	if err != nil {
		return err
	}
	own, err := m.uniOwnPassports(ctx)
	if err != nil {
		return err
	}
	for i := range out {
		out[i].Passport = own[out[i].StudentID]
		for _, k := range uniPassportKeys(out[i].uniRow) {
			if out[i].Passport == "" {
				out[i].Passport = crm[k]
			}
		}
	}
	by := actualFrom(ctx).AccountID
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.uni_sheets (intake, school, students, created_by) values ($1, $2, $3, $4::uuid)`, intake, school, len(out), by); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, by, exportAction, "export:xlsx", map[string]any{"what": cut(school+" · "+intake, 200), "format": "xlsx", "rows": len(out)}); err != nil {
			return err
		}
		return audit.Log(ctx, tx, by, "uni.sheet", "uni:sheet:"+intake, map[string]any{"title": school, "intake": intake, "students": len(out)})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"rows": out})
}

// uniPassportKeys: where a Bitrix24 student's number may be (uniPassports' keys): the item's own details, then the contact.
func uniPassportKeys(r uniRow) []string {
	if r.StudentID != 0 {
		return nil
	}
	var out []string
	if r.EntityTypeID == spD2KR {
		for _, id := range r.items {
			out = append(out, fmt.Sprintf("%d/%d", r.EntityTypeID, id))
		}
	}
	return append(out, "3/"+strings.TrimPrefix(r.person, "c"))
}

/* ───────────── pasted from the spreadsheet ───────────── */

type uniPasted struct {
	Name        string            `json:"name"`
	NameKo      string            `json:"nameKo"`
	Gender      string            `json:"gender"`
	BirthDate   string            `json:"birthDate"`
	Nationality string            `json:"nationality"`
	Passport    string            `json:"passport"`
	Consultant  string            `json:"consultant"`
	Fields      map[string]string `json:"fields"`
}

type uniImportLine struct {
	Line    int      `json:"line"` // from 1, as pasted
	Name    string   `json:"name"`
	Action  string   `json:"action"`            // new | apply (known, another university) | fill | same | skip
	Why     string   `json:"why,omitempty"`     // skip: not_in_bitrix | no_application | no_name | twice | not_yours
	Filled  []string `json:"filled,omitempty"`  // columns this fills in
	Differs []string `json:"differs,omitempty"` // columns that already say something else; they stay
	Unread  []string `json:"unread,omitempty"`  // columns whose text wasn't understood
}

func uniName(s string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return isJSSpace(r) || r == '-' || r == '.' || r == ',' }), " "))
}

// uniSameLine: two pasted lines of a student are one application unless both say another round, or another major.
func uniSameLine(a, b map[string]string) bool {
	return !slices.ContainsFunc([]string{"round", "major"}, func(f string) bool { return a[f] != "" && b[f] != "" && uniWord(a[f]) != uniWord(b[f]) })
}

// uniMatch finds the student's row a pasted line is about: not one of another round, nor one an earlier line took; the
// one with the same major when there are several. dup: the line says nothing that isn't on a row already taken.
func uniMatch(rows []uniRow, taken map[string]bool, school, intake string, fields map[string]string) (row uniRow, dup bool) {
	best := -1
	for _, x := range rows {
		if x.Intake != intake || uniSchoolKey(x.School) != uniSchoolKey(school) {
			continue
		}
		if taken[x.Key] {
			dup = dup || uniNoOther(fields, x.Values)
			continue
		}
		score := 0
		for _, f := range []string{"round", "major"} {
			switch {
			case fields[f] == "" || x.Values[f] == "":
			case uniWord(fields[f]) == uniWord(x.Values[f]):
				score += 2
			case f == "round":
				score = -10
			}
		}
		if score > best {
			row, best = x, score
		}
	}
	return row, dup && row.Key == ""
}

func uniImportApplication(ctx context.Context, tx pgx.Tx, student int64, name, school, intake string, fields map[string]string) error {
	app, err := addUniApplication(ctx, tx, student, school, intake, fields)
	if err != nil {
		return err
	}
	by := actualFrom(ctx).AccountID
	for _, f := range sortedKeys(fields) {
		if err := setUniAnswer(ctx, tx, fmt.Sprintf("own:%d", app), f, fields[f], by, false); err != nil {
			return err
		}
	}
	return audit.Log(ctx, tx, by, "uni.apply", uniTarget(student), map[string]any{"title": name + " · " + school, "fields": fields, "via": "spreadsheet"})
}

// POST /admin/v1/crm/uni-lists/import  {intake, school, rows, consultants, apply}
// apply false only says what would happen. A pasted row is matched by passport number, then by name with date of birth;
// one with neither by its name, to a student of ours who has neither, so pasting the sheet again adds nobody twice.
// It fills blanks and never changes what is already there. Mongolian students are made in Bitrix24, never here.
func (m *Module) uniImport(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Intake      string            `json:"intake"`
		School      string            `json:"school"`
		Rows        []uniPasted       `json:"rows"`
		Consultants map[string]string `json:"consultants"` // the spreadsheet's name → account
		Apply       bool              `json:"apply"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	acc := uniAccessOf(personaFrom(ctx))
	if !acc.Add || !acc.All || !slices.Contains(SensitiveGroupsFor(personaFrom(ctx)), "identity") {
		return httpx.ErrForbidden
	}
	school, intake, err := uniPlace(in.School, in.Intake)
	if err != nil {
		return err
	}
	if len(in.Rows) == 0 || len(in.Rows) > 1000 {
		return uniBad("Paste between 1 and 1,000 rows.")
	}
	rows, _, err := m.uniRows(ctx)
	if err != nil {
		return err
	}
	crm, err := m.uniPassports(ctx, nil)
	if err != nil {
		return err
	}
	own, err := m.uniOwnPassports(ctx)
	if err != nil {
		return err
	}
	byPassport, byName := map[string]string{}, map[string]string{} // → person
	hasPassport := map[string]string{}
	apps := map[string][]uniRow{}
	for _, x := range rows {
		apps[x.person] = append(apps[x.person], x)
		no := own[x.StudentID]
		for _, k := range uniPassportKeys(x) {
			if no == "" {
				no = crm[k]
			}
		}
		if no != "" {
			byPassport[no], hasPassport[x.person] = x.person, no
		}
		if x.BirthDate != "" {
			byName[uniName(x.Name)+"|"+x.BirthDate] = x.person
		} else if no == "" && x.StudentID != 0 {
			byName[uniName(x.Name)+"|"] = x.person // added from a line that had neither
		}
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	lines := []uniImportLine{}
	noKey := false
	seen := map[string][]map[string]string{} // by student, the lines pasted for them before
	taken := map[string]bool{}               // rows a line was matched to
	made := map[string]int64{}               // students this paste adds
	run := func(tx pgx.Tx) error {
		for i, p := range in.Rows {
			l := uniImportLine{Line: i + 1, Name: textIn(p.Name, 120)}
			if err := func() error {
				if l.Name == "" {
					l.Action, l.Why = "skip", "no_name"
					return nil
				}
				st := uniStudentIn{Name: &l.Name, NameKo: &p.NameKo}
				if g := strings.ToLower(strings.TrimSpace(p.Gender)); g != "" {
					g = map[string]string{"m": "m", "f": "f", "w": "f", "남": "m", "여": "f"}[g]
					if g == "" {
						l.Unread = append(l.Unread, "gender")
					} else {
						st.Gender = &g
					}
				}
				birth := ""
				if strings.TrimSpace(p.BirthDate) != "" {
					if d, ok := uniDate(p.BirthDate); ok {
						birth = d
						st.BirthDate = &d
					} else {
						l.Unread = append(l.Unread, "birthDate")
					}
				}
				nation := uniNation(p.Nationality)
				st.Nationality = &nation
				fields := map[string]string{}
				for _, f := range sortedKeys(p.Fields) {
					if strings.TrimSpace(p.Fields[f]) == "" {
						continue
					}
					if c, ok := uniClean(f, p.Fields[f]); ok {
						fields[f] = c
					} else {
						l.Unread = append(l.Unread, f)
					}
				}
				no := uniPassportNo(p.Passport)
				person := byPassport[no]
				if no == "" {
					person = ""
				}
				if person == "" && (birth != "" || no == "") {
					// Two people can share a name and birthday: a different passport number says so.
					if q := byName[uniName(l.Name)+"|"+birth]; q != "" && (no == "" || hasPassport[q] == "" || hasPassport[q] == no) {
						person = q
					}
				}
				key := person
				if key == "" {
					key = no + "|" + uniName(l.Name) + "|" + birth
				}
				// The same student again is their second application, when its round or major is another one.
				if slices.ContainsFunc(seen[key], func(x map[string]string) bool { return uniSameLine(x, fields) }) {
					l.Action, l.Why = "skip", "twice"
					return nil
				}
				again := len(seen[key]) > 0
				seen[key] = append(seen[key], fields)

				if person != "" {
					row, dup := uniMatch(apps[person], taken, school, intake, fields)
					if dup {
						l.Action, l.Why = "skip", "twice"
						return nil
					}
					taken[row.Key] = true
					if row.Key == "" {
						if strings.HasPrefix(person, "c") {
							l.Action, l.Why = "skip", "no_application"
							return nil
						}
						l.Action = "apply"
						if !in.Apply {
							return nil
						}
						student := apps[person][0].StudentID
						return uniImportApplication(ctx, tx, student, l.Name, school, intake, fields)
					}
					next := map[string]string{}
					for _, f := range sortedKeys(fields) {
						switch {
						case row.Values[f] == "" && !slices.Contains(row.Locked, f):
							next[f] = fields[f]
							l.Filled = append(l.Filled, f)
						case row.Values[f] != fields[f]:
							l.Differs = append(l.Differs, f)
						}
					}
					if !row.CanEdit && len(next) > 0 { // the other team's student
						l.Action, l.Why, l.Filled = "skip", "not_yours", nil
						return nil
					}
					l.Action = "same"
					if len(next) == 0 {
						return nil
					}
					l.Action = "fill"
					if !in.Apply {
						return nil
					}
					return m.uniSaveRow(ctx, tx, row, next, "spreadsheet")
				}

				if nation == "MN" || nation == "" {
					l.Action, l.Why = "skip", "not_in_bitrix"
					return nil
				}
				if again { // a student this paste adds: another application of theirs
					l.Action = "apply"
					if !in.Apply {
						return nil
					}
					return uniImportApplication(ctx, tx, made[key], l.Name, school, intake, fields)
				}
				l.Action = "new"
				if no != "" && box == nil {
					noKey = true
				}
				if !in.Apply {
					return nil
				}
				if no != "" && box != nil {
					st.Passport = &no
				}
				consultant := textIn(p.Consultant, 60)
				if a := in.Consultants[consultant]; a != "" {
					st.AssignedTo = &a
				}
				made[key], _, err = m.uniCreate(ctx, tx, st, consultant, school, intake, fields)
				return err
			}(); err != nil {
				return err
			}
			lines = append(lines, l)
		}
		return nil
	}
	if in.Apply {
		err = pgx.BeginFunc(ctx, m.d.DB, run)
	} else {
		err = run(nil)
	}
	if err != nil {
		return err
	}
	m.Bump(spD2KR)
	return httpx.OK(w, map[string]any{"lines": lines, "applied": in.Apply, "passportsNotKept": noKey})
}
