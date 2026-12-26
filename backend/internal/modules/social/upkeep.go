package social

// Every few hours: chats past the time the company keeps them are deleted, and each page's key is tried once a day, so
// an ended key shows before somebody's answer fails.

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

const (
	upkeepEvery = 6 * time.Hour
	forgetRun   = 200 // chats one run deletes, so a mistake is seen before it is everyone's
)

var keepMonths = orgset.Number(orgset.Def{Key: "privacy.social_months", Group: "privacy", Unit: "months", Min: 0, Max: 60,
	Label: orgset.Text{MN: "Facebook, Instagram чатыг хэдэн сар хадгалах вэ", EN: "Months to keep Facebook and Instagram chats", KO: "페이스북·인스타그램 채팅 보관 기간"},
	Hint: orgset.Text{MN: "Сүүлийн зурваснаас хойш ийм хугацаа өнгөрсөн чат, файл нь манай системээс бүр мөсөн устна. Сурагчийн карт, гэрээ үлдэнэ. Facebook дээрх чат тэндээ үлдэнэ. 0 = устгахгүй.",
		EN: "A chat this long after its last message is deleted from our system for good, with its files. The student's card and contracts stay, and so does the chat on Facebook. 0 = never delete.",
		KO: "마지막 메시지 이후 이 기간이 지난 채팅과 파일은 우리 시스템에서 영구 삭제됩니다. 학생 카드와 계약, 페이스북의 채팅은 남습니다. 0 = 삭제하지 않음."}}, 0)

// RunRetention deletes the chats that have been quiet for longer than the setting says.
func (m *Module) RunRetention(ctx context.Context) (int, error) {
	// An event no job could read holds someone's words too.
	if _, err := m.d.DB.Exec(ctx, `delete from app.social_events where created_at < now() - interval '30 days'`); err != nil {
		return 0, err
	}
	months, err := keepMonths.Get(ctx, m.d.DB)
	if err != nil || months < 1 {
		return 0, err
	}
	n := 0
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id from app.social_threads where last_at < now() - make_interval(months => $1) order by last_at limit $2 for update skip locked`, int(months), forgetRun)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil || len(ids) == 0 {
			return err
		}
		if err := forget(ctx, tx, ids); err != nil {
			return err
		}
		n = len(ids)
		return audit.Log(ctx, tx, "", "social.expired", "social", map[string]any{"chats": n, "months": months})
	})
	return n, err
}

func (m *Module) checkPages(ctx context.Context) error {
	rows, err := m.d.DB.Query(ctx, `select id::text from app.social_pages where status <> 'off' and coalesce(checked_at, '-infinity') < now() - interval '20 hours'`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := m.check(ctx, id); err != nil {
			slog.WarnContext(ctx, "social: page not checked", "err", err)
		}
	}
	return nil
}

func (m *Module) registerUpkeep(q *jobs.Queue) {
	next := func(ctx context.Context) {
		var waiting bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null and attempts = 0)`, kindUpkeep).Scan(&waiting); err != nil || waiting {
			return
		}
		if err := q.EnqueueAt(ctx, kindUpkeep, struct{}{}, time.Now().Add(upkeepEvery)); err != nil {
			slog.WarnContext(ctx, "social: upkeep not queued", "err", err)
		}
	}
	q.Handle(kindUpkeep, func(ctx context.Context, _ json.RawMessage) error { // never retried: the next run is the retry
		if n, err := m.RunRetention(ctx); err != nil || n > 0 {
			slog.InfoContext(ctx, "social: old chats deleted", "chats", n, "err", err)
		}
		if m.on() {
			if err := m.checkPages(ctx); err != nil {
				slog.WarnContext(ctx, "social: pages not checked", "err", err)
			}
		}
		next(context.WithoutCancel(ctx))
		return nil
	})
	next(context.Background())
}
