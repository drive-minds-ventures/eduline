package training

// Paying for a class (Cyberio, 25 Dec 2026). A class is 28 days or a month and is paid before it starts, on its first
// day at the latest. 21 days into it the student is asked to pay the next one, due before that starts. A student who
// hasn't paid is stopped (their enrollment is paused) until the teacher decides, with a reason: they go on, or they
// leave. A class in the dashboard can run for several months, so each student has a row per 28 days
// (app.training_periods); when they finish it and move to another class, what they already paid goes with them.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

var classLength = orgset.Choice(orgset.Def{Key: "times.academy_length", Group: "times", Managers: true, Team: "surgalt",
	Label: orgset.Text{MN: "Сургалтын нэг ангийн хугацаа", EN: "Length of one training class", KO: "교육 과정 1회 기간"},
	Hint: orgset.Text{MN: "Нэг төлбөр энэ хугацааг хамарна. Өөрчилбөл дараагийн төлбөрөөс эхэлнэ.", EN: "One payment covers this long. A change starts with each student's next payment.",
		KO: "한 번의 결제로 이 기간을 수강합니다. 변경은 다음 결제부터 적용됩니다."},
	Options: []orgset.Option{{ID: "28", Label: orgset.Text{MN: "28 хоног", EN: "28 days", KO: "28일"}}, {ID: "month", Label: orgset.Text{MN: "1 сар", EN: "1 month", KO: "1개월"}}}}, "28")

var invoiceDay = orgset.Number(orgset.Def{Key: "times.academy_invoice_day", Group: "times", Unit: "days", Min: 1, Max: 27, Managers: true, Team: "surgalt",
	Label: orgset.Text{MN: "Дараагийн ангийн төлбөрийг хэд хоногийн дараа нэхэх вэ", EN: "When the next class is billed", KO: "다음 과정 청구 시점"},
	Hint: orgset.Text{MN: "Одоогийн анги эхэлснээс хойш энэ тооны хоногийн дараа нэхэмжилнэ. Дараагийн анги эхлэхээс өмнө төлсөн байх ёстой.",
		EN: "This many days after the current class started. It must be paid before the next one starts.", KO: "현재 과정 시작 후 이 일수가 지나면 청구합니다. 다음 과정 시작 전에 결제해야 합니다."}}, 21)

var firstDayOK = orgset.Switch(orgset.Def{Key: "times.academy_first_day", Group: "times", Managers: true, Team: "surgalt",
	Label: orgset.Text{MN: "Эхний өдөр төлж болно", EN: "Paying on the first day is allowed", KO: "첫날 결제 허용"},
	Hint: orgset.Text{MN: "Асаалттай бол төлөөгүй сурагч эхний өдрийн дараа зогсоно. Унтраавал эхний өдрөөсөө зогсоно.",
		EN: "While on, an unpaid student is stopped after the first day. Off: from the first day.", KO: "켜면 미납 학생은 첫날 이후 정지됩니다. 끄면 첫날부터 정지됩니다."}}, true)

const kindPeriods = "training.periods"

const (
	NextFeeTitle = "Дараагийн ангийн төлбөр"
	StoppedTitle = "Хичээл түр зогслоо"
	ResumedTitle = "Хичээлээ үргэлжлүүлнэ үү"
	LeftTitle    = "Сургалтаас чөлөөлөгдлөө"
)

// RegisterJobs starts the sweep that asks for the next payment and stops who hasn't paid. It looks every 3 hours; what
// it does goes by the day, so running twice changes nothing.
func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(kindPeriods, func(ctx context.Context, _ json.RawMessage) error {
		if err := m.SweepPeriods(ctx); err != nil {
			slog.WarnContext(ctx, "training: payments", "err", err)
		}
		return q.EnqueueAt(context.WithoutCancel(ctx), kindPeriods, struct{}{}, time.Now().Add(3*time.Hour))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var pending bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null)`, kindPeriods).Scan(&pending); err != nil || pending {
		return
	}
	if err := q.EnqueueAt(ctx, kindPeriods, struct{}{}, time.Now().Add(time.Minute)); err != nil {
		slog.Warn("training: payments not scheduled", "err", err)
	}
}

// SetClock swaps the clock the payments go by. Only tests use it.
func (m *Module) SetClock(now func() time.Time) { m.now = now }

var ub = finance.Zone("mn")

func (m *Module) today() time.Time {
	n := m.now().In(ub)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

type periodRules struct {
	month    bool
	billDay  int
	firstDay bool
}

func (m *Module) periodRules(ctx context.Context) (periodRules, error) {
	var r periodRules
	length, err := classLength.Get(ctx, m.d.DB)
	if err != nil {
		return r, err
	}
	day, err := invoiceDay.Get(ctx, m.d.DB)
	if err != nil {
		return r, err
	}
	r.month, r.billDay = length == "month", int(day)
	r.firstDay, err = firstDayOK.Get(ctx, m.d.DB)
	return r, err
}

// end: the last day of a class that starts that day. A month from the 31st ends on the shorter month's last day.
func (r periodRules) end(start time.Time) time.Time {
	if !r.month {
		return start.AddDate(0, 0, 27)
	}
	next := start.AddDate(0, 1, 0)
	if next.Day() != start.Day() {
		next = next.AddDate(0, 0, -next.Day()+1)
	}
	return next.AddDate(0, 0, -1)
}

// current: the stretch of the class today falls in, or its first when it hasn't started.
func (r periodRules) current(classStart, today time.Time) (time.Time, time.Time) {
	start := classStart
	for range 600 {
		end := r.end(start)
		if !end.Before(today) {
			return start, end
		}
		start = end.AddDate(0, 0, 1)
	}
	return today, r.end(today)
}

// stopsAfter: the last day an unpaid student may still come.
func (r periodRules) stopsAfter(start, due time.Time) time.Time {
	if r.firstDay && start.After(due) {
		return start
	}
	return due
}

/* ───────────── The sweep ───────────── */

// SweepPeriods makes each student's row for now and for the next class, and stops who hasn't paid.
func (m *Module) SweepPeriods(ctx context.Context) error {
	rules, err := m.periodRules(ctx)
	if err != nil {
		return err
	}
	// Left before it started, or finished and took no other class within a week: nothing to pay.
	if _, err := m.d.DB.Exec(ctx, `
		update app.training_periods p set dropped_at = now()
		from app.enrollments e
		where e.class_id = p.class_id and e.student_id = p.student_id and p.paid_at is null and p.dropped_at is null
		  and (e.status in ('withdrawn', 'rejected', 'cancelled') or (e.status in ('completed', 'failed') and p.starts_on < $1::date - 7))`, m.today()); err != nil {
		return err
	}
	rows, err := m.d.DB.Query(ctx, `
		select e.class_id::text, e.student_id::text from app.enrollments e
		join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null and cc.starts_on is not null and cc.status in ('open', 'full', 'in_progress')
		join app.students s on s.account_id = e.student_id and s.deleted_at is null
		where e.status = 'active' order by 1, 2`)
	if err != nil {
		return err
	}
	type key struct{ class, student string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (k key, err error) {
		err = r.Scan(&k.class, &k.student)
		return k, err
	})
	if err != nil {
		return err
	}
	var failed error
	for _, k := range list {
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error { return m.sweepOne(ctx, tx, rules, k.class, k.student) }); err != nil {
			failed = errors.Join(failed, fmt.Errorf("class %s: %w", k.class, err)) // the others still go on
		}
	}
	return failed
}

func (m *Module) sweepOne(ctx context.Context, tx pgx.Tx, rules periodRules, classID, studentID string) error {
	var classStart, enrolled time.Time
	var fee *int
	var paidAt *time.Time
	var status, className string
	err := tx.QueryRow(ctx, `
		select cc.starts_on, cc.monthly_fee, cc.name, e.status, e.paid_at, (e.created_at at time zone 'Asia/Ulaanbaatar')::date
		from app.enrollments e join app.course_classes cc on cc.id = e.class_id
		where e.class_id = $1 and e.student_id = $2 for update of e`, classID, studentID).Scan(&classStart, &fee, &className, &status, &paidAt, &enrolled)
	if err != nil {
		return err
	}
	if status != "active" {
		return nil
	}
	today := m.today()
	type period struct {
		id              int64
		start, end, due time.Time
		paid            *time.Time
		stopped         *time.Time
		decision        *string
	}
	last := func() (p period, ok bool, err error) {
		err = tx.QueryRow(ctx, `select id, starts_on, ends_on, due_on, paid_at, stopped_at, decision from app.training_periods
			where class_id = $1 and student_id = $2 and dropped_at is null and ends_on >= $3::date order by starts_on desc limit 1`, classID, studentID, enrolled).
			Scan(&p.id, &p.start, &p.end, &p.due, &p.paid, &p.stopped, &p.decision)
		if db.IsNoRows(err) {
			return p, false, nil
		}
		return p, err == nil, err
	}
	latest := func(a, b time.Time) time.Time {
		if a.After(b) {
			return a
		}
		return b
	}
	p, ok, err := last()
	if err != nil {
		return err
	}
	if !ok {
		// Just joined: the first payment is the one that let them in, or is due now.
		start, end := rules.current(classStart, latest(enrolled, classStart))
		how := ""
		if paidAt != nil {
			how = "first"
		}
		if end.Before(today) {
			// In the class for longer than we have counted (its start day was typed in only now, or it was opened again):
			// what they are in now counts as paid, as for the classes from before this existed (migration 00106).
			start, end = rules.current(classStart, today)
			if how = "before"; paidAt == nil {
				now := m.now()
				paidAt = &now
			}
		}
		if _, err := tx.Exec(ctx, `insert into app.training_periods (class_id, student_id, starts_on, ends_on, due_on, amount, paid_at, paid_how)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`, classID, studentID, start, end, latest(start.AddDate(0, 0, -1), enrolled), fee, paidAt, how); err != nil {
			return err
		}
	} else if p.paid == nil && paidAt != nil {
		// The first payment, confirmed on the enrollment itself (the contract's payment, or a member of staff). An earlier
		// row with this same payment came along from the class they were moved from: then this one is still owed.
		if _, err := tx.Exec(ctx, `update app.training_periods p set paid_at = $2, paid_how = 'first' where id = $1
			and not exists (select 1 from app.training_periods x where x.class_id = p.class_id and x.student_id = p.student_id and x.dropped_at is null and x.starts_on < p.starts_on
				and (x.ends_on >= $3::date or x.paid_at = $2))`, p.id, *paidAt, enrolled); err != nil {
			return err
		}
	}
	// The next class, once this one is far enough along. After a gap (a server that was off) it may take a few.
	for range 60 {
		if p, _, err = last(); err != nil {
			return err
		}
		if today.Before(p.start.AddDate(0, 0, rules.billDay)) {
			break
		}
		start := p.end.AddDate(0, 0, 1)
		end, due := rules.end(start), latest(p.end, today)
		var id int64
		if err := tx.QueryRow(ctx, `insert into app.training_periods (class_id, student_id, starts_on, ends_on, due_on, amount)
			values ($1, $2, $3, $4, $5, $6) returning id`, classID, studentID, start, end, due, fee).Scan(&id); err != nil {
			return err
		}
		if err := m.bill(ctx, tx, id, studentID, className, fee, start, due); err != nil {
			return err
		}
	}
	// Whoever hasn't paid by then is stopped, unless the teacher already let them go on.
	rows, err := tx.Query(ctx, `select id, starts_on, due_on from app.training_periods
		where class_id = $1 and student_id = $2 and dropped_at is null and paid_at is null and decision is null and stopped_at is null and starts_on <= $3::date`, classID, studentID, today)
	if err != nil {
		return err
	}
	open, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p period, err error) {
		err = r.Scan(&p.id, &p.start, &p.due)
		return p, err
	})
	if err != nil {
		return err
	}
	stop := []int64{}
	for _, o := range open {
		if today.After(rules.stopsAfter(o.start, o.due)) {
			stop = append(stop, o.id)
		}
	}
	if len(stop) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `update app.training_periods set stopped_at = now() where id = any($1)`, stop); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update app.enrollments set status = 'paused' where class_id = $1 and student_id = $2`, classID, studentID); err != nil {
		return err
	}
	if err := m.notifyStudent(ctx, tx, studentID, StoppedTitle, "«"+className+"» ангийн төлбөр төлөгдөөгүй байна. Төлбөрөө төлөх эсвэл багштайгаа холбогдоно уу.", nil); err != nil {
		return err
	}
	return audit.Log(ctx, tx, "", "training.payment.stopped", "training:enrollment:"+classID+":"+studentID, map[string]any{"periods": stop})
}

// bill asks the student for the next class: an invoice where the app takes payments, else only the message.
func (m *Module) bill(ctx context.Context, tx pgx.Tx, id int64, studentID, className string, fee *int, start, due time.Time) error {
	body := fmt.Sprintf("«%s» ангийн %s-нд эхлэх хугацааны төлбөрөө %s хүртэл төлнө үү.", className, start.Format("01-02"), due.Format("01-02"))
	if fee != nil {
		invoice, err := finance.IssueClassInvoice(ctx, tx, m.d.Config.QPay, studentID, fmt.Sprintf("AUTO-CLASS-%d", id), "Сургалтын төлбөр: "+className+", "+start.Format("2006-01-02"), int64(*fee))
		if err != nil {
			return err
		}
		if invoice != "" {
			if _, err := tx.Exec(ctx, `update app.training_periods set invoice_id = $2::uuid where id = $1`, id, invoice); err != nil {
				return err
			}
			return m.notifyStudent(ctx, tx, studentID, NextFeeTitle, body, map[string]any{"route": "/payments", "invoiceId": invoice})
		}
	}
	return m.notifyStudent(ctx, tx, studentID, NextFeeTitle, body, nil)
}

/* ───────────── Paid, stopped, decided ───────────── */

// OnClassInvoicePaid: accounting (or the payment provider) confirmed an invoice. Nothing happens unless it was for a class.
func (m *Module) OnClassInvoicePaid(ctx context.Context, tx pgx.Tx, invoiceID string, at time.Time) error {
	var id int64
	// A student who left and came back has a new row for the same days: the payment is for that one.
	err := tx.QueryRow(ctx, `select coalesce(x.id, p.id) from app.training_periods p
		left join app.training_periods x on p.dropped_at is not null and x.dropped_at is null and x.class_id = p.class_id and x.student_id = p.student_id and x.starts_on = p.starts_on
		where p.invoice_id = $1::uuid and p.paid_at is null and x.paid_at is null`, invoiceID).Scan(&id)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.settlePeriod(ctx, tx, id, at, "", "invoice")
}

// settlePeriod marks one payment as made, and lets a student stopped for it back in.
func (m *Module) settlePeriod(ctx context.Context, tx pgx.Tx, id int64, at time.Time, by, how string) error {
	var classID, studentID string
	if err := tx.QueryRow(ctx, `update app.training_periods set paid_at = $2, paid_by = nullif($3, '')::uuid, paid_how = $4, dropped_at = null where id = $1
		returning class_id::text, student_id::text`, id, at, by, how).Scan(&classID, &studentID); err != nil {
		return err
	}
	// Carried over from an earlier class and paid only now: it is this class's first payment.
	var status string
	var signed *time.Time
	if err := tx.QueryRow(ctx, `update app.enrollments set paid_at = coalesce(paid_at, $3) where class_id = $1 and student_id = $2 returning status, contract_signed_at`,
		classID, studentID, at).Scan(&status, &signed); err != nil {
		return err
	}
	if status == "pending" && signed != nil {
		return m.OnContractCompleted(ctx, tx, studentID, classID, *signed, studentID)
	}
	return m.resume(ctx, tx, classID, studentID)
}

// OnClassInvoiceVoided: accounting voided a confirmed invoice's payment, so what it paid for is owed again. A new
// transfer is marked by staff: a confirmed invoice can't be confirmed twice.
func (m *Module) OnClassInvoiceVoided(ctx context.Context, tx pgx.Tx, ledger int64) error {
	var id int64
	err := tx.QueryRow(ctx, `select p.id from app.training_periods p join app.qpay_invoices i on i.id = p.invoice_id
		where i.ledger_id = $1 and p.paid_how = 'invoice'`, ledger).Scan(&id)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := m.reopenPeriod(ctx, tx, id); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update app.training_periods set invoice_id = null where id = $1`, id)
	return err
}

// reopenPeriod takes a payment back: it is owed again, and the next sweep stops who hasn't paid by then.
func (m *Module) reopenPeriod(ctx context.Context, tx pgx.Tx, id int64) error {
	if _, err := tx.Exec(ctx, `update app.training_periods set paid_at = null, paid_by = null, paid_how = '',
		stopped_at = case when decision is null then null else stopped_at end where id = $1`, id); err != nil {
		return err
	}
	// The enrollment's own mark is its first payment's.
	_, err := tx.Exec(ctx, `update app.enrollments e set paid_at = null from app.training_periods p where p.id = $1 and e.class_id = p.class_id and e.student_id = p.student_id
		and not exists (select 1 from app.training_periods x where x.class_id = e.class_id and x.student_id = e.student_id and x.dropped_at is null and x.id <> p.id and x.starts_on < p.starts_on)`, id)
	return err
}

// settleFirst: staff marked the enrollment itself as paid, which is its first payment. One already asked for is settled,
// and a student stopped for it comes back; with none yet, the sweep makes it as paid.
func (m *Module) settleFirst(ctx context.Context, tx pgx.Tx, classID, studentID, by string) error {
	var id int64
	err := tx.QueryRow(ctx, `select p.id from app.training_periods p join app.enrollments e on e.class_id = p.class_id and e.student_id = p.student_id
		where p.class_id = $1 and p.student_id = $2 and p.paid_at is null and p.dropped_at is null and p.ends_on >= (e.created_at at time zone 'Asia/Ulaanbaatar')::date
		order by p.starts_on limit 1`, classID, studentID).Scan(&id)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.settlePeriod(ctx, tx, id, m.now(), by, "staff")
}

// stoppedSQL: e is an enrollment paused only because a payment is missing and nobody has decided yet.
const stoppedSQL = `(e.status = 'paused' and exists (select 1 from app.training_periods tp where tp.class_id = e.class_id and tp.student_id = e.student_id
	and tp.stopped_at is not null and tp.paid_at is null and tp.decision is null and tp.dropped_at is null))`

// resume lets a stopped student back in once nothing they were stopped for is open. Their seat was kept for them.
func (m *Module) resume(ctx context.Context, tx pgx.Tx, classID, studentID string) error {
	tag, err := tx.Exec(ctx, `update app.enrollments e set status = 'active' where class_id = $1 and student_id = $2 and status = 'paused' and not `+stoppedSQL+`
		and exists (select 1 from app.training_periods p where p.class_id = e.class_id and p.student_id = e.student_id and p.stopped_at is not null and p.dropped_at is null)`, classID, studentID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return m.notifyStudent(ctx, tx, studentID, ResumedTitle, "Та хичээлдээ үргэлжлүүлэн суух боломжтой боллоо.", nil)
}

// carryPayment takes the next class's payment (paid or still open) along when a student who finished one class joins
// another, so they aren't asked for the same money twice.
func (m *Module) carryPayment(ctx context.Context, tx pgx.Tx, classID, studentID string) error {
	var id int64
	var paidAt *time.Time
	err := tx.QueryRow(ctx, `
		select p.id, p.paid_at from app.training_periods p
		join app.enrollments e on e.class_id = p.class_id and e.student_id = p.student_id and e.status in ('completed', 'failed')
		where p.student_id = $1 and p.class_id <> $2 and p.dropped_at is null and p.paid_how <> 'before' and p.starts_on >= $3::date - 7
		order by p.starts_on desc limit 1`, studentID, classID, m.today()).Scan(&id, &paidAt)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	rules, err := m.periodRules(ctx)
	if err != nil {
		return err
	}
	var starts *time.Time
	if err := tx.QueryRow(ctx, `select starts_on from app.course_classes where id = $1`, classID).Scan(&starts); err != nil {
		return err
	}
	if starts == nil {
		return nil // no start day yet: nothing to count from
	}
	today := m.today()
	from := *starts
	if today.After(from) {
		from = today
	}
	start, end := rules.current(*starts, from)
	due := start.AddDate(0, 0, -1)
	if due.Before(today) {
		due = today
	}
	if _, err := tx.Exec(ctx, `update app.training_periods set class_id = $2, starts_on = $3, ends_on = $4, due_on = $5 where id = $1`, id, classID, start, end, due); err != nil {
		return err
	}
	if paidAt == nil {
		return nil
	}
	_, err = tx.Exec(ctx, `update app.enrollments set paid_at = $3 where class_id = $1 and student_id = $2`, classID, studentID, *paidAt)
	return err
}

// moveFirstPayments: a class that starts on another day takes along its students' first payments, unless a later one was
// already asked for or the student is stopped.
func (m *Module) moveFirstPayments(ctx context.Context, tx pgx.Tx, classID, from, to string) error {
	rules, err := m.periodRules(ctx)
	if err != nil {
		return err
	}
	start, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update app.training_periods p set starts_on = $3, ends_on = $4,
			due_on = greatest($3::date - 1, (select (e.created_at at time zone 'Asia/Ulaanbaatar')::date from app.enrollments e where e.class_id = p.class_id and e.student_id = p.student_id))
		where class_id = $1 and starts_on = $2::date and dropped_at is null and stopped_at is null
		and not exists (select 1 from app.training_periods x where x.class_id = p.class_id and x.student_id = p.student_id and x.dropped_at is null and x.id <> p.id)`,
		classID, from, start, rules.end(start))
	return err
}

// movePayments: a student moved to another class of the same level keeps the payments they made and owe.
func movePayments(ctx context.Context, tx pgx.Tx, from, to, studentID string) error {
	if _, err := tx.Exec(ctx, `update app.training_periods set dropped_at = now() where class_id = $1 and student_id = $2 and dropped_at is null`, to, studentID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update app.training_periods set class_id = $2 where class_id = $1 and student_id = $3 and dropped_at is null`, from, to, studentID)
	return err
}

/* ───────────── The dashboard ───────────── */

// ClassPayment is one student's payment as the class page shows it. State: paid, waiting (asked for, not due yet), late (due,
// still allowed), stopped (the teacher has to decide), allowed (goes on unpaid, with a reason).
type ClassPayment struct {
	ID          int64      `json:"id"`
	ClassID     string     `json:"classId"`
	ClassName   string     `json:"className"`
	StudentID   string     `json:"studentId"`
	FullName    string     `json:"fullName"`
	StartsOn    string     `json:"startsOn"`
	EndsOn      string     `json:"endsOn"`
	DueOn       string     `json:"dueOn"`
	Amount      *int       `json:"amount"`
	State       string     `json:"state"`
	PaidAt      *time.Time `json:"paidAt"`
	PaidBy      string     `json:"paidBy"`
	ByInvoice   bool       `json:"byInvoice"`
	HasInvoice  bool       `json:"hasInvoice"`
	Reason      string     `json:"reason"`
	DecidedBy   string     `json:"decidedBy"`
	CanOperate  bool       `json:"canOperate"`
	paidBefore  bool
	classOf     *string
	studentStat string
}

const staffNameSQL = `(select coalesce(nullif(sm.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)) from app.accounts a left join app.staff_members sm on sm.account_id = a.id where a.id = %s)`

var paymentSelect = `
	select p.id, p.class_id::text, cc.name, p.student_id::text, trim(s.last_name || ' ' || s.first_name),
	       to_char(p.starts_on, 'YYYY-MM-DD'), to_char(p.ends_on, 'YYYY-MM-DD'), to_char(p.due_on, 'YYYY-MM-DD'), p.amount,
	       case when p.paid_at is not null then 'paid' when p.decision = 'continue' then 'allowed' when p.stopped_at is not null then 'stopped'
	            when p.due_on < $1::date then 'late' else 'waiting' end,
	       p.paid_at, coalesce(` + fmt.Sprintf(staffNameSQL, "p.paid_by") + `, ''), p.paid_how = 'invoice', p.invoice_id is not null, p.reason,
	       coalesce(` + fmt.Sprintf(staffNameSQL, "p.decided_by") + `, ''), p.paid_how = 'before', cc.teacher_id::text, e.status
	from app.training_periods p
	join app.course_classes cc on cc.id = p.class_id and cc.deleted_at is null
	join app.enrollments e on e.class_id = p.class_id and e.student_id = p.student_id
	join app.students s on s.account_id = p.student_id
	left join app.teachers t on t.id = cc.teacher_id and t.deleted_at is null
	where p.dropped_at is null and `

func (m *Module) payments(ctx context.Context, where string, args ...any) ([]ClassPayment, error) {
	rows, err := m.d.DB.Query(ctx, paymentSelect+where, append([]any{m.today()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClassPayment{}
	for rows.Next() {
		var p ClassPayment
		if err := rows.Scan(&p.ID, &p.ClassID, &p.ClassName, &p.StudentID, &p.FullName, &p.StartsOn, &p.EndsOn, &p.DueOn, &p.Amount, &p.State,
			&p.PaidAt, &p.PaidBy, &p.ByInvoice, &p.HasInvoice, &p.Reason, &p.DecidedBy, &p.paidBefore, &p.classOf, &p.studentStat); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (m *Module) withRights(ctx context.Context, list []ClassPayment) []ClassPayment {
	p := auth.MustFrom(ctx)
	for i := range list {
		staffOK := p.StaffRole == auth.RoleAdmin || p.StaffRole == auth.RoleConsultant || p.StaffRole == auth.RoleEditor
		list[i].CanOperate = staffOK && staffAccessFrom(ctx).canOperate() && ensureClassOperatorAccess(ctx, m.d.DB, p.AccountID, list[i].classOf) == nil
	}
	return list
}

// GET /training/classes/{id}/payments: every student's payments for this class, newest first.
func (m *Module) adminListClassPayments(w http.ResponseWriter, r *http.Request) error {
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	list, err := m.payments(r.Context(), `p.class_id = $2 order by p.starts_on desc, 5`, classID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": m.withRights(r.Context(), list)})
}

// GET /training/payments: what is waiting: students stopped until a teacher decides, then the payments asked for and
// not made yet. A teacher sees their own classes, managers and accounting every class.
func (m *Module) adminListWaitingPayments(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	mine := ""
	if !staffAccessFrom(ctx).canViewAllStudents() {
		mine = auth.MustFrom(ctx).AccountID
	}
	list, err := m.payments(ctx, `p.paid_at is null and p.decision is null and e.status in ('active', 'paused')
		and ($2 = '' or cc.teacher_id is null or t.account_id::text = $2) order by p.stopped_at is null, p.due_on, 5 limit 200`, mine)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": m.withRights(ctx, list)})
}

// POST /training/payments/{id}/{action}: paid {paidOn?}; unpaid {} (marked by mistake); continue {reason} and
// stop {reason}: the teacher's decision about a student who hasn't paid.
func (m *Module) adminPaymentAction(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	actor := auth.MustFrom(ctx).AccountID
	var in struct {
		PaidOn string `json:"paidOn"`
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	action, reason := chi.URLParam(r, "action"), clipText(strings.TrimSpace(in.Reason), 500)
	var id int64
	if _, err := fmt.Sscan(chi.URLParam(r, "id"), &id); err != nil {
		return httpx.ErrNotFound
	}
	list, err := m.payments(ctx, `p.id = $2`, id)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return httpx.ErrNotFound
	}
	p := list[0]
	if err := ensureClassOperatorAccess(ctx, m.d.DB, actor, p.classOf); err != nil {
		return err
	}
	conflict := func(code, msg string) error { return httpx.NewError(http.StatusConflict, code, msg) }
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// The order every change here locks in: student, class, enrollment.
		var status string
		if _, err := tx.Exec(ctx, `select 1 from app.students where account_id = $1 for update`, p.StudentID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select status from app.enrollments where class_id = $1 and student_id = $2 for update`, p.ClassID, p.StudentID).Scan(&status); err != nil {
			return err
		}
		var paid, stopped bool
		if err := tx.QueryRow(ctx, `select paid_at is not null, stopped_at is not null and decision is null from app.training_periods where id = $1 for update`, id).Scan(&paid, &stopped); err != nil {
			return err
		}
		switch action {
		case "paid":
			if paid {
				return conflict("already_paid", "This payment is already marked as paid.")
			}
			at := m.now()
			if in.PaidOn != "" {
				d, err := time.ParseInLocation(time.DateOnly, in.PaidOn, ub)
				if err != nil || d.After(at) {
					return httpx.BadRequest("choose the day it was paid, today or earlier")
				}
				at = d.Add(12 * time.Hour)
			}
			if err := m.settlePeriod(ctx, tx, id, at, actor, "staff"); err != nil {
				return err
			}
		case "unpaid":
			if !paid || p.ByInvoice {
				return conflict("not_marked_by_staff", "Only a payment staff marked can be taken back. Accounting voids a confirmed invoice.")
			}
			if err := m.reopenPeriod(ctx, tx, id); err != nil {
				return err
			}
		case "continue", "stop":
			if paid || !stopped {
				return conflict("not_stopped", "This student isn't stopped for a payment.")
			}
			if reason == "" {
				return httpx.BadRequest("write a reason")
			}
			// One decision covers everything they were stopped for.
			if _, err := tx.Exec(ctx, `update app.training_periods set decision = $3, decided_by = $4, decided_at = now(), reason = $5
				where class_id = $1 and student_id = $2 and stopped_at is not null and paid_at is null and decision is null and dropped_at is null`, p.ClassID, p.StudentID, action, actor, reason); err != nil {
				return err
			}
			if action == "continue" {
				if err := m.resume(ctx, tx, p.ClassID, p.StudentID); err != nil {
					return err
				}
				break
			}
			if _, err := tx.Exec(ctx, `update app.enrollments set status = 'withdrawn', note = $3 where class_id = $1 and student_id = $2`, p.ClassID, p.StudentID, reason); err != nil {
				return err
			}
			if err := m.notifyStudent(ctx, tx, p.StudentID, LeftTitle, "«"+p.ClassName+"» ангийн бүртгэл хаагдлаа. Асуух зүйл байвал багштайгаа холбогдоно уу.", nil); err != nil {
				return err
			}
		default:
			return httpx.ErrNotFound
		}
		return audit.Log(ctx, tx, actor, "training.payment."+action, "training:enrollment:"+p.ClassID+":"+p.StudentID,
			map[string]any{"period": id, "startsOn": p.StartsOn, "paidOn": in.PaidOn, "reason": reason, "beforeStatus": status})
	})
	if err != nil {
		return err
	}
	if list, err = m.payments(ctx, `p.id = $2`, id); err != nil {
		return err
	}
	if len(list) == 0 {
		return httpx.ErrNotFound
	}
	return httpx.OK(w, m.withRights(ctx, list)[0])
}
