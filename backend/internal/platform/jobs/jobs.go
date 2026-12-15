// Package jobs is a small Postgres-backed queue (app.jobs, FOR UPDATE SKIP LOCKED).
// Used for anything that must survive a crash or be retried: Bitrix events, Bitrix writes, push sends,
// account deletion. No Redis needed; move to River/Asynq only if volume demands it.
package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kinds — one constant per job type, so grep finds producer and consumer.
const (
	KindBitrixEvent          = "bitrix.event"  // payload: bitrix.Event
	KindBitrixLink           = "bitrix.link"   // payload: {"accountId": "..."}
	KindPushSend             = "push.send"     // payload: notifications.sendJob
	KindPushReceipts         = "push.receipts" // payload: notifications.receiptsJob
	KindChatAttachmentDelete = "chat.attachment.delete"
	KindAccountDeletion      = "account.deletion" // payload: {"accountId": "..."}
)

type Handler func(ctx context.Context, payload json.RawMessage) error

type Queue struct {
	pool     *pgxpool.Pool
	mu       sync.RWMutex
	handlers map[string]Handler
}

func New(pool *pgxpool.Pool) *Queue { return &Queue{pool: pool, handlers: map[string]Handler{}} }

func (q *Queue) Enqueue(ctx context.Context, kind string, payload any) error {
	return q.EnqueueAt(ctx, kind, payload, time.Now())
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

func (q *Queue) Handle(kind string, h Handler) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.handlers[kind] = h
}

const maxAttempts = 8

// Run polls until ctx is cancelled.
func (q *Queue) Run(ctx context.Context, concurrency int) {
	var wg sync.WaitGroup
	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				worked, err := q.runOne(ctx)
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

func (q *Queue) runOne(ctx context.Context) (bool, error) {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var (
		id       int64
		kind     string
		payload  json.RawMessage
		attempts int
	)
	err = tx.QueryRow(ctx, `
		select id, kind, payload, attempts from app.jobs
		where done_at is null and failed_at is null and run_at <= now()
		order by run_at limit 1 for update skip locked`).Scan(&id, &kind, &payload, &attempts)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	q.mu.RLock()
	h := q.handlers[kind]
	q.mu.RUnlock()

	var runErr error
	if h == nil {
		runErr = fmt.Errorf("no handler for job kind %q", kind)
	} else {
		jctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		runErr = safeRun(jctx, h, payload)
		cancel()
	}

	attempts++
	switch {
	case runErr == nil:
		_, err = tx.Exec(ctx, `update app.jobs set done_at = now(), attempts = $2 where id = $1`, id, attempts)
	case attempts >= maxAttempts:
		slog.Error("jobs: giving up", "id", id, "kind", kind, "err", runErr)
		_, err = tx.Exec(ctx, `update app.jobs set failed_at = now(), attempts = $2, last_error = $3 where id = $1`,
			id, attempts, runErr.Error())
	default:
		backoff := time.Duration(math.Pow(2, float64(attempts))) * time.Second
		slog.Warn("jobs: retry", "id", id, "kind", kind, "attempt", attempts, "err", runErr)
		_, err = tx.Exec(ctx, `update app.jobs set attempts = $2, last_error = $3, run_at = now() + $4::interval where id = $1`,
			id, attempts, runErr.Error(), backoff.String())
	}
	if err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}

func safeRun(ctx context.Context, h Handler, p json.RawMessage) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return h(ctx, p)
}
