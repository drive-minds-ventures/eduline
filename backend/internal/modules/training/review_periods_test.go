package training_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// payEnv is a class that started on 4 January 2027 and costs 350,000, in a server that takes payments by invoice.
type payEnv struct {
	*testEnv
	t                           *testing.T
	course, teacher, tok, class string
	acc1, acc2, mgr             string
}

func openPay(t *testing.T) *payEnv {
	t.Helper()
	u := testutil.Open(t, func(c *config.Config) { c.QPay.Mode = "mock" })
	e := &payEnv{testEnv: &testEnv{pool: u.Pool, verifier: u.Verifier, router: u.Router, app: u.App}, t: t}
	e.exec(`delete from app.org_settings where key like 'times.academy%'`)
	e.exec(`update app.course_classes set status = 'completed' where status in ('open', 'full', 'in_progress')`) // another test's
	e.course, _ = e.seedCourseWithSteps(t, "RVP-"+uuid.NewString()[:4], "Level", []string{"Step 1"})
	var account string
	e.teacher, account = e.seedTeacher(t, "Teacher")
	e.tok = e.token(t, account, "teacher@test.local")
	for _, a := range []*string{&e.acc1, &e.acc2} {
		id, email := e.seedTeamStaff(t, "consultant", "accountant", []string{"finance"})
		*a = e.token(t, id, email)
	}
	id, email := e.seedTeamStaff(t, "consultant", "manager", []string{"surgalt"})
	e.mgr = e.token(t, id, email)
	e.class = e.startClass("2027-01-04")
	return e
}

func (e *payEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *payEnv) startClass(starts string) string {
	e.t.Helper()
	id := e.seedClass(e.t, e.course, e.teacher, "Class "+starts, "in_progress", 10)
	e.exec(`update app.course_classes set starts_on = $2, monthly_fee = 350000 where id = $1`, id, starts)
	return id
}

func (e *payEnv) join(paid bool) string {
	e.t.Helper()
	id, _ := e.seedStudent(e.t, "Anu", "Pay")
	e.exec(`insert into app.enrollments (class_id, student_id, status, paid_at, created_at)
		values ($1, $2, 'active', case when $3 then timestamptz '2027-01-02 04:00Z' end, '2027-01-02 04:00Z')`, e.class, id, paid)
	return id
}

func (e *payEnv) day(m time.Month, d int) {
	e.t.Helper()
	e.app.Training.SetClock(func() time.Time { return time.Date(2027, m, d, 2, 0, 0, 0, time.UTC) })
	if err := e.app.Training.SweepPeriods(context.Background()); err != nil {
		e.t.Fatal(err)
	}
}

func (e *payEnv) call(method, path, tok string, body any, want int) []byte {
	e.t.Helper()
	rec := e.do(e.t, method, path, tok, body)
	if rec.Code != want {
		e.t.Fatalf("%s %s: want %d, got %d (%s)", method, path, want, rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

// payments: the student's payments in a class, newest first.
func (e *payEnv) payments(class, student string) (out []training.ClassPayment) {
	e.t.Helper()
	for _, p := range mustDecodeJSON[struct{ Items []training.ClassPayment }](e.t, e.call("GET", "/admin/v1/training/classes/"+class+"/payments", e.tok, nil, 200)).Items {
		if p.StudentID == student {
			out = append(out, p)
		}
	}
	return out
}

func (e *payEnv) status(class, student string) (s string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), `select status from app.enrollments where class_id = $1 and student_id = $2`, class, student).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *payEnv) act(id int64, action string, body map[string]any) {
	e.t.Helper()
	e.call(http.MethodPost, fmt.Sprintf("/admin/v1/training/payments/%d/%s", id, action), e.tok, body, 200)
}

func (e *payEnv) invoice(student string) (id string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), `select id::text from app.qpay_invoices where student_id = $1 and reference like 'AUTO-CLASS-%' order by created_at desc limit 1`, student).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// confirm: the accountant matches the student's transfer to the invoice.
func (e *payEnv) confirm(invoice string) {
	e.t.Helper()
	today := time.Now().In(time.FixedZone("UB", 8*3600)).Format(time.DateOnly)
	e.call("POST", "/admin/v1/finance/qpay/"+invoice+"/bank", e.acc1, map[string]any{"transaction": uuid.NewString()[:8], "amount": 350000, "paidOn": today}, 200)
}

// A student moved to another class of the level keeps owing what they hadn't paid: the first class's payment isn't the
// second one's too.
func TestTransferDoesntPayTheNextClass(t *testing.T) {
	e := openPay(t)
	anu := e.join(true)
	e.day(1, 4)
	e.day(1, 25)
	e.day(2, 1)
	other := e.startClass("2027-01-04")
	e.call("POST", "/admin/v1/training/classes/"+e.class+"/enrollments/"+anu+"/transfer", e.tok, map[string]any{"targetClassId": other}, 200)
	e.exec(`update app.enrollments set created_at = '2027-02-01 04:00Z' where class_id = $1 and student_id = $2`, other, anu)
	e.day(2, 1)
	if l := e.payments(other, anu); len(l) != 2 || l[0].State == "paid" || l[1].State != "paid" {
		t.Fatalf("after the move: %+v", l)
	}
}

// "Paid" on the enrollment settles the first payment, also for a student already stopped for it.
func TestMarkPaidLetsAStoppedStudentBack(t *testing.T) {
	e := openPay(t)
	bat := e.join(false)
	e.day(1, 4)
	e.day(1, 5)
	if e.status(e.class, bat) != "paused" {
		t.Fatal("not stopped")
	}
	e.call("PATCH", "/admin/v1/training/classes/"+e.class+"/enrollments/"+bat, e.tok, map[string]any{"markPaid": true}, 200)
	e.day(1, 5)
	if l := e.payments(e.class, bat); l[0].State != "paid" || e.status(e.class, bat) != "active" {
		t.Fatalf("after paying: %+v %s", l, e.status(e.class, bat))
	}
}

// A payment taken back after the student was stopped once: they are stopped again, not shown as stopped while they attend.
func TestPaymentTakenBackStopsAgain(t *testing.T) {
	e := openPay(t)
	bat := e.join(false)
	e.day(1, 4)
	e.day(1, 5)
	id := e.payments(e.class, bat)[0].ID
	e.act(id, "paid", nil)
	e.act(id, "unpaid", nil)
	e.day(1, 6)
	if l := e.payments(e.class, bat); l[0].State != "stopped" || e.status(e.class, bat) != "paused" {
		t.Fatalf("after taking it back: %+v %s", l, e.status(e.class, bat))
	}
}

// Accounting voids a confirmed class payment: the class shows it as not paid again.
func TestVoidedClassInvoiceIsOwedAgain(t *testing.T) {
	e := openPay(t)
	anu := e.join(true)
	e.day(1, 4)
	e.day(1, 25)
	inv := e.invoice(anu)
	e.confirm(inv)
	if l := e.payments(e.class, anu); l[0].State != "paid" || !l[0].ByInvoice {
		t.Fatalf("confirmed: %+v", l)
	}
	var ledger int64
	if err := e.pool.QueryRow(context.Background(), `select ledger_id from app.qpay_invoices where id = $1`, inv).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	e.call("POST", fmt.Sprintf("/admin/v1/finance/payments/%d/void", ledger), e.acc2, map[string]any{"reason": "another student's money"}, 200)
	l := e.payments(e.class, anu)
	if l[0].State == "paid" || l[1].State != "paid" {
		t.Fatalf("voided: %+v", l)
	}
	e.act(l[0].ID, "paid", nil) // the right transfer turned up
}

// The invoice for a payment that is settled or no longer needed isn't asked for in the student's app.
func TestStudentIsntAskedForASettledClass(t *testing.T) {
	e := openPay(t)
	anu := e.join(true)
	e.day(1, 4)
	e.day(1, 25)
	tok := e.token(t, anu, "anu@test.local")
	count := func() int {
		return len(mustDecodeJSON[struct{ Invoices []map[string]any }](t, e.call("GET", "/v1/payments", tok, nil, 200)).Invoices)
	}
	if count() != 1 {
		t.Fatalf("asked %d times", count())
	}
	e.act(e.payments(e.class, anu)[0].ID, "paid", nil)
	if count() != 0 {
		t.Fatal("still asked after staff marked it paid")
	}
}

// Left and came back in the same stretch: the old invoice, paid late, can still be confirmed and counts.
func TestOldInvoiceAfterComingBack(t *testing.T) {
	e := openPay(t)
	anu := e.join(true)
	e.day(1, 4)
	e.day(1, 25)
	inv := e.invoice(anu)
	e.call("PATCH", "/admin/v1/training/classes/"+e.class+"/enrollments/"+anu, e.tok, map[string]any{"status": "withdrawn"}, 200)
	e.day(2, 1)
	e.exec(`update app.enrollments set status = 'active', paid_at = null, created_at = '2027-02-01 04:00Z' where class_id = $1 and student_id = $2`, e.class, anu)
	e.day(2, 1)
	e.confirm(inv)
	if l := e.payments(e.class, anu); l[0].StartsOn != "2027-02-01" || l[0].State != "paid" {
		t.Fatalf("after confirming: %+v", l)
	}
}

// A class put off by two weeks takes its students' first payments along.
func TestPostponedClassMovesItsPayments(t *testing.T) {
	e := openPay(t)
	bat := e.join(false)
	e.day(1, 3)
	if l := e.payments(e.class, bat); len(l) != 1 || l[0].StartsOn != "2027-01-04" {
		t.Fatalf("before: %+v", l)
	}
	e.call("PATCH", "/admin/v1/training/classes/"+e.class, e.mgr, map[string]any{"startsOn": "2027-01-18"}, 200)
	e.day(1, 6)
	l := e.payments(e.class, bat)
	if len(l) != 1 || l[0].StartsOn != "2027-01-18" || l[0].EndsOn != "2027-02-14" || l[0].DueOn != "2027-01-17" || l[0].State != "waiting" || e.status(e.class, bat) != "active" {
		t.Fatalf("after: %+v %s", l, e.status(e.class, bat))
	}
}
