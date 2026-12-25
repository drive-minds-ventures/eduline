package staff_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type studentPage struct {
	Items []struct {
		ID           string `json:"id"`
		FirstName    string `json:"firstName"`
		BitrixStatus string `json:"bitrixStatus"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func TestAppStudentsList(t *testing.T) {
	env := testutil.Open(t)
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	env.SetDashboard(t, viewer, "manager")
	tok := env.Token(t, viewer)
	tag := uuid.NewString()[:8] // this test's students only: the database is shared
	a, _ := env.SeedStudent(t, "Alpha"+tag, "Bat")
	b, _ := env.SeedStudent(t, "Beta"+tag, "Bold")
	env.Exec(t, `update app.students set bitrix_status = 'error', bitrix_error = 'no phone', bitrix_contact_id = $2 where account_id = $1`, b, int64(900000000)+int64(uuid.New().ID()%1000000))

	get := func(path string) studentPage {
		t.Helper()
		rec := env.Do(t, "GET", path, tok, nil)
		if rec.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
		}
		var p studentPage
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	p := get("/admin/v1/students?q=" + tag)
	if len(p.Items) != 2 || p.Items[0].ID != b || p.Items[1].ID != a {
		t.Fatalf("search by name: want [b a] newest first, got %+v", p.Items)
	}
	if p := get("/admin/v1/students?q=" + tag + "&bitrixStatus=error"); len(p.Items) != 1 || p.Items[0].ID != b {
		t.Fatalf("status filter: got %+v", p.Items)
	}
	// Pages of one: the cursor walks to the second student and stops.
	p1 := get("/admin/v1/students?q=" + tag + "&limit=1")
	if len(p1.Items) != 1 || p1.NextCursor == nil {
		t.Fatalf("page 1: %+v", p1)
	}
	p2 := get("/admin/v1/students?q=" + tag + "&limit=1&cursor=" + *p1.NextCursor)
	if len(p2.Items) != 1 || p2.Items[0].ID != a || p2.NextCursor != nil {
		t.Fatalf("page 2: %+v", p2)
	}
	if rec := env.Do(t, "GET", "/admin/v1/students?bitrixStatus=nope", tok, nil); rec.Code != 400 {
		t.Fatalf("bad status: %d", rec.Code)
	}
	if rec := env.Do(t, "GET", "/admin/v1/students/"+a, tok, nil); rec.Code != 200 {
		t.Fatalf("one student: %d", rec.Code)
	}
}

func TestAppStudentRelink(t *testing.T) {
	env := testutil.Open(t)
	consultant, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, consultant, "manager")
	id, _ := env.SeedStudent(t, "Relink", "Me")
	env.Exec(t, `update app.students set bitrix_status = 'error', bitrix_error = 'timeout' where account_id = $1`, id)

	rec := env.Do(t, "POST", "/admin/v1/students/"+id+"/relink", env.Token(t, consultant), nil)
	if rec.Code != 200 {
		t.Fatalf("relink: %d %s", rec.Code, rec.Body.String())
	}
	var s struct {
		BitrixStatus string  `json:"bitrixStatus"`
		BitrixError  *string `json:"bitrixError"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	if s.BitrixStatus != "pending" || s.BitrixError != nil {
		t.Fatalf("after relink: %+v", s)
	}
	var jobs, logs int
	_ = env.Pool.QueryRow(t.Context(), `select count(*) from app.jobs where kind = 'bitrix.link' and payload->>'accountId' = $1`, id).Scan(&jobs)
	_ = env.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where action = 'student.relink' and target = $1`, "student:"+id).Scan(&logs)
	if jobs != 1 || logs != 1 {
		t.Fatalf("want 1 queued link job and 1 log row, got %d and %d", jobs, logs)
	}
}

// Someone signed up with a phone a student in the CRM already has. Staff say whether it is them.
func TestAnswerPhoneMatch(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	manager, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, manager, "manager")
	stranger, _ := env.SeedStaff(t, auth.RoleConsultant)
	contact := 700_000_000 + int64(uuid.New().ID()%90_000_000)
	waiting := func() string {
		id, _ := env.SeedStudent(t, "Phone", "Match")
		env.Exec(t, `update app.students set bitrix_contact_id = null, match_contact_id = $2, bitrix_status = 'pending' where account_id = $1`, id, contact)
		return id
	}
	answer := func(staff, id, match string) int {
		t.Helper()
		return env.Do(t, "POST", "/admin/v1/students/"+id+"/relink", env.Token(t, staff), map[string]string{"match": match}).Code
	}
	state := func(id string) (linked, match *int64, refused bool) {
		t.Helper()
		if err := env.Pool.QueryRow(t.Context(), `select bitrix_contact_id, match_contact_id, match_refused_at is not null from app.students where account_id = $1`, id).
			Scan(&linked, &match, &refused); err != nil {
			t.Fatal(err)
		}
		return linked, match, refused
	}

	a, b, c := waiting(), waiting(), waiting()
	if code := answer(stranger, a, "same"); code != 403 {
		t.Fatalf("a consultant without that student: %d, want 403", code)
	}
	if code := answer(manager, a, "maybe"); code != 400 {
		t.Fatalf("bad answer: %d, want 400", code)
	}
	if code := answer(manager, a, "same"); code != 200 {
		t.Fatalf("same: %d", code)
	}
	if linked, match, _ := state(a); linked == nil || *linked != contact || match != nil {
		t.Fatalf("same: linked %v match %v", linked, match)
	}
	if code := answer(manager, a, "same"); code != 409 {
		t.Fatalf("answered twice: %d, want 409", code)
	}
	if code := answer(manager, b, "same"); code != 409 {
		t.Fatalf("a second account for one person: %d, want 409", code)
	}
	if code := answer(manager, c, "new"); code != 200 {
		t.Fatalf("new: %d", code)
	}
	if linked, match, refused := state(c); linked != nil || match != nil || !refused {
		t.Fatalf("new: linked %v match %v refused %v", linked, match, refused)
	}
}

func TestStaffOpenOnlyTheirStudents(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	id, _ := env.SeedStudent(t, "Own", "Student") // of the academy
	get := func(role string, teams ...string) int {
		t.Helper()
		staff, _ := env.SeedStaff(t, auth.RoleConsultant)
		env.SetDashboard(t, staff, role, teams...)
		return env.Do(t, "GET", "/admin/v1/students/"+id, env.Token(t, staff), nil).Code
	}
	for _, c := range []struct {
		name, role, team string
		want             int
	}{{"no team", "staff", "", 403}, {"another team", "staff", "d2mn", 403}, {"the academy", "staff", "surgalt", 200}, {"KT agent", "staff", "kt", 403}, {"KT manager", "manager", "kt", 403}, {"a manager", "manager", "d2mn", 200}} {
		if got := get(c.role, c.team); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	staff, _ := env.SeedStaff(t, auth.RoleConsultant)
	if code := env.Do(t, "GET", "/admin/v1/students", env.Token(t, staff), nil).Code; code != 403 {
		t.Errorf("the whole list for someone who is no manager: %d, want 403", code)
	}
}

func TestCorrectBirthDate(t *testing.T) {
	env := testutil.Open(t)
	id, _ := env.SeedStudent(t, "Birth", "Date")
	young, adult := time.Now().AddDate(-16, 0, 0).Format(time.DateOnly), time.Now().AddDate(-19, 0, 0).Format(time.DateOnly)
	env.Exec(t, `update app.students set birth_date = $2::text::date where account_id = $1`, id, young)
	born := func() (s string) {
		t.Helper()
		if err := env.Pool.QueryRow(t.Context(), `select to_char(birth_date, 'YYYY-MM-DD') from app.students where account_id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	profile := func(date string) {
		t.Helper()
		body := map[string]any{"firstName": "Birth", "lastName": "Date", "group": "academy", "birthDate": date}
		if rec := env.Do(t, "PUT", "/v1/me/profile", env.Token(t, id), body); rec.Code != 200 {
			t.Fatalf("profile: %d %s", rec.Code, rec.Body)
		}
	}
	// A student under 18 can't make themselves 18 (their parent co-signs), but can fix a slip.
	profile(adult)
	if got := born(); got != young {
		t.Fatalf("the student changed it to %s", got)
	}
	slip := time.Now().AddDate(-17, 0, 0).Format(time.DateOnly)
	profile(slip)
	if got := born(); got != slip {
		t.Fatalf("a correction under 18: %s, want %s", got, slip)
	}
	manager, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, manager, "manager")
	path := "/admin/v1/students/" + id
	if rec := env.Do(t, "PATCH", path, env.Token(t, manager), map[string]string{"birthDate": "2999-01-01"}); rec.Code != 400 {
		t.Fatalf("a date to come: %d, want 400", rec.Code)
	}
	if rec := env.Do(t, "PATCH", path, env.Token(t, manager), map[string]string{"birthDate": adult}); rec.Code != 200 || born() != adult {
		t.Fatalf("staff: %d, now %s", rec.Code, born())
	}
	var logged int
	if err := env.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where action = 'student.birth_date' and target = 'student:' || $1::text`, id).Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("%d audit rows, %v", logged, err)
	}
}

// KT's own people are outsiders: they find only the students who asked for a KT number or agreed to one, and see how to
// reach them, nothing else.
func TestKTFindsOnlyWhoAsked(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	mark := "Kt" + uuid.NewString()[:8]
	contact := 600_000_000 + int64(uuid.New().ID()%90_000_000)
	student := func(first string, n int64) string {
		id, _ := env.SeedStudent(t, first, mark)
		env.Exec(t, `update app.students set bitrix_contact_id = $2, birth_date = '2005-05-05' where account_id = $1`, id, contact+n)
		return id
	}
	record := func(et int, n int64, fields string) {
		env.Exec(t, `insert into app.crm_records (entity_type_id, id, fields, updated_at)
			values ($1, $2, jsonb_build_object('contactId', $2::bigint) || $3::jsonb, now())`, et, contact+n, fields)
	}
	never, asked, wants, piped, wrote, opened := student("Never", 1), student("Asked", 2), student("Wants", 3), student("Piped", 4), student("Wrote", 5), student("Opened", 6)
	env.Exec(t, `insert into app.kt_deals (student_id, status, source) values ($1, 'cancelled', 'app')`, asked)
	record(1046, 3, `{"categoryId": 25, "UF_CRM_11_KR_NUM_WANT": "Y"}`)
	record(1046, 1, `{"categoryId": 25, "UF_CRM_11_KR_NUM_WANT": "N"}`)
	record(1042, 4, `{"categoryId": 47}`)
	for _, id := range []string{wrote, opened} {
		env.Exec(t, `insert into app.conversations (student_id, program) values ($1, 'kt')`, id)
	}
	env.Exec(t, `insert into app.messages (conversation_id, sender_id, body) select id, $1, 'Сайн уу' from app.conversations where student_id = $1`, wrote)
	for _, role := range []string{"staff", "manager"} {
		staff, _ := env.SeedStaff(t, auth.RoleConsultant)
		env.SetDashboard(t, staff, role, "kt")
		tok := env.Token(t, staff)
		rec := env.Do(t, "GET", "/admin/v1/students?q="+mark, tok, nil)
		var list struct {
			Items []struct {
				ID, FirstName   string
				BirthDate       *string
				BitrixContactID *int64
			}
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		found := map[string]bool{}
		for _, s := range list.Items {
			found[s.ID] = true
			if s.BirthDate != nil || s.BitrixContactID != nil {
				t.Errorf("%s: KT sees %s's birth date or card", role, s.FirstName)
			}
		}
		if len(found) != 4 || !found[asked] || !found[wants] || !found[piped] || !found[wrote] {
			t.Errorf("%s finds %v (%d %s)", role, found, rec.Code, rec.Body)
		}
		for id, want := range map[string]int{never: 403, opened: 403, asked: 200, wants: 200} {
			if got := env.Do(t, "GET", "/admin/v1/students/"+id, tok, nil).Code; got != want {
				t.Errorf("%s opens %s: %d, want %d", role, id, got, want)
			}
		}
		if got := env.Do(t, "PATCH", "/admin/v1/students/"+asked, tok, map[string]string{"birthDate": "2000-01-01"}).Code; got != 403 {
			t.Errorf("%s corrects a birth date: %d", role, got)
		}
		for _, path := range []string{"/admin/v1/students/" + asked + "/guardians", "/admin/v1/crm/log"} {
			if got := env.Do(t, "GET", path, tok, nil).Code; got != 403 {
				t.Errorf("%s reads %s: %d", role, path, got)
			}
		}
		if got := env.Do(t, "POST", "/admin/v1/kt/chats", tok, map[string]string{"studentId": never}).Code; got != 403 {
			t.Errorf("%s writes to a student who never asked: %d", role, got)
		}
		if got := env.Do(t, "POST", "/admin/v1/kt/chats", tok, map[string]string{"studentId": wants}).Code; got != 200 {
			t.Errorf("%s writes to a student who agreed: %d", role, got)
		}
	}
	manager, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, manager, "manager", "d2mn", "kt")
	if got := env.Do(t, "GET", "/admin/v1/students/"+never, env.Token(t, manager), nil).Code; got != 200 {
		t.Errorf("Eduline's manager who also does KT: %d", got)
	}
}
