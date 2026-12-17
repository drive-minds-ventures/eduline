package crmsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

const commentEvent = "ONCRMTIMELINECOMMENT"

// OnEvent runs inside the webhook request, so it only notes what to read again. An event lost here is picked up by
// the 15-minute check.
func (s *Sync) OnEvent(ctx context.Context, ev bitrix.Event) {
	if !s.on {
		return
	}
	var err error
	if strings.HasPrefix(ev.Event, commentEvent) {
		err = s.d.Jobs.Enqueue(ctx, KindComment, ev)
	} else if et := ev.EntityType(); slices.Contains(types, et) {
		err = s.mark(ctx, et, ev.ID, ev.Event)
	}
	if err != nil {
		slog.ErrorContext(ctx, "crmsync: event not saved", "event", ev.Event, "id", ev.ID, "err", err)
	}
}

// mark asks for a record to be read again. Robots change one record many times in a row: waiting two seconds turns
// those into one read.
func (s *Sync) mark(ctx context.Context, et int, id int64, event string) error {
	if _, err := s.d.DB.Exec(ctx, `insert into app.crm_record_changes (entity_type_id, item_id, event, pending) values ($1, $2, $3, true)
		on conflict (entity_type_id, item_id) do update set event = excluded.event, pending = true, at = clock_timestamp()`, et, id, event); err != nil {
		return err
	}
	return s.schedule(ctx, KindPending, 2*time.Second)
}

// pending reads the marked records again.
func (s *Sync) pending(ctx context.Context) error {
	for {
		rows, err := s.d.DB.Query(ctx, `select entity_type_id, item_id, at from app.crm_record_changes where pending order by at limit $1`, readSize)
		if err != nil {
			return err
		}
		ids, ats := map[int][]int64{}, map[int][]time.Time{}
		n := 0
		for rows.Next() {
			var et int
			var id int64
			var at time.Time
			if err := rows.Scan(&et, &id, &at); err != nil {
				rows.Close()
				return err
			}
			ids[et], ats[et] = append(ids[et], id), append(ats[et], at)
			n++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for et := range ids {
			if err := s.readKnown(ctx, et, ids[et]); err != nil {
				return fmt.Errorf("pending, type %d: %w", et, err)
			}
			// Only if nothing changed it again while we were reading.
			if _, err := s.d.DB.Exec(ctx, `update app.crm_record_changes c set pending = false
				from unnest($2::bigint[], $3::timestamptz[]) as r (id, at)
				where c.entity_type_id = $1 and c.item_id = r.id and c.at = r.at`, et, ids[et], ats[et]); err != nil {
				return err
			}
		}
		if n < readSize {
			return nil
		}
	}
}

// readKnown is read, without the contacts we don't copy: most contact events are about people who only called or wrote.
func (s *Sync) readKnown(ctx context.Context, et int, ids []int64) error {
	if et == contact {
		ours, err := s.ours(ctx, contact, ids)
		if err != nil {
			return err
		}
		ids = slices.Collect(maps.Keys(ours))
	}
	return s.read(ctx, et, ids)
}

// comment finds the record a comment event is about (the event has only the comment's id) and marks it.
func (s *Sync) comment(ctx context.Context, payload json.RawMessage) error {
	var ev bitrix.Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		return err
	}
	var et int
	var id int64
	err := s.d.DB.QueryRow(ctx, `select entity_type_id, id from app.crm_records where comments @> jsonb_build_array(jsonb_build_object('ID', $1::text)) limit 1`,
		strconv.FormatInt(ev.ID, 10)).Scan(&et, &id)
	if err == nil {
		return s.mark(ctx, et, id, ev.Event)
	}
	if !db.IsNoRows(err) {
		return err
	}
	var c struct {
		EntityID   json.Number `json:"ENTITY_ID"`
		EntityType string      `json:"ENTITY_TYPE"`
	}
	if err := s.d.Bitrix.Call(ctx, "crm.timeline.comment.get", map[string]any{"id": ev.ID}, &c); err != nil {
		var api *bitrix.APIError
		if errors.As(err, &api) && (api.Status == http.StatusNotFound || api.Status == http.StatusBadRequest) {
			return nil // deleted since, and we never had it
		}
		return err
	}
	et = timelineEntity(c.EntityType)
	id, _ = c.EntityID.Int64()
	if id == 0 || et == contact || !slices.Contains(types, et) {
		return nil
	}
	return s.mark(ctx, et, id, ev.Event)
}
