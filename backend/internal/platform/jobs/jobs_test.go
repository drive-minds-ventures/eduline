package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type state struct {
	Attempts int
	Done     bool
	Failed   bool
	LastErr  *string
	RunIn    time.Duration
}

// setup gives each test its own job kind and a queue that only ever sees jobs of that kind: other tests' leftovers
// are parked in the far future first.
func setup(t *testing.T) (*testutil.Env, *jobs.Queue, string) {
	t.Helper()
	env := testutil.Open(t)
	env.Exec(t, `update app.jobs set run_at = now() + interval '100 years' where done_at is null and failed_at is null`)
	return env, jobs.New(env.Pool), "test." + uuid.NewString()[:8]
}

func read(t *testing.T, env *testutil.Env, kind string) state {
	t.Helper()
	var s state
	var runIn float64
	err := env.Pool.QueryRow(context.Background(), `select attempts, done_at is not null, failed_at is not null, last_error,
		extract(epoch from run_at - now()) from app.jobs where kind = $1`, kind).Scan(&s.Attempts, &s.Done, &s.Failed, &s.LastErr, &runIn)
	if err != nil {
		t.Fatalf("read job: %v", err)
	}
	s.RunIn = time.Duration(runIn * float64(time.Second))
	return s
}

func runOnce(t *testing.T, q *jobs.Queue) bool {
	t.Helper()
	worked, err := q.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	return worked
}

func TestRunsAndFinishes(t *testing.T) {
	env, q, kind := setup(t)
	var got map[string]string
	q.Handle(kind, func(_ context.Context, p json.RawMessage) error { return json.Unmarshal(p, &got) })
	if err := q.Enqueue(context.Background(), kind, map[string]string{"hello": "world"}); err != nil {
		t.Fatal(err)
	}
	if !runOnce(t, q) {
		t.Fatal("the job wasn't picked up")
	}
	if got["hello"] != "world" {
		t.Fatalf("payload = %v", got)
	}
	if s := read(t, env, kind); !s.Done || s.Attempts != 1 {
		t.Fatalf("state = %+v, want done after 1 attempt", s)
	}
	if runOnce(t, q) {
		t.Fatal("a finished job ran again")
	}
}

func TestNotDueYet(t *testing.T) {
	_, q, kind := setup(t)
	q.Handle(kind, func(context.Context, json.RawMessage) error { t.Fatal("ran early"); return nil })
	if err := q.EnqueueAt(context.Background(), kind, nil, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if runOnce(t, q) {
		t.Fatal("a job due in an hour ran now")
	}
}

func TestRetryBacksOff(t *testing.T) {
	env, q, kind := setup(t)
	q.Handle(kind, func(context.Context, json.RawMessage) error { return errors.New("bitrix is down") })
	if err := q.Enqueue(context.Background(), kind, nil); err != nil {
		t.Fatal(err)
	}
	runOnce(t, q)
	s := read(t, env, kind)
	if s.Done || s.Failed || s.Attempts != 1 || s.LastErr == nil || *s.LastErr != "bitrix is down" {
		t.Fatalf("state = %+v", s)
	}
	if s.RunIn <= 0 || s.RunIn > 3*time.Second {
		t.Fatalf("next run in %v, want ~2s", s.RunIn)
	}
	if runOnce(t, q) {
		t.Fatal("a job waiting out its backoff ran")
	}
}

func TestGivesUpAfterMaxAttempts(t *testing.T) {
	env, q, kind := setup(t)
	q.Handle(kind, func(context.Context, json.RawMessage) error { return errors.New("nope") })
	if err := q.Enqueue(context.Background(), kind, nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		env.Exec(t, `update app.jobs set run_at = now() where kind = $1`, kind)
		runOnce(t, q)
	}
	if s := read(t, env, kind); !s.Failed || s.Attempts != 8 {
		t.Fatalf("state = %+v, want failed after 8 attempts", s)
	}
}

// A kind with its own Retry is tried as often as it says, waits no longer than MaxWait, and tells someone before it is
// marked failed: again if that didn't work.
func TestOwnRetryAndGiveUp(t *testing.T) {
	env, q, kind := setup(t)
	var told []string
	tellErr := errors.New("database is down")
	q.HandleWithRetry(kind, func(context.Context, json.RawMessage) error { return errors.New("mail is down") },
		jobs.Retry{Attempts: 12, MaxWait: time.Minute, GiveUp: func(_ context.Context, p json.RawMessage, cause error) error {
			told = append(told, string(p)+" "+cause.Error())
			return tellErr
		}})
	if err := q.Enqueue(context.Background(), kind, 7); err != nil {
		t.Fatal(err)
	}
	again := func() state {
		env.Exec(t, `update app.jobs set run_at = now() where kind = $1`, kind)
		runOnce(t, q)
		return read(t, env, kind)
	}
	for i := 1; i < 12; i++ {
		if s := again(); s.Failed || s.RunIn > time.Minute || (i > 6 && s.RunIn < 50*time.Second) {
			t.Fatalf("try %d: state = %+v, want another try within a minute", i, s)
		}
	}
	if len(told) != 0 {
		t.Fatalf("told too early: %v", told)
	}
	if s := again(); s.Failed || len(told) != 1 || told[0] != "7 mail is down" || s.RunIn > time.Minute {
		t.Fatalf("state = %+v, told %v: want it kept until someone is told", s, told)
	}
	tellErr = nil
	if s := again(); !s.Failed || len(told) != 2 {
		t.Fatalf("state = %+v, told %v, want failed", s, told)
	}
}

func TestPanicIsAFailedAttempt(t *testing.T) {
	env, q, kind := setup(t)
	q.Handle(kind, func(context.Context, json.RawMessage) error { panic("boom") })
	if err := q.Enqueue(context.Background(), kind, nil); err != nil {
		t.Fatal(err)
	}
	runOnce(t, q)
	if s := read(t, env, kind); s.Done || s.LastErr == nil || *s.LastErr != "panic: boom" {
		t.Fatalf("state = %+v", s)
	}
}

func TestUnknownKindIsRetried(t *testing.T) {
	env, q, kind := setup(t)
	if err := q.Enqueue(context.Background(), kind, nil); err != nil {
		t.Fatal(err)
	}
	runOnce(t, q)
	if s := read(t, env, kind); s.Done || s.Failed || s.Attempts != 1 {
		t.Fatalf("state = %+v", s)
	}
}

// While a handler runs the job is leased: another worker doesn't pick it up, and no transaction is held open.
func TestClaimedJobIsLeased(t *testing.T) {
	env, q, kind := setup(t)
	other := jobs.New(env.Pool)
	release := make(chan struct{})
	started := make(chan struct{})
	q.Handle(kind, func(context.Context, json.RawMessage) error {
		close(started)
		<-release
		return nil
	})
	other.Handle(kind, func(context.Context, json.RawMessage) error { t.Error("a leased job ran twice"); return nil })
	if err := q.Enqueue(context.Background(), kind, nil); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if worked, err := q.RunOnce(context.Background()); !worked || err != nil {
			t.Errorf("RunOnce = %v, %v", worked, err)
		}
	}()
	select {
	case <-started:
	case <-done:
		t.Fatal("the job never started")
	case <-time.After(10 * time.Second):
		t.Fatal("the job never started")
	}

	if runOnce(t, other) {
		t.Fatal("a second worker picked up a running job")
	}
	var open int
	if err := env.Pool.QueryRow(context.Background(), `select count(*) from pg_stat_activity
		where datname = current_database() and state = 'idle in transaction'`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatalf("%d transactions held open while the handler runs", open)
	}
	close(release)
	<-done
	if s := read(t, env, kind); !s.Done {
		t.Fatalf("state = %+v", s)
	}
}

// A worker that died mid-run leaves its lease; once it ends the job runs again, and one that keeps killing its
// worker is failed without running.
func TestExpiredLeaseRunsAgainAndCrashLoopsFail(t *testing.T) {
	env, q, kind := setup(t)
	runs := 0
	q.Handle(kind, func(context.Context, json.RawMessage) error { runs++; return nil })
	if err := q.Enqueue(context.Background(), kind, nil); err != nil {
		t.Fatal(err)
	}
	// Claimed 3 times by workers that died: still under the cap, so it runs.
	env.Exec(t, `update app.jobs set attempts = 3, run_at = now() where kind = $1`, kind)
	runOnce(t, q)
	if s := read(t, env, kind); !s.Done || runs != 1 {
		t.Fatalf("state = %+v, runs %d", s, runs)
	}

	_, q2, kind2 := setup(t)
	q2.Handle(kind2, func(context.Context, json.RawMessage) error { t.Error("a crash-looping job ran"); return nil })
	if err := q2.Enqueue(context.Background(), kind2, nil); err != nil {
		t.Fatal(err)
	}
	env.Exec(t, `update app.jobs set attempts = 11 where kind = $1`, kind2)
	runOnce(t, q2)
	if s := read(t, env, kind2); !s.Failed {
		t.Fatalf("state = %+v, want failed", s)
	}
}

func TestOCRAndGeneralWorkersClaimOnlyTheirOwnJobs(t *testing.T) {
	env, general, kind := setup(t)
	ctx := t.Context()
	general.Handle(kind, func(context.Context, json.RawMessage) error { return nil })
	scans := 0
	ocr := jobs.NewOCR(env.Pool, func(context.Context, json.RawMessage) error { scans++; return nil })
	if err := general.Enqueue(ctx, jobs.KindDocumentOCR, "doc"); err != nil {
		t.Fatal(err)
	}
	if runOnce(t, general) {
		t.Fatal("general worker claimed OCR")
	}
	if err := general.Enqueue(ctx, kind, "mail"); err != nil {
		t.Fatal(err)
	}
	if !runOnce(t, general) || !read(t, env, kind).Done {
		t.Fatal("OCR blocked general queue")
	}
	if err := general.Enqueue(ctx, kind, "next"); err != nil {
		t.Fatal(err)
	}
	if !runOnce(t, ocr) || scans != 1 || runOnce(t, ocr) {
		t.Fatal("unexpected OCR claim")
	}
	if !runOnce(t, general) {
		t.Fatal("general job lost")
	}
}

// The weekly cleanup deletes only jobs that finished long ago: a waiting job (an account deletion waits 30 days) and
// a failed one stay.
func TestCleanUpKeepsUnfinishedJobs(t *testing.T) {
	env, q, kind := setup(t)
	env.Exec(t, `insert into app.jobs (kind, payload, run_at, done_at, failed_at, created_at) values
		($1, '"old"', now(), now() - interval '8 days', null, now() - interval '40 days'),
		($1, '"recent"', now(), now() - interval '6 days', null, now() - interval '40 days'),
		($1, '"waiting"', now() + interval '10 days', null, null, now() - interval '40 days'),
		($1, '"failed"', now(), null, now() - interval '40 days', now() - interval '40 days')`, kind)
	if _, err := q.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := env.Pool.QueryRow(t.Context(), `select string_agg(payload #>> '{}', ',' order by id) from app.jobs where kind = $1`, kind).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "recent,waiting,failed" {
		t.Fatalf("left: %s", left)
	}
}
