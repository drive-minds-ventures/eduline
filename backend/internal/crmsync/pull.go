package crmsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// pullGap: a record pulled this recently isn't read again, so a double click costs Bitrix24 nothing.
const pullGap = 10 * time.Second

// Pull reads one student from Bitrix24 now, for the card's "Refresh from Bitrix24": the record, its contact, and
// every item and deal of that contact we copy (a student's deal and smart-process items share the contact). A
// Customer Center deal isn't copied, so it is only read for its contact. Off without CRM_MIRROR: pages read
// Bitrix24 already.
func (s *Sync) Pull(ctx context.Context, et int, id int64) error {
	if !s.on || id <= 0 {
		return nil
	}
	if at := s.SyncedAt(ctx, et, id); at != nil && time.Since(*at) < pullGap {
		return nil
	}
	var got struct {
		Item map[string]any `json:"item"`
	}
	contactID := id
	if et != contact {
		if err := s.d.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
			var apiErr *bitrix.APIError
			if !errors.As(err, &apiErr) || (apiErr.Status != http.StatusNotFound && apiErr.Code != "NOT_FOUND") {
				return err
			}
			return s.read(ctx, et, []int64{id}) // gone: read marks it deleted
		}
		contactID = toInt(got.Item["contactId"])
	}
	if contactID <= 0 {
		return s.read(ctx, et, []int64{id})
	}
	// Everything of this contact we copy, in one batch of id lists.
	cmds := map[string]bitrix.Cmd{}
	for _, t := range types {
		if t == contact {
			continue
		}
		cmds[fmt.Sprint(t)] = listCmd(t, map[string]any{"contactId": contactID}, 0)
	}
	res, err := s.d.Bitrix.Batch(ctx, cmds)
	if err != nil {
		return err
	}
	if err := s.read(ctx, contact, []int64{contactID}); err != nil {
		return err
	}
	for _, t := range types {
		if t == contact {
			continue
		}
		found := map[int64]time.Time{}
		if err := addPage(res, fmt.Sprint(t), found); err != nil {
			return fmt.Errorf("type %d: %w", t, err)
		}
		ids := slices.Sorted(func(yield func(int64) bool) {
			for k := range found {
				if !yield(k) {
					return
				}
			}
		})
		if t == et && !slices.Contains(ids, id) {
			ids = append(ids, id) // its contact changed: read it anyway
		}
		if len(ids) == 0 {
			continue
		}
		if err := s.read(ctx, t, ids[:min(len(ids), readSize)]); err != nil {
			return fmt.Errorf("type %d: %w", t, err)
		}
	}
	return nil
}

// SyncedAt: when our copy last read this record from Bitrix24, or nil if it isn't in our copy.
func (s *Sync) SyncedAt(ctx context.Context, et int, id int64) *time.Time {
	if !s.on {
		return nil
	}
	var at time.Time
	err := s.d.DB.QueryRow(ctx, `select synced_at from app.crm_records where entity_type_id = $1 and id = $2 and deleted_at is null`, et, id).Scan(&at)
	if err != nil {
		if !db.IsNoRows(err) {
			slog.WarnContext(ctx, "crmsync: synced at", "et", et, "id", id, "err", err)
		}
		return nil
	}
	return &at
}

// CopiedDeal is a deal from our copy, as crm.item.get names its fields, when the copy of deals is current and holds
// it (not a Customer Center deal). For the chat's "who owns this student" check.
func (s *Sync) CopiedDeal(ctx context.Context, id int64) (map[string]any, bool) {
	if !s.fresh(ctx)[deal] {
		return nil, false
	}
	s.readOwnWrites(ctx)
	var raw []byte
	err := s.d.DB.QueryRow(ctx, `select fields from app.crm_records where entity_type_id = 2 and id = $1 and deleted_at is null`, id).Scan(&raw)
	if err != nil {
		if !db.IsNoRows(err) {
			slog.WarnContext(ctx, "crmsync: copied deal", "id", id, "err", err)
		}
		return nil, false
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil, false
	}
	return out, true
}
