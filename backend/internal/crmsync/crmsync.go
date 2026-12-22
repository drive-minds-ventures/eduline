// Package crmsync keeps our own copy of the Bitrix24 CRM (app.crm_records, app.crm_reference), and answers the
// dashboard's reads from it (serve.go). Three things keep the copy current, each catching what the one before can miss:
//
//   - events: Bitrix24's outbound webhook names a changed record and we read that record again (events.go);
//   - every 15 minutes: ask for the records updated since the last check;
//   - every night: compare the id and update time of every record, which also finds deleted ones. The first
//     import is the same comparison against an empty copy.
//
// Customer Center deals (calls and chats: four of five deals) are left out. A contact is copied when a deal or item we
// copy points to it, so people who only called or wrote are left out too.
//
// Off unless CRM_MIRROR=1: the copy holds every real student.
package crmsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/sealbox"
)

const (
	deal    = 2
	contact = 3

	// KindRun is the scheduled check; KindPending reads the records events named; KindComment finds a comment's record.
	KindRun     = "crm.sync"
	KindPending = "crm.sync.pending"
	KindComment = "crm.sync.comment"

	every = 15 * time.Minute
	// overlap: look this far behind the last check, for clock differences and changes saved while we were asking.
	overlap = 10 * time.Minute
	// budget keeps one run inside the job queue's two-minute limit; a longer import goes on in the next run.
	budget = 70 * time.Second
	// nightHour (UTC) is 04:00 in Ulaanbaatar and 05:00 in Seoul: nobody works then.
	nightHour = 20

	pageSize = 50  // Bitrix24's list page
	readSize = 500 // whole records per request (about 3 MB for deals; the client reads at most 20 MB)
)

var types = crm.MirrorTypes

type Sync struct {
	d  *deps.Deps
	on bool

	mu      sync.Mutex
	own     map[[2]int64]bool    // records changed in the dashboard and not read again yet (type, id)
	noScope map[string]time.Time // methods the webhook may not use, until when we don't ask again

	secrets *sealbox.Box // seals the Never fields we keep for contracts (nil: they're dropped)
}

func New(d *deps.Deps) *Sync {
	box, err := crm.SecretsBox(d.Config.CRMTokenKey)
	if err != nil {
		slog.Warn("crmsync: register and passport numbers aren't kept", "err", err)
	}
	return &Sync{d: d, on: d.Config.CRMMirror && d.Bitrix.Configured(), own: map[[2]int64]bool{}, noScope: map[string]time.Time{}, secrets: box}
}

// RegisterJobs starts the schedule: each run books the next one.
func (s *Sync) RegisterJobs(q *jobs.Queue) {
	handle := func(kind string, h jobs.Handler) {
		q.Handle(kind, func(ctx context.Context, payload json.RawMessage) error {
			if !s.on {
				return nil // a job left from when the copy was on
			}
			return h(ctx, payload)
		})
	}
	handle(KindRun, func(ctx context.Context, _ json.RawMessage) error {
		done, err := s.Run(ctx, budget)
		if err != nil {
			// Kept in app.crm_sync_state for Admin → Health. The next run tries again, so the queue doesn't have to.
			slog.ErrorContext(ctx, "crmsync: run", "err", err)
		}
		if bErr := BackfillFacets(ctx, s.d.DB); bErr != nil {
			slog.WarnContext(ctx, "crmsync: backfill facets", "err", bErr)
		}
		wait := every
		if !done && err == nil {
			wait = 0
		}
		return s.schedule(context.WithoutCancel(ctx), KindRun, wait)
	})
	handle(KindPending, func(ctx context.Context, _ json.RawMessage) error { return s.pending(ctx) })
	handle(KindComment, s.comment)
	q.Handle(KindSend, s.sendDue) // also when the copy was switched off since: what people saved still goes out
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.resumeSending(ctx); err != nil {
		slog.Error("crmsync: unsent changes not scheduled", "err", err)
	}
	if !s.on {
		return
	}
	if err := s.schedule(ctx, KindRun, 0); err != nil {
		slog.Error("crmsync: not scheduled", "err", err)
	}
}

// schedule adds the job unless one is already waiting (a running one doesn't count).
func (s *Sync) schedule(ctx context.Context, kind string, wait time.Duration) error {
	_, err := s.d.DB.Exec(ctx, `insert into app.jobs (kind, payload, run_at)
		select $1, '{}', now() + make_interval(secs => $2)
		where not exists (select 1 from app.jobs where kind = $1 and attempts = 0 and done_at is null and failed_at is null)`,
		kind, wait.Seconds())
	return err
}

type state struct{ checked, full time.Time } // zero = never

// Run brings the copy up to date. done is false when it ran out of time and should go on at once.
func (s *Sync) Run(ctx context.Context, budget time.Duration) (done bool, err error) {
	start := time.Now()
	deadline := start.Add(budget)
	states, err := s.states(ctx)
	if err != nil {
		return false, err
	}
	errs := []error{s.pending(ctx)}
	if time.Since(states[0].checked) > time.Hour {
		errs = append(errs, s.record(ctx, 0, s.reference(ctx, start)))
	}
	var recent []int
	for _, et := range types {
		if states[et].full.Before(lastNight(start)) {
			ok, err := s.full(ctx, et, states[et], deadline)
			errs = append(errs, s.record(ctx, et, err))
			if err == nil && !ok {
				return false, errors.Join(errs...)
			}
			continue
		}
		recent = append(recent, et)
	}
	errs = append(errs, s.changed(ctx, recent, states))
	if states[contact].full.IsZero() {
		return true, errors.Join(errs...) // the contacts' first import reads their numbers itself
	}
	errs = append(errs, s.backfillSecrets(ctx, deadline))
	return true, errors.Join(errs...)
}

// lastNight is the most recent nightHour before now.
func lastNight(now time.Time) time.Time {
	u := now.UTC()
	t := time.Date(u.Year(), u.Month(), u.Day(), nightHour, 0, 0, 0, time.UTC)
	if t.After(u) {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func (s *Sync) states(ctx context.Context) (map[int]state, error) {
	rows, err := s.d.DB.Query(ctx, `select entity_type_id, coalesce(checked_at, '0001-01-01Z'), coalesce(full_at, '0001-01-01Z') from app.crm_sync_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]state{}
	for rows.Next() {
		var et int
		var st state
		if err := rows.Scan(&et, &st.checked, &st.full); err != nil {
			return nil, err
		}
		out[et] = st
	}
	return out, rows.Err()
}

// record keeps a type's last error for Admin → Health, or clears it. It returns err, named.
func (s *Sync) record(ctx context.Context, et int, err error) error {
	var msg *string
	if err != nil {
		err = fmt.Errorf("type %d: %w", et, err)
		m := err.Error()
		msg = &m
	}
	_, dbErr := s.d.DB.Exec(context.WithoutCancel(ctx), `insert into app.crm_sync_state (entity_type_id, error) values ($1, $2)
		on conflict (entity_type_id) do update set error = excluded.error`, et, msg)
	return errors.Join(err, dbErr)
}

func (s *Sync) setChecked(ctx context.Context, et int, at time.Time) error {
	_, err := s.d.DB.Exec(ctx, `insert into app.crm_sync_state (entity_type_id, checked_at) values ($1, $2)
		on conflict (entity_type_id) do update set checked_at = excluded.checked_at`, et, at)
	return err
}

// full compares every record of a type with our copy and reads the ones that differ. What it has read is saved as it
// goes, so a run that stops half-way only has the rest left.
func (s *Sync) full(ctx context.Context, et int, st state, deadline time.Time) (done bool, err error) {
	start := time.Now()
	live, err := s.list(ctx, et, nil)
	if err != nil {
		return false, err
	}
	ours, err := s.ours(ctx, et, nil)
	if err != nil {
		return false, err
	}
	var gone []int64
	for id := range ours {
		if _, ok := live[id]; !ok {
			gone = append(gone, id)
		}
	}
	// A webhook user that lost its rights sees an empty CRM. Don't take that for a mass deletion.
	if len(gone) > 100 && len(gone)*10 > len(ours) {
		return false, fmt.Errorf("%d of our %d records are missing from Bitrix24: not marking them deleted, check the webhook user's rights", len(gone), len(ours))
	}
	if et == contact {
		keepOurs(live, ours)
	}
	want := differing(live, ours)
	// The missing ones are read too: only a record Bitrix24 doesn't return by its own id counts as deleted.
	want = append(want, gone...)
	for part := range slices.Chunk(want, readSize) {
		if time.Now().After(deadline) {
			return false, nil
		}
		if err := s.read(ctx, et, part); err != nil {
			return false, err
		}
	}
	var differences *int // the first import differs from an empty copy: that says nothing
	if !st.full.IsZero() {
		n := len(want)
		differences = &n
	}
	_, err = s.d.DB.Exec(ctx, `insert into app.crm_sync_state (entity_type_id, checked_at, full_at, differences) values ($1, $2, $2, $3)
		on conflict (entity_type_id) do update set checked_at = excluded.checked_at, full_at = excluded.full_at, differences = excluded.differences`,
		et, start, differences)
	return err == nil, err
}

// changed reads the records updated since each type's last check: one request when little happened.
func (s *Sync) changed(ctx context.Context, ets []int, states map[int]state) error {
	if len(ets) == 0 {
		return nil
	}
	start := time.Now()
	filter := func(et int) map[string]any {
		return map[string]any{">updatedTime": states[et].checked.Add(-overlap).UTC().Format("2006-01-02T15:04:05-07:00")}
	}
	cmds := map[string]bitrix.Cmd{}
	for _, et := range ets {
		cmds[fmt.Sprintf("t%d", et)] = listCmd(et, filter(et), 0)
	}
	res, err := s.d.Bitrix.Batch(ctx, cmds)
	if err != nil {
		for _, et := range ets {
			err = errors.Join(err, s.record(ctx, et, err))
		}
		return err
	}
	var errs []error
	for _, et := range ets {
		errs = append(errs, s.record(ctx, et, func() error {
			key := fmt.Sprintf("t%d", et)
			live := map[int64]time.Time{}
			if err := addPage(res, key, live); err != nil {
				return err
			}
			if res.Totals[key] > pageSize {
				if live, err = s.list(ctx, et, filter(et)); err != nil {
					return err
				}
			}
			ids := make([]int64, 0, len(live))
			for id := range live {
				ids = append(ids, id)
			}
			ours, err := s.ours(ctx, et, ids)
			if err != nil {
				return err
			}
			if et == contact {
				keepOurs(live, ours)
			}
			for part := range slices.Chunk(differing(live, ours), readSize) {
				if err := s.read(ctx, et, part); err != nil {
					return err
				}
			}
			return s.setChecked(ctx, et, start)
		}()))
	}
	return errors.Join(errs...)
}

// keepOurs drops the contacts we don't copy: a new one only comes in with a record that points to it (readContacts).
func keepOurs(live, ours map[int64]time.Time) {
	maps.DeleteFunc(live, func(id int64, _ time.Time) bool { _, ok := ours[id]; return !ok })
}

// differing: the live records we don't have, or have another version of.
func differing(live, ours map[int64]time.Time) []int64 {
	var out []int64
	for id, at := range live {
		if have, ok := ours[id]; !ok || !have.Equal(at) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// ours: the update time of each record in our copy (nil ids = all), deleted ones left out, by Bitrix24's numbers:
// a record of ours under the number Bitrix24 gave it, and left out while Bitrix24 hasn't made it (ids.go).
func (s *Sync) ours(ctx context.Context, et int, ids []int64) (map[int64]time.Time, error) {
	// Two halves so each keeps its index: Bitrix24's own numbers on the primary key, ours through the map.
	rows, err := s.d.DB.Query(ctx, `select r.id, r.updated_at from app.crm_records r
		where r.entity_type_id = $1 and r.deleted_at is null and r.id < $3 and ($2::bigint[] is null or r.id = any($2))
		union all
		select m.bitrix_id, r.updated_at from app.crm_ids m
		join app.crm_records r on r.entity_type_id = m.entity_type_id and r.id = m.own_id
		where m.entity_type_id = $1 and r.deleted_at is null and m.bitrix_id is not null
			and ($2::bigint[] is null or m.bitrix_id = any($2))`, et, ids, ownFrom)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}
