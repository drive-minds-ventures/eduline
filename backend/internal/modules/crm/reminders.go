package crm

// Reminders before a student's payments and key dates: "3 days before" by default (Settings → Rules,
// "messages.reminder_days"), to the student and, unless the company turns it off, their parents. The dates are the ones
// the app shows (KeyDates). Each date is told once per person (app.reminders_sent); one that staff moved is told again.
//
// Nothing is sent about what is done: a deadline whose stage has passed isn't among the dates, a payment whose receipt
// is in is left out, and so is a papers deadline once every paper is. KT's bills have reminders of their own (kt/jobs.go)
// and are never here; the course's invoices are e-mails a week before the month they are for (stage_rules.go), and their
// dates aren't key dates either.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/alerts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// KindDateReminders looks for dates to remind of. It queues the next run itself.
const KindDateReminders = "crm.reminders"

const reminderEvery = 30 * time.Minute

var (
	reminderDays = orgset.Number(orgset.Def{Key: "messages.reminder_days", Group: "messages", Unit: "days", Min: 0, Max: 30,
		Label: orgset.Text{MN: "Төлбөр, чухал огнооны өмнө хэд хоногийн өмнө сануулах вэ", EN: "Days before a payment or key date to remind", KO: "납부일·주요 일정 며칠 전에 알릴지"},
		Hint: orgset.Text{MN: "0 гэвэл сануулахгүй. Амралтын өдөр таарвал өмнөх ажлын өдөр очно. KT-ийн төлбөр энд хамаарахгүй.",
			EN: "0 sends none. When it falls on a day off, it goes on the working day before. KT bills have their own reminders.",
			KO: "0이면 보내지 않습니다. 휴일이면 직전 근무일에 발송됩니다. KT 요금은 별도입니다."}}, 3)
	remindParents = orgset.Switch(orgset.Def{Key: "messages.remind_parents", Group: "messages",
		Label: orgset.Text{MN: "Эцэг эхэд ч сануулах", EN: "Remind parents too", KO: "보호자에게도 알림"},
		Hint: orgset.Text{MN: "Апп-аар хүүхэдтэйгээ холбогдсон эцэг эх төлбөр, чухал огнооны сануулгыг мөн авна.",
			EN: "Parents connected to the student in the app get the same reminders.",
			KO: "앱에서 연결된 보호자도 같은 알림을 받습니다."}}, true)
	// A note for staff only: nothing in this repository says who answers the mailbox the app, the site and the
	// contracts give students.
	_ = orgset.Words(orgset.Def{Key: "messages.support_mailbox", Group: "messages",
		Label: orgset.Text{MN: "support@contact.eduline.mn хаягийг хэн хариулдаг вэ", EN: "Who answers support@contact.eduline.mn", KO: "support@contact.eduline.mn 담당자"},
		Hint: orgset.Text{MN: "Ажилтнуудад зориулсан тэмдэглэл. Сайт дээр 1 ажлын өдөрт хариулна гэж бичсэн. Оюутанд харагдахгүй.",
			EN: "A note for staff. The site promises a reply within 1 working day. Students don't see it.",
			KO: "직원용 메모입니다. 사이트에는 1영업일 내 답변으로 안내합니다. 학생에게 보이지 않습니다."}}, "Тодорхойгүй")
)

// queueReminders queues the next run unless one is waiting (a run in progress has attempts > 0).
func (m *Module) queueReminders(ctx context.Context, q *jobs.Queue, at time.Time) {
	var waiting bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null and attempts = 0)`,
		KindDateReminders).Scan(&waiting); err != nil || waiting {
		return
	}
	if err := q.EnqueueAt(ctx, KindDateReminders, struct{}{}, at); err != nil {
		slog.WarnContext(ctx, "crm: reminders not queued", "err", err)
	}
}

type remindee struct {
	student, office, name string
}

// SendReminders tells every student (and parent) whose office is open now of the dates coming up.
func (m *Module) SendReminders(ctx context.Context, now time.Time) (int, error) {
	if m.notify == nil || !m.d.Bitrix.Configured() || !m.d.Config.BitrixDemo && !m.copy.Holds(ctx, 2) {
		return 0, nil // our copy is behind: the next run
	}
	days, err := reminderDays.Get(ctx, m.d.DB)
	if err != nil || days <= 0 {
		return 0, err
	}
	parents, err := remindParents.Get(ctx, m.d.DB)
	if err != nil {
		return 0, err
	}
	rules, err := alerts.Load(ctx, m.d.DB)
	if err != nil {
		return 0, err
	}
	rows, err := m.d.DB.Query(ctx, `select s.account_id::text, coalesce(s.apply_from, 'mn'), coalesce(s.first_name, '') from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null where s.bitrix_contact_id is not null order by s.account_id`)
	if err != nil {
		return 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (remindee, error) {
		var x remindee
		return x, r.Scan(&x.student, &x.office, &x.name)
	})
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for _, x := range list {
		if rules.NextOpen(x.office, now).After(now) {
			continue
		}
		n, err := m.remindStudent(ctx, x, rules, int(days), parents, now)
		sent += n
		if err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break // the next run goes on: what was told is written down
		}
	}
	return sent, errors.Join(errs...)
}

func (m *Module) remindStudent(ctx context.Context, x remindee, rules alerts.Rules, before int, parents bool, now time.Time) (int, error) {
	dates, err := m.keyDates(ctx, x.student)
	if err != nil {
		return 0, err
	}
	today := alerts.Today(x.office, now)
	var due []keyDate
	papersLeft := -1
	for _, d := range dates {
		on, err := time.ParseInLocation(time.DateOnly, d.Date, today.Location())
		if err != nil || d.paid || on.Before(today) || rules.RemindOn(x.office, on, before).After(today) {
			continue
		}
		if d.Kind == "documents" && m.docs != nil {
			if papersLeft < 0 {
				box, err := m.docs.Checklist(ctx, x.student)
				if err != nil {
					return 0, err
				}
				papersLeft = box.Total - box.Done
				if box.Total == 0 {
					papersLeft = 1 // no list to go by: remind
				}
			}
			if papersLeft == 0 {
				continue
			}
		}
		due = append(due, d)
	}
	if len(due) == 0 {
		return 0, nil
	}
	people := []string{x.student}
	if parents {
		rows, err := m.d.DB.Query(ctx, `select distinct g.guardian_id::text from app.guardian_links g join app.accounts a on a.id = g.guardian_id
			where g.student_id = $1 and g.status = 'active' and a.deleted_at is null`, x.student)
		if err != nil {
			return 0, err
		}
		more, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return 0, err
		}
		people = append(people, more...)
	}
	sent := 0
	for _, who := range people {
		err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			var fresh []keyDate
			for _, d := range due {
				key := d.Kind + "|" + d.Label + "|" + deref(d.School)
				if who != x.student {
					key = x.student + "|" + key // a parent of two hears about each child
				}
				tag, err := tx.Exec(ctx, `insert into app.reminders_sent (account_id, key, due_on) values ($1, $2, $3) on conflict do nothing`, who, key, d.Date)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					fresh = append(fresh, d)
				}
			}
			if len(fresh) == 0 {
				return nil
			}
			title, body := reminderText(fresh, today)
			data := map[string]any{"route": "/journey"}
			if who != x.student {
				if x.name != "" {
					title = x.name + ": " + title
				}
				data = map[string]any{"route": "/guardian/progress", "studentId": x.student}
			}
			last, _ := time.ParseInLocation(time.DateOnly, fresh[len(fresh)-1].Date, today.Location())
			ends := last.AddDate(0, 0, 1)
			sent++
			return m.notify.NotifyTx(ctx, tx, who, "app", title, body, alerts.With(data, alerts.Meta{Kind: alerts.Reminder, Expires: &ends}))
		})
		if err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// reminderText: one alert for all the dates that came up together, soonest first.
func reminderText(dates []keyDate, today time.Time) (title, body string) {
	lines := make([]string, 0, len(dates))
	payment := false
	for _, d := range dates {
		payment = payment || d.Kind == "payment"
		on, _ := time.ParseInLocation(time.DateOnly, d.Date, today.Location())
		when := on.Format("01/02")
		if d.Time != nil {
			when += " " + *d.Time
		}
		switch n := int(on.Sub(today).Hours()/24 + 0.5); n {
		case 0:
			when += " (өнөөдөр)"
		case 1:
			when += " (маргааш)"
		default:
			when += fmt.Sprintf(" (%d хоногийн дараа)", n)
		}
		line := d.Label + ": " + when
		if d.School != nil {
			line += " · " + *d.School
		}
		lines = append(lines, line)
	}
	title = "Чухал огноо ойртлоо"
	if payment {
		title = "Төлбөрийн хугацаа ойртлоо"
	}
	return title, strings.Join(lines, "\n")
}
