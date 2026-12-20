package content

// A post can tell its readers it is out: with notify set, the moment it goes live (now, or at the planned time)
// every student who can see it, and the active guardians of those students, get a push that opens the post. It goes
// once per post: notified_at records it, and publishing the post again later sends nothing.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// KindNotify is the job that sends a post's push when it goes live. payload: notifyJob.
const KindNotify = "content.notify"

type notifyJob struct {
	PostID string `json:"postId"`
}

// Notifier is notifications.Module (an interface, so content doesn't import it).
type Notifier interface {
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

func (m *Module) RegisterJobs(q *jobs.Queue) { q.Handle(KindNotify, m.notifyJob) }

// audienceOf lists the accounts that see post p in their feed: students in its groups (with a signed contract for
// KT content) and the active guardians of those students, as far as its show_to lets them. Staff aren't in it. Used for the push and for the
// dashboard's "N of M opened". It refers to the post as p.
const audienceOf = `
	select s.account_id from app.students s join app.accounts a on a.id = s.account_id
	where a.kind = 'student' and a.deleted_at is null and p.show_to <> 'guardians'
	  and (cardinality(p.group_ids) = 0 or s.group_id = any(p.group_ids))
	  and (not p.requires_contract or s.contract_signed_at is not null)
	union
	select g.guardian_id from app.guardian_links g
	  join app.students s on s.account_id = g.student_id
	  join app.accounts a on a.id = g.guardian_id
	where g.status = 'active' and a.deleted_at is null and p.show_to <> 'students'
	  and (cardinality(p.group_ids) = 0 or s.group_id = any(p.group_ids))
	  and (not p.requires_contract or s.contract_signed_at is not null)`

// scheduleNotify books the push for when the post goes live. A post planned for later and then moved has more
// than one job; each checks the post when it runs, so only the one at the right time sends.
func scheduleNotify(ctx context.Context, tx pgx.Tx, p AdminPost) error {
	if !p.Notify || p.NotifiedAt != nil || p.Status != "published" || p.PublishedAt == nil {
		return nil
	}
	b, _ := json.Marshal(notifyJob{PostID: p.ID})
	_, err := tx.Exec(ctx, `insert into app.jobs (kind, payload, run_at) values ($1, $2, $3)`, KindNotify, b, *p.PublishedAt)
	return err
}

// pushBody is the line under the post's title in the push: its summary, or a plain line for its kind.
func pushBody(kind, summary string) string {
	if s := strings.TrimSpace(summary); s != "" {
		if utf8.RuneCountInString(s) > 140 {
			s = string([]rune(s)[:139]) + "…"
		}
		return s
	}
	switch kind {
	case "kt":
		return "Шинэ КТ контент нэмэгдлээ"
	case "blog":
		return "Шинэ нийтлэл гарлаа"
	}
	return "Eduline-д шинэ мэдээ гарлаа"
}

// notifyJob sends the push if the post is live now, still wants it and hasn't had it. Claiming notified_at and
// writing every inbox row happen in one transaction: all of it, or (to be tried again) none.
func (m *Module) notifyJob(ctx context.Context, payload json.RawMessage) error {
	var j notifyJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return err
	}
	if m.notify == nil {
		return nil
	}
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var id, kind, title, summary string
		err := tx.QueryRow(ctx, `
			update app.posts p set notified_at = now()
			where p.id::text = $1 and p.notify and p.notified_at is null
			  and p.status = 'published' and p.published_at <= now() + interval '5 seconds'
			returning p.id::text, p.kind, p.title, p.summary`, j.PostID).Scan(&id, &kind, &title, &summary)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // unpublished, moved later, already sent, or push turned off
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select x.account_id::text from app.posts p, lateral (`+audienceOf+`) x(account_id)
			where p.id::text = $1`, id)
		if err != nil {
			return err
		}
		accounts, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		data := map[string]any{"route": "/news/" + id, "postId": id}
		body := pushBody(kind, summary)
		for _, a := range accounts {
			if err := m.notify.NotifyTx(ctx, tx, a, "app", title, body, data); err != nil {
				return err
			}
		}
		return nil
	})
}

// maxSchedule: how far ahead a post can be planned.
const maxSchedule = 90 * 24 * time.Hour
