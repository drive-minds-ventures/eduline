package kt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// KindHourly runs once an hour: due-date reminders, a pay-to change going live, the request queue's timed work
// (sync.go) and removing old files. It schedules its own next run.
const KindHourly = "kt.hourly"

// keepFiles: KT sheets and receipt photos are deleted this long after their month (the bills stay).
const keepFiles = 13

// lastReminderHour: reminders that missed their hour (the server was down) still go out the same day, but not
// at night (Seoul time).
const lastReminderHour = 21

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(KindHourly, func(ctx context.Context, _ json.RawMessage) error {
		// The next run first, so one failing part never stops the hourly run.
		// The real clock, not m.now: the queue runs on it.
		next := time.Now().Truncate(time.Hour).Add(time.Hour + time.Minute)
		if err := m.scheduleHourly(ctx, next); err != nil {
			return err
		}
		return m.hourly(ctx)
	})
	q.Handle(KindBitrix, m.runBitrixJob)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.scheduleHourly(ctx, time.Now().Add(time.Minute)); err != nil {
		slog.Warn("kt: hourly job not scheduled", "err", err)
	}
}

// scheduleHourly adds a run unless one that hasn't started is already waiting (a run that is going or retrying
// has attempts > 0, so it doesn't count).
func (m *Module) scheduleHourly(ctx context.Context, at time.Time) error {
	_, err := m.d.DB.Exec(ctx, `
		insert into app.jobs (kind, run_at)
		select $1, $2 where not exists (
			select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null and attempts = 0)`, KindHourly, at)
	return err
}

func (m *Module) hourly(ctx context.Context) error {
	var errs []error
	if n, err := m.sendReminders(ctx); err != nil {
		errs = append(errs, fmt.Errorf("reminders: %w", err))
	} else if n > 0 {
		slog.InfoContext(ctx, "kt: reminders sent", "count", n)
	}
	if _, err := m.payToGoLive(ctx); err != nil {
		errs = append(errs, fmt.Errorf("pay-to: %w", err))
	}
	if err := m.queueWork(ctx); err != nil {
		errs = append(errs, fmt.Errorf("requests: %w", err))
	}
	if err := m.renewalReminders(ctx); err != nil {
		errs = append(errs, fmt.Errorf("renewals: %w", err))
	}
	if err := m.deleteOldFiles(ctx); err != nil {
		errs = append(errs, fmt.Errorf("old files: %w", err))
	}
	return errors.Join(errs...)
}

// sendReminders tells students with a bill still due: N days before the due date, on the day and once N days after,
// from the set hour (Seoul time). Each reminder goes once (app.kt_sent); a bill whose amount or due date changes starts over.
// A student who got the "bill is ready" message or the agent's own reminder (remindBills) today gets no reminder on
// top of it.
func (m *Module) sendReminders(ctx context.Context) (int, error) {
	set, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return 0, err
	}
	r := set.Reminders
	hour := m.now().In(seoul).Hour()
	if hour < r.Hour || hour > lastReminderHour {
		return 0, nil
	}
	today := m.today()
	type due struct {
		days int
		key  string
	}
	var plan []due
	if r.DaysBefore > 0 {
		plan = append(plan, due{r.DaysBefore, fmt.Sprintf("due-%d", r.DaysBefore)})
	}
	if r.OnDueDay {
		plan = append(plan, due{0, "due-0"})
	}
	if r.OverdueDays > 0 {
		plan = append(plan, due{-r.OverdueDays, fmt.Sprintf("overdue-%d", r.OverdueDays)})
	}
	sent := 0
	for _, p := range plan {
		dueOn := today.AddDate(0, 0, p.days)
		rows, err := m.d.DB.Query(ctx, `
			select b.id::text, b.student_id::text, b.bill_month from app.kt_bills b
			where b.state = 'due' and b.amount_krw > 0 and b.due_on = $1
			  and (b.ready_notified_at is null or (b.ready_notified_at at time zone 'Asia/Seoul')::date <> $2::date)
			  and (b.reminded_at is null or (b.reminded_at at time zone 'Asia/Seoul')::date <> $2::date)
			  and not exists (select 1 from app.kt_sent s where s.key = 'bill:' || b.id || ':' || $3)
			  and `+fmt.Sprintf(payable, 4), dueOn, today, p.key, set.Bills.EarlierUnpaid == "show")
		if err != nil {
			return sent, err
		}
		type target struct {
			bill, student string
			month         time.Time
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
			var t target
			return t, r.Scan(&t.bill, &t.student, &t.month)
		})
		if err != nil {
			return sent, err
		}
		for _, t := range list {
			title, body := dueSoonText(dueOn)
			switch {
			case p.days == 0:
				title, body = dueTodayText()
			case p.days < 0:
				title, body = overdueText(t.month)
			}
			err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, `insert into app.kt_sent (key, account_id) values ($1, $2) on conflict do nothing`,
					"bill:"+t.bill+":"+p.key, t.student)
				if err != nil || tag.RowsAffected() == 0 {
					return err
				}
				if _, err := tx.Exec(ctx, `update app.kt_bills set reminded_at = $2 where id = $1`, t.bill, m.now()); err != nil {
					return err
				}
				sent++
				return m.notif.NotifyTx(ctx, tx, t.student, "app", title, body, map[string]any{"route": billRoute, "ktBillId": t.bill})
			})
			if err != nil {
				return sent, err
			}
		}
	}
	return sent, nil
}

// renewalReminders: a contract ending within the renewal days (and not yet ended) gets one message to talk to the
// agent about renewing, from the reminder hour (Seoul time: the student is in Korea by then). A contract whose end
// day changes gets a new message (the key has the day). Deals with no end day (length not known) get none.
func (m *Module) renewalReminders(ctx context.Context) error {
	s, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	days := s.Reminders.RenewalDays
	hour := m.now().In(seoul).Hour()
	if days == 0 || hour < s.Reminders.Hour || hour > lastReminderHour {
		return nil
	}
	today := m.today()
	rows, err := m.d.DB.Query(ctx, `
		select d.id::text, d.student_id::text, d.contract_ends_on from app.kt_deals d
		join app.accounts a on a.id = d.student_id
		where d.status = 'sim_handed' and d.contract_ends_on between $1 and $2 and a.deleted_at is null`,
		today, today.AddDate(0, 0, days))
	if err != nil {
		return err
	}
	type one struct {
		id, student string
		ends        time.Time
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (one, error) {
		var o one
		return o, r.Scan(&o.id, &o.student, &o.ends)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		day := o.ends.Format(time.DateOnly)
		// "1-р сарын 5": the month and day, as the design's "ends on Mar 1" (no long numbers in a push).
		body := fmt.Sprintf("KT-ийн гэрээ тань %d-р сарын %d-нд дуусна. Сунгах эсэхээ KT-ийн агенттай ярилцаарай.", int(o.ends.Month()), o.ends.Day())
		if err := m.sendOnce(ctx, "renew:"+o.id+":"+day, o.student, "KT-ийн гэрээ тань дуусах гэж байна", body,
			map[string]any{"route": requestRoute, "ktDealId": o.id}); err != nil {
			return err
		}
	}
	return nil
}

// deleteOldFiles removes sheets and receipt photos whose month is more than keepFiles months back. The rows stay
// (the bill, who marked it paid and when); only the file goes, and the dashboard says so.
func (m *Module) deleteOldFiles(ctx context.Context) error {
	cutoff := m.today().AddDate(0, -keepFiles, 0)
	cutoff = time.Date(cutoff.Year(), cutoff.Month(), 1, 0, 0, 0, 0, time.UTC)
	rows, err := m.d.DB.Query(ctx, `
		select id::text, file_key from app.kt_imports where file_deleted_at is null and bill_month < $1 limit 200`, cutoff)
	if err != nil {
		return err
	}
	type file struct{ id, key string }
	sheets, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (file, error) {
		var f file
		return f, r.Scan(&f.id, &f.key)
	})
	if err != nil {
		return err
	}
	for _, f := range sheets {
		if err := m.d.Storage.Delete(ctx, f.key); err != nil {
			return err
		}
		if _, err := m.d.DB.Exec(ctx, `update app.kt_imports set file_deleted_at = now() where id = $1`, f.id); err != nil {
			return err
		}
	}
	rows, err = m.d.DB.Query(ctx, `
		select id::text, receipt_key from app.kt_bills where receipt_key is not null and bill_month < $1 limit 500`, cutoff)
	if err != nil {
		return err
	}
	receipts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (file, error) {
		var f file
		return f, r.Scan(&f.id, &f.key)
	})
	if err != nil {
		return err
	}
	for _, f := range receipts {
		if err := m.d.Storage.Delete(ctx, f.key); err != nil {
			return err
		}
		if _, err := m.d.DB.Exec(ctx, `update app.kt_bills set receipt_key = null where id = $1 and receipt_key = $2`, f.id, f.key); err != nil {
			return err
		}
	}
	_, err = m.d.DB.Exec(ctx, `delete from app.kt_sent where sent_at < now() - interval '400 days'`)
	return err
}
