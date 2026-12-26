package training_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
)

// A class is paid before it starts: 21 days in, the student is asked for the next one; unpaid after its first day they
// are stopped, and only the class's teacher (or a manager) lets them go on, with a reason, or out.
func TestClassPayments(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `delete from app.org_settings where key like 'times.academy%'`); err != nil {
		t.Fatal(err)
	}
	course, _ := e.seedCourseWithSteps(t, "PAY-"+uuid.NewString()[:4], "Pay level", []string{"Step 1"})
	teacherID, teacherAcc := e.seedTeacher(t, "Pay Teacher")
	otherTeacher, otherAcc := e.seedTeacher(t, "Other Teacher")
	_ = otherTeacher
	tok, tokOther := e.token(t, teacherAcc, "pay@test.local"), e.token(t, otherAcc, "other@test.local")
	class := e.seedClass(t, course, teacherID, "Pay class", "in_progress", 10)
	if _, err := e.pool.Exec(ctx, `update app.course_classes set starts_on = '2027-01-04', monthly_fee = 350000 where id = $1`, class); err != nil {
		t.Fatal(err)
	}
	day := func(m time.Month, d int) {
		t.Helper()
		e.app.Training.SetClock(func() time.Time { return time.Date(2027, m, d, 2, 0, 0, 0, time.UTC) })
		if err := e.app.Training.SweepPeriods(ctx); err != nil {
			t.Fatal(err)
		}
	}
	join := func(name string, paid bool) string {
		t.Helper()
		id, _ := e.seedStudent(t, name, "Pay")
		if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status, paid_at, created_at)
			values ($1, $2, 'active', case when $3 then timestamptz '2027-01-02 04:00Z' end, '2027-01-02 04:00Z')`, class, id, paid); err != nil {
			t.Fatal(err)
		}
		return id
	}
	list := func(student string) (out []training.ClassPayment) {
		t.Helper()
		for _, p := range mustDecodeJSON[struct{ Items []training.ClassPayment }](t, e.do(t, http.MethodGet, "/admin/v1/training/classes/"+class+"/payments", tok, nil).Body.Bytes()).Items {
			if p.StudentID == student {
				out = append(out, p)
			}
		}
		return out
	}
	status := func(student string) (s string) {
		t.Helper()
		if err := e.pool.QueryRow(ctx, `select status from app.enrollments where class_id = $1 and student_id = $2`, class, student).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	act := func(tok string, id int64, action string, body map[string]any, want int) {
		t.Helper()
		if rec := e.do(t, http.MethodPost, fmt.Sprintf("/admin/v1/training/payments/%d/%s", id, action), tok, body); rec.Code != want {
			t.Fatalf("%s: want %d, got %d (%s)", action, want, rec.Code, rec.Body.String())
		}
	}
	anu, bat := join("Anu", true), join("Bat", false)

	day(1, 4)
	if l := list(anu); len(l) != 1 || l[0].State != "paid" || l[0].StartsOn != "2027-01-04" || l[0].EndsOn != "2027-01-31" {
		t.Fatalf("Anu's first: %+v", l)
	}
	if l := list(bat); len(l) != 1 || l[0].State != "late" || status(bat) != "active" { // the first day is still fine
		t.Fatalf("Bat on the first day: %+v %s", l, status(bat))
	}
	day(1, 5)
	if l := list(bat); l[0].State != "stopped" || status(bat) != "paused" {
		t.Fatalf("Bat on the second day: %+v %s", l, status(bat))
	}
	// A plain resume isn't enough, another teacher can't decide, and a decision needs a reason.
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+class+"/enrollments/"+bat, tok, map[string]any{"status": "active"}); rec.Code != http.StatusConflict {
		t.Fatalf("resume without a decision: %d", rec.Code)
	}
	id := list(bat)[0].ID
	act(tokOther, id, "continue", map[string]any{"reason": "pays on Friday"}, http.StatusForbidden)
	act(tok, id, "continue", map[string]any{"reason": " "}, http.StatusBadRequest)
	act(tok, id, "continue", map[string]any{"reason": "pays on Friday"}, http.StatusOK)
	day(1, 8)
	if l := list(bat); l[0].State != "allowed" || status(bat) != "active" {
		t.Fatalf("Bat after the decision: %+v %s", l, status(bat))
	}
	act(tok, id, "paid", map[string]any{"paidOn": "2027-01-08"}, http.StatusOK)
	act(tok, id, "paid", nil, http.StatusConflict)

	day(1, 24)
	if len(list(anu)) != 1 {
		t.Fatal("asked for the next class too early")
	}
	day(1, 25) // 21 days in
	day(1, 25)
	l := list(anu)
	if len(l) != 2 || l[0].State != "waiting" || l[0].StartsOn != "2027-02-01" || l[0].DueOn != "2027-01-31" || l[0].Amount == nil || *l[0].Amount != 350000 {
		t.Fatalf("Anu's next: %+v", l)
	}
	var told int
	if err := e.pool.QueryRow(ctx, `select count(*) from app.notifications where account_id = $1 and title = $2`, anu, training.NextFeeTitle).Scan(&told); err != nil || told != 1 {
		t.Fatalf("Anu heard %d times: %v", told, err)
	}
	waiting := mustDecodeJSON[struct{ Items []training.ClassPayment }](t, e.do(t, http.MethodGet, "/admin/v1/training/payments", tok, nil).Body.Bytes()).Items
	if len(waiting) != 2 || !waiting[0].CanOperate {
		t.Fatalf("waiting: %+v", waiting)
	}
	if other := mustDecodeJSON[struct{ Items []training.ClassPayment }](t, e.do(t, http.MethodGet, "/admin/v1/training/payments", tokOther, nil).Body.Bytes()).Items; len(other) != 0 {
		t.Fatalf("another teacher sees them: %+v", other)
	}
	day(2, 2)
	if status(anu) != "paused" || status(bat) != "paused" {
		t.Fatalf("unpaid on the second day: %s %s", status(anu), status(bat))
	}
	act(tok, list(anu)[0].ID, "paid", nil, http.StatusOK)
	act(tok, list(bat)[0].ID, "stop", map[string]any{"reason": "no answer"}, http.StatusOK)
	if status(anu) != "active" || status(bat) != "withdrawn" {
		t.Fatalf("after paying and leaving: %s %s", status(anu), status(bat))
	}

	// Anu pays ahead for a third class, passes, and joins the next one: the payment goes along.
	day(2, 22)
	ahead := list(anu)[0]
	if ahead.StartsOn != "2027-03-01" {
		t.Fatalf("third class: %+v", ahead)
	}
	act(tok, ahead.ID, "paid", nil, http.StatusOK)
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+class+"/enrollments/"+anu, tok, map[string]any{"examResult": "passed"}); rec.Code != http.StatusOK {
		t.Fatalf("grade: %d (%s)", rec.Code, rec.Body.String())
	}
	next, _ := e.seedCourseWithSteps(t, "PAY2-"+uuid.NewString()[:4], "Pay level 2", []string{"Step 1"})
	class2 := e.seedClass(t, next, teacherID, "Pay class 2", "open", 10)
	if _, err := e.pool.Exec(ctx, `update app.course_classes set starts_on = '2027-03-03' where id = $1`, class2); err != nil {
		t.Fatal(err)
	}
	e.placeStudent(t, anu, next)
	rec := e.do(t, http.MethodPost, "/admin/v1/training/classes/"+class2+"/enrollments", tok, map[string]any{"studentId": anu, "status": "active"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("next class: %d (%s)", rec.Code, rec.Body.String())
	}
	if got := mustDecodeJSON[training.TrainingEnrollmentItem](t, rec.Body.Bytes()); got.PaidAt == nil {
		t.Fatalf("the payment didn't go along: %+v", got)
	}
}

// A real teacher comes from the staff list, once; a manager adds them, a teacher can't.
// A class that has run for months gets its start day typed in only now (or was closed and opened again): the student
// isn't billed for the months nobody counted, only for the next class, as the migration did for the classes before it.
func TestClassPaymentsStartDayTypedLate(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `delete from app.org_settings where key like 'times.academy%'`); err != nil {
		t.Fatal(err)
	}
	course, _ := e.seedCourseWithSteps(t, "LATE-"+uuid.NewString()[:4], "Late level", []string{"Step 1"})
	teacherID, _ := e.seedTeacher(t, "Late Teacher")
	class := e.seedClass(t, course, teacherID, "Late class", "in_progress", 10)
	id, _ := e.seedStudent(t, "Saraa", "Late")
	if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status, paid_at, created_at)
		values ($1, $2, 'active', '2027-01-02 04:00Z', '2027-01-02 04:00Z')`, class, id); err != nil {
		t.Fatal(err)
	}
	day := func(m time.Month, d int) (rows, asked int, status string) {
		t.Helper()
		e.app.Training.SetClock(func() time.Time { return time.Date(2027, m, d, 2, 0, 0, 0, time.UTC) })
		if err := e.app.Training.SweepPeriods(ctx); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, `select (select count(*) from app.training_periods where class_id = $1 and student_id = $2),
			(select count(*) from app.notifications where account_id = $2 and title = $3), (select status from app.enrollments where class_id = $1 and student_id = $2)`,
			class, id, training.NextFeeTitle).Scan(&rows, &asked, &status); err != nil {
			t.Fatal(err)
		}
		return rows, asked, status
	}
	if rows, _, _ := day(3, 30); rows != 0 {
		t.Fatalf("a class with no start day has %d payments", rows)
	}
	if _, err := e.pool.Exec(ctx, `update app.course_classes set starts_on = '2027-01-04', monthly_fee = 350000 where id = $1`, class); err != nil {
		t.Fatal(err)
	}
	// 30 March is the second day of the stretch 29 March – 25 April.
	if rows, asked, status := day(3, 30); rows != 1 || asked != 0 || status != "active" {
		t.Fatalf("the start day typed late: %d payments, asked %d times, %s", rows, asked, status)
	}
	if rows, asked, status := day(3, 31); rows != 1 || asked != 0 || status != "active" {
		t.Fatalf("the day after: %d payments, asked %d times, %s", rows, asked, status)
	}
	if rows, asked, status := day(4, 19); rows != 2 || asked != 1 || status != "active" {
		t.Fatalf("21 days in: %d payments, asked %d times, %s", rows, asked, status)
	}
}

func TestAddTeacher(t *testing.T) {
	e := openTestEnv(t)
	mgrID, mgrEmail := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	accID, _ := e.seedTeamStaff(t, "consultant", "staff", []string{"surgalt"})
	_, teacherAcc := e.seedTeacher(t, "Old Teacher")
	mgr, teacher := e.token(t, mgrID, mgrEmail), e.token(t, teacherAcc, "old@test.local")
	body := map[string]any{"fullName": "Real Teacher", "accountId": accID}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/teachers", teacher, body); rec.Code != http.StatusForbidden {
		t.Fatalf("a teacher adding one: %d", rec.Code)
	}
	rec := e.do(t, http.MethodPost, "/admin/v1/training/teachers", mgr, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add: %d (%s)", rec.Code, rec.Body.String())
	}
	got := mustDecodeJSON[training.TeacherSetup](t, rec.Body.Bytes())
	if !got.AccountOK || got.AccountID == nil || *got.AccountID != accID {
		t.Fatalf("added: %+v", got)
	}
	if rec := e.do(t, http.MethodPost, "/admin/v1/training/teachers", mgr, body); rec.Code != http.StatusConflict {
		t.Fatalf("twice: %d", rec.Code)
	}
	if rec := e.do(t, http.MethodPatch, "/admin/v1/training/teachers/"+got.ID, mgr, map[string]any{"status": "inactive"}); rec.Code != http.StatusOK {
		t.Fatalf("switch off: %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodGet, "/admin/v1/training/teachers/setup", mgr, nil); rec.Code != http.StatusOK {
		t.Fatalf("setup: %d", rec.Code)
	}
}
