package crm_test

import (
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Three days before a payment the student and their parent hear of it once; nobody hears of one that is paid, and a
// date staff moved is told again.
func TestDateReminders(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	// A reminder moves to the working day before a day off: here every day is one, so the test doesn't hang on the date.
	week := `{"days":[1,2,3,4,5,6,7],"open":"09:00","close":"18:00","lunchFrom":"","lunchTo":"","meetingMinutes":30,"holidays":[]}`
	e.Exec(t, `insert into app.org_settings (key, value) values ('office.hours', $1::jsonb) on conflict (key) do update set value = excluded.value`,
		`{"mn":`+week+`,"kr":`+week+`}`)
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key = 'office.hours'`) })
	mn := time.FixedZone("ULAT", 8*3600)
	const deadline = "UF_CRM_9_1789396642927"
	empty := map[string]any{}
	for _, f := range []string{"UF_CRM_9_1789392201838", "UF_CRM_9_1789392220019", "UF_CRM_9_1788164093316", "UF_CRM_9_1789392244584", "UF_CRM_9_1789396658065",
		"UF_CRM_9_DORM_DEADLINE", "UF_CRM_9_1789396770522", "UF_CRM_9_LEVEL_TEST_AT", "UF_CRM_9_1789396677148", "UF_CRM_9_1788082672", "UF_CRM_9_1789396743932",
		"UF_CRM_9_1789396708088", "UF_CRM_9_1789396756712", "UF_CRM_9_1787827741481"} {
		empty[f] = ""
	}
	day := time.Now().In(mn).AddDate(0, 0, 10)
	date := func(d time.Time) string { return d.Format("2006-01-02") + "T03:00:00+03:00" }
	empty[deadline] = date(day)
	student, _, item := e.payStudent(t, 1042, 19, "DT1042_19:UC_SA20MK", empty)
	parent, _ := e.SeedGuardian(t)
	stranger, _ := e.SeedGuardian(t)
	e.Exec(t, `insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status) values
		($1, $2, 'mother', 'M', '99110011', 'active'), ($1, $3, 'father', 'F', '99110012', 'revoked')`, student, parent, stranger)
	at := func(before int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day()-before, 11, 0, 0, 0, mn)
	}
	told := func(who string) (n int, last string) {
		t.Helper()
		if err := e.Pool.QueryRow(t.Context(), `select count(*), coalesce(max(title || ' / ' || body), '') from app.notifications
			where account_id = $1 and alert_kind = 'reminder' and body like '%төлбөр%: '||$2||'%'`, who, day.Format("01/02")).Scan(&n, &last); err != nil {
			t.Fatal(err)
		}
		return n, last
	}
	run := func(now time.Time) {
		t.Helper()
		if _, err := e.App.CRM.SendReminders(t.Context(), now); err != nil {
			t.Fatal(err)
		}
	}
	run(at(4))
	if n, s := told(student); n != 0 {
		t.Fatalf("four days before: %s", s)
	}
	run(at(3))
	run(at(2))
	if n, s := told(student); n != 1 || !strings.Contains(s, "3 хоногийн дараа") {
		t.Fatalf("student: %d %s", n, s)
	}
	if n, s := told(parent); n != 1 || !strings.HasPrefix(s, "Сарнай: ") {
		t.Fatalf("parent: %d %s", n, s)
	}
	if n, _ := told(stranger); n != 0 {
		t.Fatal("a parent whose link was taken back was told")
	}
	set := func(f map[string]any) {
		t.Helper()
		if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": 1042, "id": item, "fields": f}, nil); err != nil {
			t.Fatal(err)
		}
	}
	day = day.AddDate(0, 0, 1)
	set(map[string]any{deadline: date(day)})
	run(at(3))
	if n, _ := told(student); n != 1 {
		t.Fatalf("a moved date: %d", n)
	}
	// The receipt is with staff.
	day = day.AddDate(0, 0, 1)
	set(map[string]any{deadline: date(day)})
	e.Exec(t, `insert into app.student_documents (student_id, requirement, label, object_key, filename, status) values ($1, '1042:'||$2::bigint::text||':UF_CRM_9_1787827741481', 'r', gen_random_uuid()::text, 'r.pdf', 'uploaded')`, student, item)
	run(at(3))
	if n, _ := told(student); n != 0 {
		t.Fatalf("a paid one: %d", n)
	}
}
