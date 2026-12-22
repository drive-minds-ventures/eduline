package notifications_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/notifications"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// fakePush accepts every token that starts with "ok", "gone" or "late", refuses "bad" at send time, and at
// receipt time says "gone" was uninstalled and has no receipt yet for "late". Only the start counts: the rest of a token
// is a random id, which can hold "bad" itself.
type fakePush struct {
	byTicket map[string]string
	requests []int // messages in each request
	failOn   int   // this request (from 1) fails
}

func (f *fakePush) Send(_ context.Context, msgs []push.Message) ([]push.Result, error) {
	f.requests = append(f.requests, len(msgs))
	if len(f.requests) == f.failOn {
		return nil, errors.New("expo is down")
	}
	out := make([]push.Result, len(msgs))
	for i, m := range msgs {
		t := m.To
		out[i] = push.Result{Token: t}
		if strings.HasPrefix(t, "bad-") {
			out[i].Err = errors.New("InvalidCredentials: bad")
			continue
		}
		out[i].TicketID = "ticket-" + t
		f.byTicket[out[i].TicketID] = t
	}
	return out, nil
}

func (f *fakePush) Receipts(_ context.Context, ids []string) (map[string]push.Receipt, error) {
	out := map[string]push.Receipt{}
	for _, id := range ids {
		switch t := f.byTicket[id]; {
		case strings.HasPrefix(t, "late-"):
		case strings.HasPrefix(t, "gone-"):
			out[id] = push.Receipt{Invalid: true, Err: errors.New("DeviceNotRegistered: gone")}
		default:
			out[id] = push.Receipt{}
		}
	}
	return out, nil
}

// A push Expo accepted is checked again later: a phone Apple says is gone loses its token and its error is kept,
// a push no phone got ends "failed", and a receipt that isn't ready yet is asked for again.
func TestPushReceipts(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()
	m := notifications.New(&deps.Deps{DB: e.Pool, Jobs: jobs.New(e.Pool), Push: &fakePush{byTicket: map[string]string{}}})
	tag := uuid.NewString()[:8]
	t.Cleanup(func() {
		_, _ = e.Pool.Exec(ctx, `delete from app.jobs where kind = $1 and payload::text like '%' || $2 || '%'`, jobs.KindPushReceipts, tag)
	})

	notify := func(tokens ...string) (int64, string) {
		acc, _ := e.SeedStudent(t, "Push", "Receipt")
		for _, tok := range tokens {
			e.Exec(t, `insert into app.devices (token, account_id, platform) values ($1, $2, 'ios')`, tok+"-"+tag+"-"+acc[:8], acc)
		}
		var id int64
		if err := e.Pool.QueryRow(ctx, `insert into app.notifications (account_id, source, title, body, data)
			values ($1, 'app', 't', 'b', '{}') returning id`, acc).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := m.RunSendJob(ctx, id); err != nil {
			t.Fatalf("send: %v", err)
		}
		return id, acc
	}
	status := func(id int64) (string, string) {
		var s string
		var e2 *string
		if err := e.Pool.QueryRow(ctx, `select push_status, push_error from app.notifications where id = $1`, id).Scan(&s, &e2); err != nil {
			t.Fatal(err)
		}
		if e2 == nil {
			return s, ""
		}
		return s, *e2
	}
	// runReceipts runs the receipt job queued for the notification and reports whether another round was queued.
	runReceipts := func(id int64) bool {
		var jobID int64
		var payload json.RawMessage
		if err := e.Pool.QueryRow(ctx, `select id, payload from app.jobs where kind = $1 and (payload->'checks'->0->>'notificationId')::bigint = $2
			and done_at is null order by id limit 1`, jobs.KindPushReceipts, id).Scan(&jobID, &payload); err != nil {
			t.Fatalf("no receipt job for %d: %v", id, err)
		}
		e.Exec(t, `update app.jobs set done_at = now() where id = $1`, jobID)
		if err := m.RunReceiptsJob(ctx, payload); err != nil {
			t.Fatalf("receipts: %v", err)
		}
		var more bool
		_ = e.Pool.QueryRow(ctx, `select exists(select 1 from app.jobs where kind = $1 and (payload->'checks'->0->>'notificationId')::bigint = $2
			and done_at is null)`, jobs.KindPushReceipts, id).Scan(&more)
		return more
	}
	devices := func(acc string) int {
		var n int
		_ = e.Pool.QueryRow(ctx, `select count(*) from app.devices where account_id = $1`, acc).Scan(&n)
		return n
	}

	// Two phones, one uninstalled: still "sent", but the error and the dead token are dealt with.
	id, acc := notify("ok", "gone")
	if s, _ := status(id); s != "sent" {
		t.Fatalf("after send: %s, want sent", s)
	}
	if runReceipts(id) {
		t.Fatal("every receipt was ready, yet another round was queued")
	}
	if s, msg := status(id); s != "sent" || !strings.Contains(msg, "DeviceNotRegistered") {
		t.Fatalf("after receipts: %s %q, want sent with DeviceNotRegistered", s, msg)
	}
	if n := devices(acc); n != 1 {
		t.Fatalf("devices left: %d, want 1", n)
	}

	// One phone refused at send, the other gone at receipt: nobody got it.
	id, _ = notify("bad", "gone")
	if s, msg := status(id); s != "sent" || !strings.Contains(msg, "InvalidCredentials") {
		t.Fatalf("after send: %s %q, want sent with InvalidCredentials", s, msg)
	}
	runReceipts(id)
	if s, _ := status(id); s != "failed" {
		t.Fatalf("after receipts: %s, want failed", s)
	}

	// Every phone refused at send: failed at once, nothing to check later.
	id, _ = notify("bad")
	if s, _ := status(id); s != "failed" {
		t.Fatalf("all refused: %s, want failed", s)
	}

	// A receipt that isn't ready is asked for again, up to three rounds.
	id, _ = notify("late")
	for round := 1; round <= 2; round++ {
		if !runReceipts(id) {
			t.Fatalf("a missing receipt wasn't asked for again (round %d)", round)
		}
	}
	if runReceipts(id) {
		t.Fatal("asked for a receipt a fourth time")
	}
	if s, _ := status(id); s != "sent" {
		t.Fatalf("no receipt: %s, want sent", s)
	}
}

// Pushes to many people go out 100 phones to a request. When a request fails, the retry sends only what hasn't gone out.
func TestPushBatchResumes(t *testing.T) {
	e := testutil.Open(t)
	fake := &fakePush{byTicket: map[string]string{}, failOn: 2}
	m := notifications.New(&deps.Deps{DB: e.Pool, Jobs: jobs.New(e.Pool), Push: fake})
	ids := make([]int64, 0, 61)
	for i := range 61 { // 60 people with two phones, one with none
		acc, _ := e.SeedStudent(t, "Push", "Batch")
		if i < 60 {
			e.Exec(t, `insert into app.devices (token, account_id, platform) values ('ok-1-' || $1::text, $1::uuid, 'ios'), ('ok-2-' || $1::text, $1::uuid, 'ios')`, acc)
		}
		var id int64
		if err := e.Pool.QueryRow(t.Context(), `insert into app.notifications (account_id, source, title) values ($1, 'admin', 't') returning id`, acc).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := m.RunSendJobs(t.Context(), ids); err == nil {
		t.Fatal("the failed request was not reported, so nothing would retry it")
	}
	for range 2 { // the retry, and a repeat of a finished job
		if err := m.RunSendJobs(t.Context(), ids); err != nil {
			t.Fatal(err)
		}
	}
	if got := fake.requests; len(got) != 3 || got[0] != 100 || got[1] != 20 || got[2] != 20 {
		t.Fatalf("messages per request %v, want 100, then 20 that failed, then those 20 again", got)
	}
	var sent, skipped int
	if err := e.Pool.QueryRow(t.Context(), `select count(*) filter (where push_status = 'sent'), count(*) filter (where push_status = 'skipped')
		from app.notifications where id = any($1)`, ids).Scan(&sent, &skipped); err != nil || sent != 60 || skipped != 1 {
		t.Fatalf("sent %d skipped %d (%v), want 60 and 1", sent, skipped, err)
	}
}
