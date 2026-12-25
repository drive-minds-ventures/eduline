package notifications

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/alerts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// claimLapse: a worker that died while sending leaves its alerts to the next one after this. Longer than a job may
// run (2 minutes) and shorter than the time after which the queue gives the job to another (3 minutes).
const claimLapse = "150 seconds"

type pendingAlert struct {
	id          int64
	title, body string
	data        map[string]any
	tokens      []string
}

// claim is the one gate between an alert and the phones. Of the alerts named it takes those that may go now, so that
// no other run sends them too; books the ones that wait for working hours; and drops the ones with no phone, already
// read, past their use, or about a stage the record has left.
func (m *Module) claim(ctx context.Context, ids []int64, now time.Time) ([]pendingAlert, error) {
	var out []pendingAlert
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		rules, err := alerts.Load(ctx, tx)
		if err != nil {
			return err
		}
		// office: the student's own, a guardian's by their child, staff by Mongolia.
		rows, err := tx.Query(ctx, `
			select n.id, n.source, n.title, n.body, n.data, coalesce(n.alert_kind, ''),
			       array(select token from app.devices d where d.account_id = n.account_id),
			       coalesce(s.apply_from, (select c.apply_from from app.guardian_links g join app.students c on c.account_id = g.student_id
			         where g.guardian_id = n.account_id and g.status = 'active' order by g.created_at limit 1), 'mn'),
			       n.send_after is not null and n.send_after > $2::timestamptz + interval '1 minute', -- the two clocks may differ a little
			       n.expires_at is not null and n.expires_at <= $2
			         or n.send_after is not null and (n.read_at is not null
			           or n.about is not null and exists (select 1 from app.bitrix_stages b
			             where b.entity_type_id = (n.about->>'et')::int and b.item_id = (n.about->>'id')::bigint and b.stage_id <> n.about->>'stage')
			           or n.source = 'chat' and exists (select 1 from app.notifications later
			             where later.account_id = n.account_id and later.source = 'chat' and later.push_status = 'pending' and later.id > n.id))
			from app.notifications n left join app.students s on s.account_id = n.account_id
			where n.id = any($1) and n.push_status = 'pending' and (n.claimed_at is null or n.claimed_at < now() - interval '`+claimLapse+`')
			order by n.id for update of n skip locked`, ids, now)
		if err != nil {
			return err
		}
		type row struct {
			pendingAlert
			source, kind, office string
			booked, useless      bool
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var p row
			return p, r.Scan(&p.id, &p.source, &p.title, &p.body, &p.data, &p.kind, &p.tokens, &p.office, &p.booked, &p.useless)
		})
		if err != nil {
			return err
		}
		var skipped, take []int64
		waits := map[time.Time][]int64{}
		for _, p := range list {
			if p.kind == "" {
				p.kind = alerts.KindOf(p.source, p.data)
			}
			switch at := rules.SendAt(p.kind, p.office, now); {
			case len(p.tokens) == 0 || p.useless:
				skipped = append(skipped, p.id)
			case p.booked: // a job run twice: the one booked for the opening sends it
			case at.After(now):
				at = at.UTC()
				waits[at] = append(waits[at], p.id)
			default:
				take, out = append(take, p.id), append(out, p.pendingAlert)
			}
		}
		if len(skipped) > 0 {
			if _, err := tx.Exec(ctx, `update app.notifications set push_status = 'skipped' where id = any($1)`, skipped); err != nil {
				return err
			}
		}
		for at, ids := range waits {
			slices.Sort(ids)
			if _, err := tx.Exec(ctx, `update app.notifications set send_after = $2 where id = any($1)`, ids, at); err != nil {
				return err
			}
			if err := jobs.EnqueueAtTx(ctx, tx, jobs.KindPushSend, sendJob{NotificationIDs: ids}, at); err != nil {
				return err
			}
		}
		if len(take) == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, `update app.notifications set claimed_at = now() where id = any($1)`, take)
		return err
	})
	return out, err
}
