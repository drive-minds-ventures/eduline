// Package jobs is a small Postgres-backed queue (app.jobs, FOR UPDATE SKIP LOCKED, leased claims).
// Delivery is at least once: handlers must be safe to run twice.
// Used for anything that must survive a crash or be retried: Bitrix events, Bitrix writes, push sends,
// account deletion. No Redis needed; move to River/Asynq only if volume demands it.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

// Kinds — one constant per job type, so grep finds producer and consumer.
const (
	KindDocumentOCR          = "document.ocr"
	KindBankFeeSync          = "finance.bank.sync"
	KindDemoFeeSync          = "finance.demo.sync"
	KindBitrixEvent          = "bitrix.event"  // payload: bitrix.Event
	KindBitrixLink           = "bitrix.link"   // payload: {"accountId": "..."}
	KindPushSend             = "push.send"     // payload: notifications.sendJob
	KindPushReceipts         = "push.receipts" // payload: notifications.receiptsJob
	KindChatNotify           = "chat.notify"   // payload: {"messageId": 1}
	KindChatAttachmentDelete = "chat.attachment.delete"
	KindTeamChatFileDelete   = "teamchat.file.delete" // payload: {"chatId": "...", "fileId": "..."}
	KindAccountDeletion      = "account.deletion"     // payload: {"accountId": "..."}
	KindContractFinalize     = "contract.finalize"    // payload: {"contractId": "..."}
	KindFilesObjectDelete    = "files.object.delete"  // payload: {"key": "files/..."}
)

// PushBatches ends a statement whose CTE n(id) holds new app.notifications rows: it queues their pushes, 100 to a
// job (Expo takes 100 messages per request), so a big announcement doesn't hold up the rest of the queue.
const PushBatches = `insert into app.jobs (kind, payload)
	select '` + KindPushSend + `', jsonb_build_object('notificationIds', jsonb_agg(id))
	from (select id, (row_number() over (order by id) - 1) / 100 as batch from n) x group by batch`

type Handler func(ctx context.Context, payload json.RawMessage) error

// Retry is how long a kind of job is tried, for one that must outlast more than the usual few minutes.
type Retry struct {
	Attempts int           // tries in all
	MaxWait  time.Duration // the wait between tries doubles from 2 seconds up to this
	// GiveUp runs once the last try has failed, before the job is marked failed: the place to tell a person. Like a
	// handler it may run twice. While it returns an error the job isn't failed: GiveUp runs again after MaxWait.
	GiveUp func(ctx context.Context, payload json.RawMessage, cause error) error
}

type Queue struct {
	ocrOnly        bool
	pool           *pgxpool.Pool
	mu             sync.RWMutex
	handlers       map[string]Handler
	retries        map[string]Retry // kinds with their own; every other kind: maxAttempts, no longest wait
	observeAttempt func(kind, outcome string)
}

func New(pool *pgxpool.Pool) *Queue {
	return &Queue{pool: pool, handlers: map[string]Handler{}, retries: map[string]Retry{}}
}

// NewOCR shares the durable job table but claims only document scans.
// General workers skip those rows before leasing or incrementing attempts.
func NewOCR(pool *pgxpool.Pool, scan Handler) *Queue {
	q := New(pool)
	q.ocrOnly = true
	q.Handle(KindDocumentOCR, scan)
	return q
}

// ObserveAttempts installs the metrics callback before workers start.
func (q *Queue) ObserveAttempts(observe func(kind, outcome string)) { q.observeAttempt = observe }

// Enqueue adds a job due now. "Now" is the database's clock (the column default), not this process's: the
// worker compares run_at with Postgres's now(), and the two clocks can disagree by more than the poll interval.
func (q *Queue) Enqueue(ctx context.Context, kind string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = q.pool.Exec(ctx, `insert into app.jobs (kind, payload) values ($1, $2)`, kind, b)
	return err
}

func (q *Queue) EnqueueAt(ctx context.Context, kind string, payload any, at time.Time) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = q.pool.Exec(ctx, `insert into app.jobs (kind, payload, run_at) values ($1, $2, $3)`, kind, b, at)
	return err
}

// EnqueueTx enqueues inside the caller's transaction (job exists only if the tx commits).
func EnqueueTx(ctx context.Context, tx pgx.Tx, kind string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into app.jobs (kind, payload) values ($1, $2)`, kind, b)
	return err
}

// EnqueueAtTx is EnqueueTx for a job due at a time.
func EnqueueAtTx(ctx context.Context, tx pgx.Tx, kind string, payload any, at time.Time) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into app.jobs (kind, payload, run_at) values ($1, $2, $3)`, kind, b, at)
	return err
}

func (q *Queue) Handle(kind string, h Handler) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.handlers[kind] = h
}

// HandleWithRetry is Handle for a kind that is retried in its own way.
func (q *Queue) HandleWithRetry(kind string, h Handler, r Retry) {
	q.Handle(kind, h)
	q.mu.Lock()
	defer q.mu.Unlock()
	q.retries[kind] = r
}

const (
	maxAttempts = 8
	// jobTimeout bounds one run of a handler.
	jobTimeout = 2 * time.Minute
	// lease: a claimed job is hidden from other workers this long. If the worker dies mid-run, the job comes back
	// when the lease ends. Longer than jobTimeout, so a live run always finishes (and records itself) first.
	lease = jobTimeout + time.Minute
	// A job whose worker keeps dying (a crash in the handler that recover can't catch, an OOM kill) would come back
	// forever; claimed this many times more than its tries allow, it is failed without running.
	extraClaims = 3
	// giveUpTimeout bounds Retry.GiveUp. With jobTimeout and the writing of the outcome it still fits in the lease.
	giveUpTimeout = 30 * time.Second
)

// Run polls until ctx is cancelled.
func (q *Queue) Run(ctx context.Context, concurrency int) {
	var wg sync.WaitGroup
	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				worked, err := q.RunOnce(ctx)
				if err != nil {
					slog.Error("jobs: poll", "err", err)
				}
				if !worked {
					select {
					case <-ctx.Done():
					case <-time.After(time.Second):
					}
				}
			}
		}()
	}
	wg.Wait()
}

// cleanupEvery is how often finished jobs are deleted, and how long each is kept.
const cleanupEvery = 7 * 24 * time.Hour

// RunCleanup deletes old finished jobs at start and then every week, until ctx is cancelled.
func (q *Queue) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(cleanupEvery)
	defer ticker.Stop()
	for {
		if n, err := q.CleanUp(ctx); err != nil {
			slog.ErrorContext(ctx, "jobs: cleanup", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "jobs: deleted old finished jobs", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// CleanUp deletes jobs that finished over a week ago. Waiting jobs stay, and so do failed ones: someone may still
// have to look at them.
func (q *Queue) CleanUp(ctx context.Context) (int64, error) {
	tag, err := q.pool.Exec(ctx, `delete from app.jobs where done_at < now() - make_interval(secs => $1)`, cleanupEvery.Seconds())
	return tag.RowsAffected(), err
}

// RunOnce claims the next due job, runs it and records the outcome. false: nothing was due. Tests call it to run
// the queue by hand.
//
// The claim is its own short transaction: no transaction or row lock is held while the handler runs (handlers
// call Bitrix24 and Expo, which can take a while). The flip side is at-least-once delivery: a worker that dies
// after the handler succeeded but before it recorded that leaves the job to run again once its lease ends.
// Handlers must be safe to repeat.
func (q *Queue) RunOnce(ctx context.Context) (bool, error) {
	var (
		id       int64
		kind     string
		payload  json.RawMessage
		attempts int
	)
	err := q.pool.QueryRow(ctx, `
		update app.jobs set run_at = now() + make_interval(secs => $1), attempts = attempts + 1
		where id = (
			select id from app.jobs
			where done_at is null and failed_at is null and run_at <= now()
			  and (kind = $2) = $3::boolean
			order by run_at limit 1 for update skip locked)
		returning id, kind, payload, attempts`, lease.Seconds(), KindDocumentOCR, q.ocrOnly).Scan(&id, &kind, &payload, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	q.mu.RLock()
	h, retry := q.handlers[kind], q.retries[kind]
	q.mu.RUnlock()
	if retry.Attempts == 0 {
		retry.Attempts = maxAttempts
	}

	var runErr error
	observedKind := "unknown"
	switch {
	case attempts > retry.Attempts+extraClaims:
		runErr = fmt.Errorf("claimed %d times without finishing: the worker keeps dying on it", attempts)
	default:
		if h == nil {
			runErr = fmt.Errorf("no handler for job kind %q", kind)
		} else {
			observedKind = kind
			jctx, cancel := context.WithTimeout(ctx, jobTimeout)
			runErr = safeRun(jctx, h, payload)
			cancel()
		}
	}

	giveUp := runErr != nil && attempts >= retry.Attempts
	if giveUp && retry.GiveUp != nil {
		gctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), giveUpTimeout)
		cause := runErr
		if err := safeRun(gctx, func(ctx context.Context, p json.RawMessage) error { return retry.GiveUp(ctx, p, cause) }, payload); err != nil {
			giveUp = false // nobody has been told yet
			runErr = fmt.Errorf("%w (giving up: %w)", runErr, err)
		}
		cancel()
	}

	// Record the outcome even when ctx was cancelled (shutdown) mid-run: otherwise the job waits out its lease.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	outcome := "succeeded"
	switch {
	case runErr == nil:
		_, err = q.pool.Exec(rctx, `update app.jobs set done_at = now() where id = $1`, id)
	case giveUp:
		outcome = "failed"
		slog.Error("jobs: giving up", "id", id, "kind", kind, "err", runErr)
		_, err = q.pool.Exec(rctx, `update app.jobs set failed_at = now(), last_error = $2 where id = $1`, id, runErr.Error())
	default:
		outcome = "retry_scheduled"
		backoff := math.Pow(2, float64(attempts)) // seconds
		if retry.MaxWait > 0 {
			backoff = min(backoff, retry.MaxWait.Seconds())
		}
		slog.Warn("jobs: retry", "id", id, "kind", kind, "attempt", attempts, "err", runErr)
		_, err = q.pool.Exec(rctx, `update app.jobs set last_error = $2, run_at = now() + make_interval(secs => $3) where id = $1`,
			id, runErr.Error(), backoff)
	}
	if err != nil {
		return true, err
	}
	if q.observeAttempt != nil {
		q.observeAttempt(observedKind, outcome)
	}
	if outcome == "failed" {
		telemetry.CaptureError(rctx, "Background job exhausted retries", observedKind)
	}
	return true, nil
}

func safeRun(ctx context.Context, h Handler, p json.RawMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return h(ctx, p)
}
