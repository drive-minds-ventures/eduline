package notifications_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/notifications"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/alerts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Urgent alerts go at night; the rest wait for the office of the student's country, go once however many times the
// job runs, and are dropped when they say nothing true any more.
func TestAlertsWaitForWorkingHours(t *testing.T) {
	e := testutil.Open(t)
	e.Exec(t, `delete from app.org_settings where key in ('messages.urgent', 'office.hours')`)
	ctx := context.Background()
	phones := &fakePush{byTicket: map[string]string{}}
	m := notifications.New(&deps.Deps{DB: e.Pool, Jobs: jobs.New(e.Pool), Push: phones})
	at := func(s string) time.Time {
		x, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	student := func(from string) string {
		id, _ := e.SeedStudent(t, "Alert", "Hours")
		e.Exec(t, `update app.students set apply_from = $2 where account_id = $1`, id, from)
		e.Exec(t, `insert into app.devices (token, account_id, platform) values ($2, $1, 'ios')`, id, "ok-"+id)
		return id
	}
	notify := func(who string, data map[string]any) (id int64) {
		if err := pgx.BeginFunc(ctx, e.Pool, func(tx pgx.Tx) error {
			return m.NotifyTx(ctx, tx, who, "app", "t", "b", data)
		}); err != nil {
			t.Fatal(err)
		}
		if err := e.Pool.QueryRow(ctx, `select max(id) from app.notifications where account_id = $1`, who).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	run := func(id int64, now string) (status string, sent int) {
		m.At(at(now))
		before := len(phones.requests)
		if err := m.RunSendJob(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := e.Pool.QueryRow(ctx, `select push_status from app.notifications where id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status, len(phones.requests) - before
	}
	want := func(name string, id int64, now, status string, sent int) {
		t.Helper()
		if s, n := run(id, now); s != status || n != sent {
			t.Fatalf("%s at %s: %s, %d sent; want %s, %d", name, now, s, n, status, sent)
		}
	}
	const night, morning = "2027-01-05T23:00:00+08:00", "2027-01-06T09:00:00+08:00"

	mn := student("mn")
	want("a meeting", notify(mn, map[string]any{"route": "/meetings"}), night, "sent", 1)

	news := notify(mn, map[string]any{"route": "/news/1"})
	want("a post", news, night, "pending", 0)
	want("a post, the job run again", news, night, "pending", 0)
	var booked int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.jobs where kind = 'push.send' and payload->'notificationIds' @> to_jsonb($1::bigint) and run_at = $2`,
		news, at(morning)).Scan(&booked); err != nil || booked != 1 {
		t.Fatalf("booked %d times, %v", booked, err)
	}
	want("a post", news, morning, "sent", 1)
	want("a post, the job run again", news, morning, "sent", 0)

	kr := notify(student("kr"), map[string]any{"route": "/news/1"})
	want("a student in Korea", kr, "2027-01-06T08:30:00+08:00", "sent", 1) // 09:30 in Seoul

	read := notify(mn, map[string]any{"route": "/news/2"})
	want("read meanwhile", read, night, "pending", 0)
	e.Exec(t, `update app.notifications set read_at = now() where id = $1`, read)
	want("read meanwhile", read, morning, "skipped", 0)

	item := time.Now().UnixNano()
	moved := notify(mn, alerts.With(map[string]any{"route": "/journey"}, alerts.Meta{About: &alerts.Record{ET: 1042, ID: item, Stage: "DT1042_19:CLIENT"}}))
	want("the record moved on", moved, night, "pending", 0)
	e.Exec(t, `insert into app.bitrix_stages (entity_type_id, item_id, stage_id) values (1042, $1, 'DT1042_19:UC_T9JOE9')`, item)
	want("the record moved on", moved, morning, "skipped", 0)

	ends := at("2027-01-06T00:00:00+08:00")
	late := notify(mn, alerts.With(map[string]any{"route": "/journey"}, alerts.Meta{Kind: alerts.Reminder, Expires: &ends}))
	want("too late", late, night, "pending", 0)
	want("too late", late, morning, "skipped", 0)

	// The company calls news urgent: it goes at night too.
	e.Exec(t, `insert into app.org_settings (key, value) values ('messages.urgent', '["news"]')`)
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key = 'messages.urgent'`) })
	want("urgent news", notify(mn, map[string]any{"route": "/news/3"}), night, "sent", 1)
}
