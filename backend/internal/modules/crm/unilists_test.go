package crm_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type uniRowOut struct {
	Key          string `json:"key"`
	EntityTypeID int    `json:"entityTypeId"`
	StudentID    int64  `json:"studentId"`
	Name         string `json:"name"`
	Nationality  string `json:"nationality"`
	HasPassport  bool   `json:"hasPassport"`
	Passport     string `json:"passport"`
	School       string `json:"school"`
	Intake       string `json:"intake"`
	Consultant   struct {
		ID, Name string
	} `json:"consultant"`
	Values    map[string]string `json:"values"`
	Locked    []string          `json:"locked"`
	Corrected []string          `json:"corrected"`
	Missing   []string          `json:"missing"`
	CanEdit   bool              `json:"canEdit"`
}

type uniOut struct {
	Intakes []struct {
		Key      string
		Students int
	} `json:"intakes"`
	Intake    string      `json:"intake"`
	Rows      []uniRowOut `json:"rows"`
	Sheets    []struct{ School, By string }
	Schools   []string `json:"schools"`
	All       bool     `json:"all"`
	CanAdd    bool     `json:"canAdd"`
	CanImport bool     `json:"canImport"`
}

type uniLinesOut struct {
	Lines []struct {
		Action, Why             string
		Filled, Differs, Unread []string
	} `json:"lines"`
}

const uniBase = "/admin/v1/crm/uni-lists"

func openUni(t *testing.T, sealed bool) env {
	key := ""
	if sealed {
		key = base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	}
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMTokenKey = key })}
	clean := func() {
		e.Exec(t, `delete from app.uni_students`)
		e.Exec(t, `delete from app.uni_answers`)
		e.Exec(t, `delete from app.uni_sheets`)
	}
	clean()
	t.Cleanup(clean)
	return e
}

func TestUniListsFromBitrix(t *testing.T) {
	e := openUni(t, true)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	first := decode[uniOut](t, e.do(t, "GET", uniBase, admin, nil), 200)
	if len(first.Intakes) < 2 || !first.All || !first.CanAdd || !first.CanImport || len(first.Schools) == 0 {
		t.Fatalf("lists: %+v", first.Intakes)
	}
	// Every application is on exactly one list.
	seen, total := map[string]uniRowOut{}, 0
	for _, in := range first.Intakes {
		l := decode[uniOut](t, e.do(t, "GET", uniBase+"?intake="+in.Key, admin, nil), 200)
		if len(l.Rows) != in.Students {
			t.Fatalf("%q: %d rows, counted %d", in.Key, len(l.Rows), in.Students)
		}
		total += in.Students
		for _, r := range l.Rows {
			if r.Intake != in.Key || r.StudentID != 0 {
				t.Fatalf("row %+v on %q", r, in.Key)
			}
			seen[r.Key] = r
		}
	}
	if len(seen) != total || total < 50 {
		t.Fatalf("%d rows, %d different", total, len(seen))
	}

	// A consultant sees their own students only; other teams don't get the page at all.
	id, _, staff := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = 31 where account_id = $1`, id)
	t.Cleanup(func() { e.Exec(t, `update app.staff_members set bitrix_user_id = null where account_id = $1`, id) })
	l := decode[uniOut](t, e.do(t, "GET", uniBase, staff, nil), 200)
	n := 0
	for _, in := range l.Intakes {
		n += in.Students
	}
	if n == 0 || n >= total || l.All || l.CanImport || !l.CanAdd {
		t.Fatalf("consultant: %d of %d, %+v", n, total, l)
	}
	for _, r := range l.Rows {
		if r.Consultant.ID != "b:31" {
			t.Fatalf("someone else's: %+v", r)
		}
	}
	_, _, d4 := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	if rec := e.do(t, "GET", uniBase, d4, nil); rec.Code != 403 {
		t.Fatalf("D4: %d", rec.Code)
	}
	if m := decode[map[string]any](t, e.do(t, "GET", uniBase+"/missing", d4, nil), 200); m["count"].(float64) != 0 {
		t.Fatalf("D4 missing: %v", m)
	}
	decode[map[string]any](t, e.do(t, "GET", uniBase+"/missing", staff, nil), 200)
	// A consultant works on the list but doesn't take it out as a file.
	if rec := e.do(t, "POST", uniBase+"/sheet", staff, map[string]any{"intake": "2027-spring", "school": "Inha"}); rec.Code != 403 || !strings.Contains(rec.Body.String(), "export_forbidden") {
		t.Fatalf("consultant's sheet: %d %s", rec.Code, rec.Body)
	}
	// Accounting reads everyone's, changes nothing and can't open passport numbers.
	_, _, acc := e.staff(t, auth.RoleConsultant, "accountant", "acc_kr")
	al := decode[uniOut](t, e.do(t, "GET", uniBase, acc, nil), 200)
	if !al.All || al.CanAdd || len(al.Rows) == 0 || slices.ContainsFunc(al.Rows, func(r uniRowOut) bool { return r.CanEdit || r.Values["visaType"] != "" }) {
		t.Fatalf("accounting: %+v", al)
	}
	if rec := e.do(t, "POST", uniBase+"/sheet", acc, map[string]any{"intake": al.Intake, "school": al.Rows[0].School}); rec.Code != 403 {
		t.Fatalf("accounting's sheet: %d", rec.Code)
	}

	// Blanks are filled here; what the card answers isn't.
	var open, locked uniRowOut
	for _, r := range seen {
		if r.EntityTypeID == 1050 && r.Values["examNo"] == "" && r.Values["note"] == "" {
			open = r
		}
		if r.EntityTypeID == 1050 && slices.Contains(r.Locked, "result") { // of the Seoul consultant's own team
			locked = r
		}
	}
	got := decode[uniRowOut](t, e.do(t, "PATCH", uniBase+"/rows/"+open.Key, admin, map[string]any{"fields": map[string]string{"examNo": "K-2027-1", "note": "x"}}), 200)
	if got.Values["examNo"] != "K-2027-1" || got.Values["note"] != "x" {
		t.Fatalf("filled: %+v", got)
	}
	t.Cleanup(func() { e.Exec(t, `delete from app.crm_extras where value ->> 'applicationNo' = 'K-2027-1'`) })
	// Nor by the student's own consultant, only by a manager (TestUniCorrection).
	if locked.Consultant.ID != "" {
		var user int64
		if _, err := fmt.Sscanf(locked.Consultant.ID, "b:%d", &user); err != nil {
			t.Fatal(err)
		}
		e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, user)
	}
	if rec := e.do(t, "PATCH", uniBase+"/rows/"+locked.Key, staff, map[string]any{"fields": map[string]string{"result": "", "note": "y"}}); rec.Code != http.StatusConflict {
		t.Fatalf("locked: %d", rec.Code)
	}
	if rec := e.do(t, "PATCH", uniBase+"/rows/"+open.Key, admin, map[string]any{"fields": map[string]string{"round": "77"}}); rec.Code != 400 {
		t.Fatalf("bad round: %d", rec.Code)
	}
}

func TestUniOwnStudents(t *testing.T) {
	e := openUni(t, true)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	mineID, _, mine := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	_, _, other := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	_, _, viewer := e.staff(t, auth.RoleViewer, "manager", "d2kr")

	add := map[string]any{"school": "Gachon University", "intake": "2027-spring", "fields": map[string]string{"degree": "학부", "round": "2"},
		"student": map[string]any{"name": "NGUYEN TEST AN", "nationality": "베트남", "birthDate": "2004.1.31", "gender": "f", "passport": "c 123-4567"}}
	if rec := e.do(t, "POST", uniBase+"/students", viewer, add); rec.Code != 403 {
		t.Fatalf("viewer adds: %d", rec.Code)
	}
	row := decode[uniRowOut](t, e.do(t, "POST", uniBase+"/students", mine, add), 201)
	if row.StudentID == 0 || row.Nationality != "VN" || !row.HasPassport || row.School != "Gachon" || row.Values["degree"] != "bachelor" || !row.CanEdit || row.Consultant.ID != "a:"+mineID {
		t.Fatalf("added: %+v", row)
	}
	student := fmt.Sprintf("%s/students/%d", uniBase, row.StudentID)
	if s := decode[map[string]any](t, e.do(t, "GET", student, mine, nil), 200); s["passport"] != "C1234567" || s["birthDate"] != "2004-01-31" {
		t.Fatalf("student: %v", s)
	}
	// The number is sealed, and the log doesn't hold it.
	var leaks int
	if err := e.Pool.QueryRow(t.Context(), `select (select count(*) from app.uni_students where passport_sealed::text like '%C1234567%' or encode(passport_sealed, 'escape') like '%C1234567%')
		+ (select count(*) from app.audit_log where data::text like '%C1234567%')`).Scan(&leaks); err != nil || leaks != 0 {
		t.Fatalf("passport in the clear: %d %v", leaks, err)
	}
	for _, c := range []struct {
		method, path string
		body         any
	}{{"GET", student, nil}, {"PATCH", student, map[string]any{"name": "X"}}, {"DELETE", student, nil},
		{"POST", student + "/applications", map[string]any{"school": "Inha", "intake": "2027-spring"}},
		{"PATCH", uniBase + "/rows/" + row.Key, map[string]any{"fields": map[string]string{"note": "x"}}},
		{"DELETE", uniBase + "/applications/" + strings.TrimPrefix(row.Key, "own-"), nil}} {
		if rec := e.do(t, c.method, c.path, other, c.body); rec.Code != 404 {
			t.Errorf("another consultant %s %s: %d", c.method, c.path, rec.Code)
		}
	}

	// Two universities: choosing one answers the other.
	second := decode[uniRowOut](t, e.do(t, "POST", student+"/applications", mine, map[string]any{"school": "Inha", "intake": "2027-spring"}), 201)
	if rec := e.do(t, "POST", student+"/applications", mine, map[string]any{"school": "INHA University", "intake": "2027-spring"}); rec.Code != http.StatusConflict {
		t.Fatalf("twice at one university: %d %s", rec.Code, rec.Body)
	}
	for _, k := range []string{row.Key, second.Key} {
		row = decode[uniRowOut](t, e.do(t, "PATCH", uniBase+"/rows/"+k, mine, map[string]any{"fields": map[string]string{"result": "합격", "examNo": "7"}}), 200)
		if !slices.Equal(row.Missing, []string{"enrol"}) {
			t.Fatalf("missing: %+v", row)
		}
	}
	decode[uniRowOut](t, e.do(t, "PATCH", uniBase+"/rows/"+second.Key, mine, map[string]any{"fields": map[string]string{"enrol": "yes"}}), 200)
	l := decode[uniOut](t, e.do(t, "GET", uniBase+"?intake=2027-spring", mine, nil), 200)
	if len(l.Rows) != 2 {
		t.Fatalf("mine: %+v", l.Rows)
	}
	for _, r := range l.Rows {
		if r.School == "Gachon" && (r.Values["enrol"] != "no" || r.Values["reason"] != "→ Inha" || len(r.Missing) != 0) {
			t.Fatalf("the other university: %+v", r)
		}
	}
	if l := decode[uniOut](t, e.do(t, "GET", uniBase+"?intake=2027-spring", other, nil), 200); len(l.Rows) != 0 {
		t.Fatalf("another consultant sees %+v", l.Rows)
	}

	// The list for the university: passport numbers, and a note of who prepared it.
	sheet := decode[uniOut](t, e.do(t, "POST", uniBase+"/sheet", boss, map[string]any{"intake": "2027-spring", "school": "Inha", "keys": []string{second.Key}}), 200)
	if len(sheet.Rows) != 1 || sheet.Rows[0].Passport != "C1234567" {
		t.Fatalf("sheet: %+v", sheet.Rows)
	}
	if l := decode[uniOut](t, e.do(t, "GET", uniBase+"?intake=2027-spring", boss, nil), 200); len(l.Sheets) != 1 || l.Sheets[0].School != "Inha" || l.Sheets[0].By == "" {
		t.Fatalf("sheets: %+v", l.Sheets)
	}

	// Off the last list, the student goes too.
	decode[map[string]bool](t, e.do(t, "DELETE", uniBase+"/applications/"+strings.TrimPrefix(second.Key, "own-"), mine, nil), 200)
	decode[map[string]bool](t, e.do(t, "DELETE", student, mine, nil), 200)
	if rec := e.do(t, "GET", student, boss, nil); rec.Code != 404 {
		t.Fatalf("deleted: %d", rec.Code)
	}
}

func TestUniPassportNeedsTheKey(t *testing.T) {
	e := openUni(t, false)
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	body := map[string]any{"school": "Inha", "intake": "2027-spring", "student": map[string]any{"name": "TEST", "nationality": "MM", "passport": "MF1"}}
	if rec := e.do(t, "POST", uniBase+"/students", boss, body); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("kept in the clear: %d %s", rec.Code, rec.Body)
	}
	var n int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.uni_students`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("half a student: %d %v", n, err)
	}
}

func TestUniImport(t *testing.T) {
	e := openUni(t, true)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	lanID, _, _ := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	_, _, staff := e.staff(t, auth.RoleConsultant, "staff", "d2kr")
	row := func(name, birth, nation, pass string, f map[string]string) map[string]any {
		return map[string]any{"name": name, "birthDate": birth, "nationality": nation, "passport": pass, "gender": "F", "consultant": "김선생", "fields": f}
	}
	body := func(school string, apply bool, rows ...map[string]any) map[string]any {
		return map[string]any{"intake": "2027-spring", "school": school, "apply": apply, "rows": rows, "consultants": map[string]string{"김선생": lanID}}
	}
	run := func(b map[string]any) uniLinesOut {
		t.Helper()
		return decode[uniLinesOut](t, e.do(t, "POST", uniBase+"/import", admin, b), 200)
	}
	count := func() (n int) {
		if err := e.Pool.QueryRow(t.Context(), `select count(*) from app.uni_applications where deleted_at is null`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	an := row("TRAN TEST LAN", "2003-05-06", "베트남", "P100", map[string]string{"result": "합격", "topik": "TOPIK 4", "visa": "??"})
	rows := []map[string]any{an, an, row("BOLD TEST", "2003-01-01", "몽골", "E1", nil), row("", "", "", "", nil), row("MYAT TEST", "31/02/03", "미얀마", "", nil)}
	if rec := e.do(t, "POST", uniBase+"/import", staff, body("Inha", true, rows...)); rec.Code != 403 {
		t.Fatalf("a consultant imports: %d", rec.Code)
	}
	for _, apply := range []bool{false, true} {
		r := run(body("Inha", apply, rows...))
		var got []string
		for _, l := range r.Lines {
			got = append(got, l.Action+l.Why)
		}
		if !slices.Equal(got, []string{"new", "skiptwice", "skipnot_in_bitrix", "skipno_name", "new"}) || !slices.Equal(r.Lines[0].Unread, []string{"visa"}) || !slices.Equal(r.Lines[4].Unread, []string{"birthDate"}) {
			t.Fatalf("apply %v: %+v", apply, r.Lines)
		}
		if n := count(); (n != 0) != apply {
			t.Fatalf("apply %v: %d applications", apply, n)
		}
	}
	// The same student at another university: found by passport, or by name and birthday when the number is missing.
	r := run(body("Gachon", true, row("Tran  Test-Lan", "", "베트남", "p-100", nil)))
	if r.Lines[0].Action != "apply" {
		t.Fatalf("known student: %+v", r.Lines)
	}
	// Pasting again fills blanks, changes nothing, and says what differs.
	r = run(body("Inha", true, row("TRAN TEST LAN", "2003-05-06", "베트남", "", map[string]string{"result": "불합격", "examNo": "55"})))
	if l := r.Lines[0]; l.Action != "fill" || !slices.Equal(l.Filled, []string{"examNo"}) || !slices.Equal(l.Differs, []string{"result"}) {
		t.Fatalf("again: %+v", l)
	}
	// A line with neither passport number nor birthday finds the student it added, instead of adding them again.
	r = run(body("Inha", true, row("MYAT TEST", "31/02/03", "미얀마", "", map[string]string{"topik": "3"})))
	if r.Lines[0].Action != "fill" {
		t.Fatalf("again, with nothing to go by: %+v", r.Lines)
	}
	if n := count(); n != 3 {
		t.Fatalf("%d applications, want 3", n)
	}
	l := decode[uniOut](t, e.do(t, "GET", uniBase+"?intake=2027-spring", admin, nil), 200)
	i := slices.IndexFunc(l.Rows, func(r uniRowOut) bool { return r.Name == "TRAN TEST LAN" && r.School == "Inha" })
	if i < 0 || l.Rows[i].Values["result"] != "accepted" || l.Rows[i].Values["examNo"] != "55" || l.Rows[i].Consultant.ID != "a:"+lanID {
		t.Fatalf("imported: %+v", l.Rows)
	}
}

// Two rounds, or two majors, at one university are two applications.
func TestUniSameSchoolTwice(t *testing.T) {
	e := openUni(t, true)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	row := func(name, pass string, f map[string]string) map[string]any {
		return map[string]any{"name": name, "nationality": "베트남", "passport": pass, "fields": f}
	}
	run := func(apply bool, rows ...map[string]any) (got []string) {
		t.Helper()
		b := map[string]any{"intake": "2027-spring", "school": "Inha", "apply": apply, "rows": rows}
		for _, l := range decode[uniLinesOut](t, e.do(t, "POST", uniBase+"/import", admin, b), 200).Lines {
			got = append(got, l.Action+l.Why)
		}
		return got
	}
	r1, r2 := row("TRAN LAN", "P100", map[string]string{"round": "1차", "result": "합격"}), row("TRAN LAN", "P100", map[string]string{"round": "2차", "result": "합격"})
	two := row("LE HOA", "P200", map[string]string{"major": "경영", "round": "1차"})
	other := row("LE HOA", "P200", map[string]string{"major": "경제", "round": "1차"})
	for _, apply := range []bool{false, true} {
		if got := run(apply, r1, r2, r2, two, other); !slices.Equal(got, []string{"new", "apply", "skiptwice", "new", "apply"}) {
			t.Fatalf("apply %v: %v", apply, got)
		}
	}
	if got := run(true, r2, r1, other); !slices.Equal(got, []string{"same", "same", "same"}) {
		t.Fatalf("pasted again: %v", got)
	}
	lan := func() (rows []uniRowOut) {
		for _, r := range decode[uniOut](t, e.do(t, "GET", uniBase+"?intake=2027-spring", admin, nil), 200).Rows {
			if r.Name == "TRAN LAN" {
				rows = append(rows, r)
			}
		}
		slices.SortFunc(rows, func(a, b uniRowOut) int { return strings.Compare(a.Values["round"], b.Values["round"]) })
		return rows
	}
	rows := lan()
	if len(rows) != 2 || rows[0].StudentID != rows[1].StudentID {
		t.Fatalf("Lan's rows: %+v", rows)
	}
	// Enrolling through the second round answers for the first.
	e.do(t, "PATCH", uniBase+"/rows/"+rows[1].Key, admin, map[string]any{"fields": map[string]string{"enrol": "yes"}})
	if rows = lan(); rows[0].Values["enrol"] != "no" || rows[0].Values["reason"] != "→ Inha, 2-р ээлж" || rows[1].Values["enrol"] != "yes" {
		t.Fatalf("after choosing round 2: %+v", rows)
	}
	// By hand: the second application says what it is.
	add := fmt.Sprintf("%s/students/%d/applications", uniBase, rows[0].StudentID)
	for _, c := range []struct {
		fields map[string]string
		want   int
	}{{nil, 409}, {map[string]string{"round": "2"}, 409}, {map[string]string{"round": "9"}, 400}, {map[string]string{"round": "3"}, 201}, {map[string]string{"round": "3"}, 409}} {
		if rec := e.do(t, "POST", add, admin, map[string]any{"school": "Inha", "intake": "2027-spring", "fields": c.fields}); rec.Code != c.want {
			t.Fatalf("add %v: %d %s, want %d", c.fields, rec.Code, rec.Body, c.want)
		}
	}
	if rows = lan(); len(rows) != 3 || rows[2].Values["round"] != "3" {
		t.Fatalf("a third: %+v", rows)
	}
}
