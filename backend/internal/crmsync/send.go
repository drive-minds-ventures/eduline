package crmsync

// Giving the changes saved here (save.go) to Bitrix24:
//
//   - one record's changes go one at a time, in the order they were made;
//   - Bitrix24 down, slow or busy: tried again for as long as it takes, at most 5 minutes apart;
//   - a stage change starts robots that e-mail students. If an earlier try may have arrived, Bitrix24 is asked where
//     the record is before the stage is sent again.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

const (
	// KindSend sends the changes that wait.
	KindSend = "crm.sync.send"

	// One run starts no new change after sendBudget, and one change takes at most sendTimeout: together less than the
	// job queue's two minutes.
	sendBudget  = 45 * time.Second
	sendTimeout = 60 * time.Second
)

// sendSoon makes the send job run after wait, or leaves it if it runs sooner. (A running one doesn't count: it may
// have looked already.)
func sendSoon(ctx context.Context, q execer, wait time.Duration) error {
	tag, err := q.Exec(ctx, `update app.jobs set run_at = least(run_at, now() + make_interval(secs => $2))
		where kind = $1 and attempts = 0 and done_at is null and failed_at is null`, KindSend, wait.Seconds())
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = q.Exec(ctx, `insert into app.jobs (kind, payload, run_at) values ($1, '{}', now() + make_interval(secs => $2))`, KindSend, wait.Seconds())
	return err
}

// resumeSending books the job when changes were left waiting by a stop or a crash.
func (s *Sync) resumeSending(ctx context.Context) error {
	var waiting bool
	if err := s.d.DB.QueryRow(ctx, `select exists (select 1 from app.crm_unsent where status = 'waiting')`).Scan(&waiting); err != nil || !waiting {
		return err
	}
	return sendSoon(ctx, s.d.DB, 0)
}

// sendDue is the job: every change that is due, then it books the next run.
func (s *Sync) sendDue(ctx context.Context, _ json.RawMessage) error {
	for start := time.Now(); time.Since(start) < sendBudget; {
		u, err := s.claim(ctx, 0, 0, 0)
		if err != nil {
			return err
		}
		if u == nil {
			break
		}
		if err := s.send(ctx, u); err != nil {
			slog.WarnContext(ctx, "crmsync: change not sent yet", "et", u.et, "id", u.item, "attempt", u.attempts, "err", err)
			break // the others would likely fail the same way; they are due at the next run
		}
	}
	ctx = context.WithoutCancel(ctx)
	var wait *float64
	if err := s.d.DB.QueryRow(ctx, `select extract(epoch from min(greatest(next_try, coalesce(claimed_until, next_try))) - now())::float8
		from app.crm_unsent where status = 'waiting'`).Scan(&wait); err != nil || wait == nil {
		return err
	}
	return sendSoon(ctx, s.d.DB, max(time.Second, time.Duration(*wait*float64(time.Second))))
}

type unsent struct {
	id, item  int64
	et        int
	fields    map[string]any
	comment   string
	before    string // stage
	account   string
	via       string
	action    string
	log       crm.LogData
	attempts  int // this one included
	createdAt time.Time
	// local: our number for the record, for our own tables (uploaded files), when item is Bitrix24's (outChange).
	local int64
	was   map[string]any // our copy's values when it was saved (conflicts.go)
	// theirs: fields someone changed in Bitrix24 meanwhile, with its values; deliver leaves them out.
	theirs map[string]any
}

// claim takes the oldest change that is due, unless an older one of the same record still waits. With et: the oldest
// of that record or student, due or not.
func (s *Sync) claim(ctx context.Context, et int, id, student int64) (*unsent, error) {
	var u unsent
	var log, fields, was []byte
	err := s.d.DB.QueryRow(ctx, `update app.crm_unsent set claimed_until = now() + interval '3 minutes', attempts = attempts + 1 where id = (
			select u.id from app.crm_unsent u where u.status = 'waiting' and coalesce(u.claimed_until, '-infinity') < now()
				and case when $1::int = 0 then u.next_try <= now() else (u.entity_type_id = $1 and u.item_id = $2) or u.contact_id = $3 end
				and not exists (select 1 from app.crm_unsent o where o.entity_type_id = u.entity_type_id and o.item_id = u.item_id
					and o.status = 'waiting' and o.id < u.id)
			order by u.next_try, u.id limit 1 for update skip locked)
		returning id, entity_type_id, item_id, fields, comment, coalesce(stage_before, ''), coalesce(account_id::text, ''), via, action, log, attempts, created_at, was`,
		et, id, student).Scan(&u.id, &u.et, &u.item, &fields, &u.comment, &u.before, &u.account, &u.via, &u.action, &log, &u.attempts, &u.createdAt, &was)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(log, &u.log); err != nil {
		return nil, err
	}
	u.fields = plain(json.RawMessage(fields))
	if len(was) > 0 {
		u.was = plain(json.RawMessage(was))
	}
	return &u, nil
}

// send gives one claimed change to Bitrix24. An error means it is tried again later; a refusal is not an error.
func (s *Sync) send(ctx context.Context, u *unsent) error {
	sendCtx, cancel := context.WithTimeout(bitrix.Once(ctx), sendTimeout)
	out, err := s.outChange(sendCtx, u) // our numbers as Bitrix24's
	var commentID int64
	var movedOn string
	var theirs map[string]any
	if err == nil {
		commentID, movedOn, err = s.deliver(sendCtx, out)
		theirs = out.theirs
	}
	cancel()
	// What happened is written down even when time ran out or the server stops.
	ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if reason := refusal(err); reason != "" {
		return s.keepRefused(ctx, u, u.fields, reason, nil)
	}
	if errors.Is(err, errNotMade) {
		// Not a failure: the change before it (the record's making) goes first. The others go on meanwhile. The longer
		// it has waited, the less often it looks (5 s to 5 min): that change may have been refused, and wait for staff.
		_, dbErr := s.d.DB.Exec(ctx, `update app.crm_unsent set claimed_until = null, attempts = attempts - 1,
			next_try = now() + least(interval '5 minutes', greatest(interval '5 seconds', (now() - created_at) / 10))
			where id = $1`, u.id)
		return dbErr
	}
	if err != nil {
		wait := min(5*time.Minute, time.Second<<min(u.attempts, 10))
		_, dbErr := s.d.DB.Exec(ctx, `update app.crm_unsent set claimed_until = null, next_try = now() + make_interval(secs => $2), error = $3 where id = $1`,
			u.id, wait.Seconds(), err.Error())
		return errors.Join(err, dbErr)
	}
	// A read already under way may have fetched the record from before: it mustn't put the old values back (read.go save).
	if _, err := s.d.DB.Exec(ctx, `update app.crm_records set sent_at = $3 where entity_type_id = $1 and id = $2`, u.et, u.item, time.Now()); err != nil {
		return err
	}
	if movedOn != "" || len(theirs) > 0 { // the other fields are in Bitrix24 now
		keep, reasons := map[string]any{}, []string{}
		if movedOn != "" {
			keep["stageId"], reasons = u.fields["stageId"], append(reasons, movedOn)
		}
		if len(theirs) > 0 {
			for k := range theirs {
				keep[k] = u.fields[k]
			}
			reasons = append(reasons, conflictReason(theirs))
		}
		return s.keepRefused(ctx, u, keep, strings.Join(reasons, " "), theirs)
	}
	err = pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from app.crm_unsent where id = $1`, u.id); err != nil || commentID == 0 {
			return err
		}
		// So the card doesn't lose the comment until the record is read again.
		_, err := tx.Exec(ctx, `update app.crm_records set comments = jsonb_build_array(jsonb_build_object('ID', $3::text, 'CREATED', $4::text, 'COMMENT', $5::text,
				'AUTHOR_ID', (select bitrix_user_id::text from app.staff_members where $6::text = 'person' and account_id::text = $7::text))) || comments
			where entity_type_id = $1 and id = $2`, u.et, u.item, fmt.Sprint(commentID), u.createdAt.UTC().Format(time.RFC3339), u.comment, u.via, u.account)
		return err
	})
	if err != nil {
		return err
	}
	s.readAgain(ctx, u)
	return nil
}

// readAgain asks for what robots did to the record, or for what Bitrix24 has instead of a refused change.
func (s *Sync) readAgain(ctx context.Context, u *unsent) {
	if !s.on {
		return
	}
	if err := s.mark(ctx, u.et, u.item, "sent"); err != nil {
		slog.WarnContext(ctx, "crmsync: sent change not marked", "et", u.et, "id", u.item, "err", err)
	}
}

// deliver makes the call. movedOn says why the stage wasn't changed when the record is no longer where it was.
func (s *Sync) deliver(ctx context.Context, u *unsent) (commentID int64, movedOn string, err error) {
	if !s.d.Bitrix.WriteEnabled() {
		return 0, "", errors.New("changes to Bitrix24 are switched off")
	}
	token := ""
	if u.via == "person" {
		token = crm.UserToken(ctx, s.d, u.account)
	}
	retry := u.attempts > 1 // an earlier try may have arrived although we saw no answer
	if u.comment != "" {
		if retry {
			if id, err := s.findComment(ctx, u); id != 0 || err != nil {
				return id, "", err
			}
		}
		err = s.d.Bitrix.CallAs(ctx, token, "crm.timeline.comment.add", map[string]any{
			"fields": map[string]any{"ENTITY_ID": u.item, "ENTITY_TYPE": crm.TimelineType(u.et), "COMMENT": u.comment}}, &commentID)
		return commentID, "", err
	}
	fields := maps.Clone(u.fields)
	if rows, ok := fields[crm.FieldProductRows]; ok {
		// A deal's product rows (only deals have them here: our contract fee) replace what it has, so sending them twice is harmless. Bitrix24
		// works out the amount from them: the amount kept with them is only for our copy until it reads the deal again.
		delete(fields, crm.FieldProductRows)
		delete(fields, "opportunity")
		if err := s.d.Bitrix.CallAs(ctx, token, "crm.item.productrow.set",
			map[string]any{"ownerType": "D", "ownerId": u.item, "productRows": rows}, nil); err != nil {
			return 0, "", err
		}
	}
	if v, ok := fields[crm.FieldNewItem]; ok {
		if spec, _ := v.(map[string]any); spec[selfKey] == true {
			return 0, "", s.makeOwn(ctx, token, u, spec, retry)
		}
		return 0, "", s.makeItem(ctx, token, u, v, retry)
	}
	if to, moves := fields["stageId"]; moves && retry {
		var got struct {
			Item struct {
				StageID string `json:"stageId"`
			} `json:"item"`
		}
		if err := s.d.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": u.et, "id": u.item}, &got); err != nil {
			return 0, "", err
		}
		if now := got.Item.StageID; now != u.before {
			delete(fields, "stageId")
			if now != to {
				movedOn = "The record is already at another stage in Bitrix24 (" + now + "). Check where it should be."
			}
		}
	}
	if len(fields) > 0 {
		// A retry may find its own earlier try there: that is the value we want, so it never looks changed.
		theirs, err := s.changedThere(ctx, u, fields)
		if err != nil {
			return 0, movedOn, err
		}
		for k := range theirs {
			delete(fields, k)
		}
		u.theirs = theirs
	}
	if len(fields) == 0 {
		return 0, movedOn, nil
	}
	if u.et == contact {
		return 0, movedOn, s.d.Bitrix.CallAs(ctx, token, "crm.contact.update", map[string]any{"id": u.item, "fields": fields}, nil)
	}
	// What must stay here is taken out of a change queued before it had to (crm/kept.go).
	if fields, err = crm.KeepHere(ctx, s.d, u.et, u.ours(), fields); err != nil || len(fields) == 0 {
		return 0, movedOn, err
	}
	// Files uploaded on the dashboard go as the files themselves; Bitrix24's answer says which id each got.
	send, err := crm.ResolveAppFiles(ctx, s.d, s.LiveReader(), u.et, u.ours(), fields)
	if err != nil {
		return 0, movedOn, err
	}
	var out struct {
		Item map[string]any `json:"item"`
	}
	if err := s.d.Bitrix.CallAs(ctx, token, "crm.item.update",
		map[string]any{"entityTypeId": u.et, "id": u.item, "fields": bitrix.OptionToBitrix24(u.et, send), "useOriginalUfNames": "Y"}, &out); err != nil {
		return 0, movedOn, err
	}
	crm.NoteFilesSent(ctx, s.d, u.et, u.ours(), fields, out.Item)
	return 0, movedOn, nil
}

// makeItem makes a new record kept with another's change (a deal's school item, crm.FieldNewItem). On a retry it first
// looks for one an earlier try made: same type, pipeline, contact and title, made since the change was saved.
func (s *Sync) makeItem(ctx context.Context, token string, u *unsent, v any, retry bool) error {
	spec, _ := v.(map[string]any)
	fields, _ := spec["fields"].(map[string]any)
	et := int(toInt(spec["entityTypeId"]))
	if et == 0 || fields == nil {
		return &bitrix.APIError{Method: "crm.item.add", Code: "BAD_CHANGE", Description: "The new item to make is incomplete."}
	}
	if retry {
		var found struct {
			Items []struct {
				ID        int64  `json:"id"`
				CreatedAt string `json:"createdTime"`
				ParentID2 any    `json:"parentId2"`
			} `json:"items"`
		}
		filter := map[string]any{"categoryId": fields["categoryId"], "contactId": fields["contactId"]}
		if v, ok := fields["title"]; ok { // an invoice has no title of ours: Bitrix24 numbers it
			filter["title"] = v
		}
		// The deal an invoice was made from is compared here: Bitrix24 may refuse parentId2 in a filter.
		err := s.d.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": et, "select": []string{"id", "createdTime", "parentId2"},
			"filter": filter}, &found)
		if err != nil {
			return err
		}
		for _, it := range found.Items {
			// Ours has the deal as parent, or none (a 1042 item's invoice): a deal's invoice made meanwhile is another.
			if parent := toInt(fields["parentId2"]); parent != toInt(it.ParentID2) {
				continue
			}
			if at, err := time.Parse(time.RFC3339, it.CreatedAt); err == nil && at.After(u.createdAt.Add(-time.Minute)) {
				if err := s.mapNew(ctx, et, spec, it.ID); err != nil {
					return err
				}
				if err := crm.CopyProductRows(ctx, s.d.Bitrix, token, spec, it.ID); err != nil {
					return err
				}
				return s.mark(ctx, et, it.ID, "sent")
			}
		}
	}
	var out struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := s.d.Bitrix.CallAs(ctx, token, "crm.item.add", map[string]any{"entityTypeId": et, "fields": bitrix.OptionToBitrix24(et, fields), "useOriginalUfNames": "Y"}, &out); err != nil {
		return err
	}
	if err := s.mapNew(ctx, et, spec, out.Item.ID); err != nil {
		return err
	}
	// A smart invoice gets the deal's product rows, as Bitrix24's "Create using source" does. If that fails the
	// invoice stays (a retry finds it and copies them then).
	if err := crm.CopyProductRows(ctx, s.d.Bitrix, token, spec, out.Item.ID); err != nil {
		return err
	}
	if out.Item.ID > 0 {
		// Into our copy at the next run, like any record a change touched.
		if err := s.mark(ctx, et, out.Item.ID, "sent"); err != nil {
			slog.WarnContext(ctx, "crmsync: new item not marked", "et", et, "id", out.Item.ID, "err", err)
		}
	}
	return nil
}

// mapNew notes Bitrix24's number for a new item that has our own (CRM_OWN_IDS).
func (s *Sync) mapNew(ctx context.Context, et int, spec map[string]any, bitrixID int64) error {
	own := toInt(spec[ownIDKey])
	if own == 0 || bitrixID == 0 {
		return nil
	}
	return s.mapMade(ctx, et, own, bitrixID)
}

// findComment is the id of this comment if an earlier try did arrive.
func (s *Sync) findComment(ctx context.Context, u *unsent) (int64, error) {
	var list []map[string]any
	if err := s.d.Bitrix.Call(ctx, "crm.timeline.comment.list", map[string]any{
		"filter": map[string]any{"ENTITY_ID": u.item, "ENTITY_TYPE": crm.TimelineType(u.et)},
		"select": []string{"ID", "CREATED", "COMMENT"}, "order": map[string]string{"CREATED": "DESC"}}, &list); err != nil {
		return 0, err
	}
	for _, c := range list {
		at, err := time.Parse(time.RFC3339, fmt.Sprint(c["CREATED"]))
		if err == nil && c["COMMENT"] == u.comment && at.After(u.createdAt.Add(-time.Minute)) { // a minute: the two clocks
			return toInt(c["ID"]), nil
		}
	}
	return 0, nil
}

// refusal is Bitrix24's reason when it won't take a change however often it is sent, or "".
func refusal(err error) string {
	var api *bitrix.APIError
	if !errors.As(err, &api) || api.Status >= 500 || api.Status == http.StatusTooManyRequests || api.Status == http.StatusUnauthorized ||
		api.Code == "" || // not Bitrix24's own answer: a proxy or a maintenance page
		slices.Contains([]string{"QUERY_LIMIT_EXCEEDED", "OPERATION_TIME_LIMIT", "OVERLOAD_LIMIT", "PAYMENT_REQUIRED",
			"expired_token", "invalid_token", "NO_AUTH_FOUND", "INVALID_CREDENTIALS"}, api.Code) {
		return ""
	}
	if api.Description != "" {
		return api.Description
	}
	return api.Code
}

// keepRefused keeps the refused fields for the person to decide about, and logs it.
// theirs: Bitrix24's values of fields changed there meanwhile (conflicts.go), nil for a refusal.
func (s *Sync) keepRefused(ctx context.Context, u *unsent, fields map[string]any, reason string, theirs map[string]any) error {
	var their any
	if len(theirs) > 0 {
		their = theirs
	}
	err := pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update app.crm_unsent set status = 'refused', error = $2, claimed_until = null, fields = $3, theirs = $4 where id = $1`,
			u.id, reason, fields, their); err != nil {
			return err
		}
		no := false
		u.log.OK, u.log.Error = &no, reason
		return audit.Log(ctx, tx, u.account, u.action, crm.RecordTarget(u.et, u.item), u.log)
	})
	if err != nil {
		return err
	}
	slog.WarnContext(ctx, "crmsync: Bitrix24 refused a change", "et", u.et, "id", u.item, "err", reason)
	s.readAgain(ctx, u)
	return nil
}

// ours: our number for the change's record.
func (u *unsent) ours() int64 {
	if u.local != 0 {
		return u.local
	}
	return u.item
}
