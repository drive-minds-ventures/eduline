package crmsync

// Saving here first (CRM_SAVE_FIRST): a change goes into our copy and app.crm_unsent in one transaction, the person
// sees it at once, and a job (send.go) gives it to Bitrix24.
//
//   - Only the changed fields are sent, so a change made in Bitrix24 to another field stays. While a change waits,
//     save (read.go) puts it on top of whatever is read from Bitrix24: for the same field, ours wins.
//   - Bitrix24 refuses: the copy goes back to what Bitrix24 has, and the change stays in app.crm_unsent as refused
//     until someone sends it again or drops it (crm/unsent.go).

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// settleTimeout: how long an action that needs Bitrix24 up to date waits for the changes before it.
const settleTimeout = 25 * time.Second

var errNotSent = httpx.NewError(http.StatusServiceUnavailable, "bitrix_unavailable",
	"Earlier changes to this student haven't reached Bitrix24 yet. Try again in a moment.")

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// SavesFirst reports whether a change to this record is saved here first. stage: it moves the record.
func (s *Sync) SavesFirst(ctx context.Context, et int, id int64, stage bool) bool {
	mode := s.d.Config.CRMSaveFirst
	if mode == "" || !s.fresh(ctx)[et] {
		return false
	}
	s.readOwnWrites(ctx) // a save that went to Bitrix24 a moment ago: the change starts from it
	var test bool
	// A test student's smart-process items carry its contact (robots leave parentId2 empty), so a test deal with the
	// same contact makes them test items too. The test lab makes a new contact for each test student.
	err := s.d.DB.QueryRow(ctx, `select starts_with(coalesce(r.fields->>'title', ''), '[ТЕСТ]') or exists (select 1 from app.crm_records p
			where p.entity_type_id = 2 and p.deleted_at is null and starts_with(coalesce(p.fields->>'title', ''), '[ТЕСТ]')
			and (p.id = nullif(r.fields->>'parentId2', '')::bigint
				or (r.entity_type_id <> 2 and coalesce(r.fields->>'contactId', '') not in ('', '0') and p.fields->>'contactId' = r.fields->>'contactId')))
		from app.crm_records r where r.entity_type_id = $1 and r.id = $2 and r.deleted_at is null`, et, id).Scan(&test)
	if err != nil {
		if !db.IsNoRows(err) {
			slog.WarnContext(ctx, "crmsync: saving in Bitrix24 first", "et", et, "id", id, "err", err)
		}
		return false
	}
	return test || mode == "all" || (mode == "fields" && !stage)
}

// Holds reports whether changes to this entity type can be saved in our copy first, whatever CRM_SAVE_FIRST says: the
// moves our app does in place of Bitrix24's robots use it.
func (s *Sync) Holds(ctx context.Context, et int) bool { return s.fresh(ctx)[et] }

// Save keeps changes to one record and shows them in our copy; a job sends them. log writes the audit row in the same
// transaction. saved is false, and nothing happened, when the record isn't in our copy.
func (s *Sync) Save(ctx context.Context, changes []crm.Unsent, log func(pgx.Tx) error) (saved bool, err error) {
	if len(changes) == 0 {
		return true, nil
	}
	et, id := changes[0].EntityTypeID, changes[0].ItemID
	tx, err := s.d.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var stage *string
	var current map[string]any
	err = tx.QueryRow(ctx, `select fields->>'stageId', fields from app.crm_records
		where entity_type_id = $1 and id = $2 and deleted_at is null for update`, et, id).Scan(&stage, &current)
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if want := changes[0].IfStage; want != "" && (stage == nil || *stage != want) {
		return false, crm.ErrLeftStage
	}
	for _, c := range changes {
		fields, keys := map[string]any{}, []string{}
		for k, v := range c.Fields {
			fields[k], keys = v, append(keys, k)
		}
		if spec, ok := fields[newItemKey].(map[string]any); ok {
			if fields[newItemKey], err = s.ownNew(ctx, tx, c, spec); err != nil {
				return false, err
			}
		}
		// A newer value replaces a refused one: sending that again later mustn't bring it back.
		if _, err := tx.Exec(ctx, `update app.crm_unsent set fields = fields - $3::text[]
			where entity_type_id = $1 and item_id = $2 and status = 'refused'`, et, id, keys); err != nil {
			return false, err
		}
		was := wasValues(current, fields)
		if _, err := tx.Exec(ctx, `insert into app.crm_unsent (entity_type_id, item_id, contact_id, fields, comment, stage_before, account_id, via, action, log, was)
			values ($1, $2, nullif($3::bigint, 0), $4, $5, $6, nullif($7, '')::uuid, $8, $9, $10, $11)`,
			et, id, c.ContactID, fields, c.Comment, stage, c.AccountID, c.Via, c.Action, c.Log, was); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx, `delete from app.crm_unsent
		where entity_type_id = $1 and item_id = $2 and status = 'refused' and fields = '{}' and comment = ''`, et, id); err != nil {
		return false, err
	}
	if err := overlay(ctx, tx, et, []int64{id}); err != nil {
		return false, err
	}
	if err := projectNow(ctx, tx, et, id); err != nil {
		return false, err
	}
	if err := log(tx); err != nil {
		return false, err
	}
	if err := sendSoon(ctx, tx, 0); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// ownNew gives a new item our own number and puts it in our copy at once (CRM_OWN_IDS), so it can be opened before
// Bitrix24 has made it. The spec carries the number to makeItem, which maps Bitrix24's to it.
func (s *Sync) ownNew(ctx context.Context, tx pgx.Tx, c crm.Unsent, spec map[string]any) (map[string]any, error) {
	if toInt(spec[ownIDKey]) != 0 || !s.ownsNew(ctx, tx, c.ContactID) {
		return spec, nil
	}
	et := int(toInt(spec["entityTypeId"]))
	f, _ := spec["fields"].(map[string]any)
	if et == 0 || f == nil {
		return spec, nil
	}
	var id int64
	if err := tx.QueryRow(ctx, `select nextval('app.crm_own_id_seq')`).Scan(&id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into app.crm_ids (own_id, entity_type_id) values ($1, $2)`, id, et); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rec := cloneMap(f)
	rec["id"], rec["entityTypeId"], rec["createdTime"], rec["updatedTime"], rec["movedTime"] = id, et, now, now, now
	if _, err := tx.Exec(ctx, `insert into app.crm_records (entity_type_id, id, fields, comments, updated_at, synced_at)
		values ($1, $2, $3, '[]', now(), now())`, et, id, rec); err != nil {
		return nil, err
	}
	if err := projectNow(ctx, tx, et, id); err != nil {
		return nil, err
	}
	out := cloneMap(spec)
	out[ownIDKey] = id
	return out, nil
}

// ownsNew: a new record for this student gets our own number (CRM_OWN_IDS: all, or test students in test).
func (s *Sync) ownsNew(ctx context.Context, tx pgx.Tx, contactID int64) bool {
	switch s.d.Config.CRMOwnIDs {
	case "all":
		return true
	case "test":
		var yes bool
		err := tx.QueryRow(ctx, `select exists (select 1 from app.crm_records c, jsonb_array_elements(coalesce(c.fields->'EMAIL', '[]')) e
			where c.entity_type_id = 3 and c.id = $1 and lower(trim(e->>'VALUE')) like '%@example.com')`, contactID).Scan(&yes)
		return err == nil && yes
	}
	return false
}

// overlay puts the waiting changes of these records on top of our copy. A move also sets movedTime and
// previousStageId as Bitrix24 will, so a robot that sends a record back (ХУГАЦАА ЗАСВАРЛАХ) finds the stage staff took
// it from before Bitrix24 has answered.
func overlay(ctx context.Context, q execer, et int, ids []int64) error {
	_, err := q.Exec(ctx, `update app.crm_records r set fields = r.fields || w.fields from (
			select u.item_id, jsonb_object_agg(e.key, e.value order by u.id) as fields
			from app.crm_unsent u, jsonb_each(u.fields - array['productRows', 'newItem'] || case when u.fields ? 'stageId'
				then jsonb_strip_nulls(jsonb_build_object('movedTime', to_char(u.created_at at time zone 'utc', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
					'previousStageId', nullif(u.stage_before, u.fields->>'stageId'))) else '{}' end) e
			where u.entity_type_id = $1 and u.item_id = any($2) and u.status = 'waiting' group by u.item_id) w
		where r.entity_type_id = $1 and r.id = w.item_id`, et, ids)
	return err
}

// Resend makes a refused change wait again.
func (s *Sync) Resend(ctx context.Context, changeID int64) error {
	return pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		var et int
		var id int64
		// From where the record is now: the person looked at it and wants the change anyway.
		// was and theirs go: the person saw Bitrix24's value and keeps theirs over it.
		err := tx.QueryRow(ctx, `update app.crm_unsent u set status = 'waiting', error = '', attempts = 0, next_try = now(), created_at = now(),
				was = null, theirs = null,
				stage_before = (select fields->>'stageId' from app.crm_records r where r.entity_type_id = u.entity_type_id and r.id = u.item_id)
			where id = $1 and status = 'refused' returning entity_type_id, item_id`, changeID).Scan(&et, &id)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := overlay(ctx, tx, et, []int64{id}); err != nil {
			return err
		}
		if err := projectNow(ctx, tx, et, id); err != nil {
			return err
		}
		return sendSoon(ctx, tx, 0)
	})
}

// Settle sends every waiting change of this record and its student now, for an action that reads Bitrix24 itself. It
// fails when Bitrix24 can't be reached.
func (s *Sync) Settle(ctx context.Context, et int, id int64) error {
	student := int64(-1) // none
	err := s.d.DB.QueryRow(ctx, `select coalesce(nullif(fields->>'contactId', '')::bigint, -1) from app.crm_records
		where entity_type_id = $1 and id = $2`, et, id).Scan(&student)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if student == 0 {
		student = -1
	}
	for deadline := time.Now().Add(settleTimeout); time.Now().Before(deadline); {
		var waiting bool
		if err := s.d.DB.QueryRow(ctx, `select exists (select 1 from app.crm_unsent where status = 'waiting'
			and ((entity_type_id = $1 and item_id = $2) or contact_id = $3))`, et, id, student).Scan(&waiting); err != nil || !waiting {
			return err
		}
		u, err := s.claim(ctx, et, id, student)
		if err != nil {
			return err
		}
		if u != nil {
			if err := s.send(ctx, u); err != nil {
				slog.WarnContext(ctx, "crmsync: change not sent before an action", "et", u.et, "id", u.item, "err", err)
				return errNotSent
			}
			continue
		}
		select { // the job is sending it
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return errNotSent
}
