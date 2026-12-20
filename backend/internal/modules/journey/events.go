package journey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

/* ───────────── Bitrix events → cache + notifications ───────────── */

// StageChangedTitle is the push an app student gets when their deal moves to another stage.
const StageChangedTitle = "Таны өргөдлийн явц шинэчлэгдлээ"

// A deal with no saved stage yet (the first event after this shipped, or after the student linked) can't be
// compared with anything. It counts as a move only when Bitrix24's movedTime is near the event (freshMove) and
// clearly after the deal was created (createdGrace: a new deal that robots move on at once is not news).
const (
	freshMove    = 10 * time.Minute
	createdGrace = 2 * time.Minute
)

func (m *Module) onBitrixEvent(ctx context.Context, payload json.RawMessage) error {
	var ev bitrix.Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		return err
	}
	return m.OnBitrixEvent(ctx, ev)
}

// OnBitrixEvent handles one Bitrix24 outbound event: it drops cached reads of the record and tells the app
// students on a deal when the deal's stage really changed. The job queue runs it; tests call it directly.
func (m *Module) OnBitrixEvent(ctx context.Context, ev bitrix.Event) error {
	m.d.Bitrix.Invalidate(strconv.FormatInt(ev.ID, 10))

	switch ev.Event {
	case "ONCRMDEALUPDATE", "ONCRMDEALADD":
		return m.dealChanged(ctx, ev)
	case "ONCRMDEALDELETE":
		_, err := m.d.DB.Exec(ctx, `delete from app.bitrix_deal_stages where deal_id = $1`, ev.ID)
		return err
	case "ONCRMDYNAMICITEMUPDATE", "ONCRMDYNAMICITEMADD":
		// TODO(Bel): SPA items (1042/1046/1050) → per-school application status changes. Nothing is sent for them yet.
	}
	return nil
}

type linkedStudent struct {
	accountID string
	contactID *int64
	groupID   string
}

// dealChanged reads the deal now (not the event, which says nothing about what changed) and compares its stage
// with the last one saved. Duplicate and retried events find the same stage and send nothing; a read older than
// the saved one (events handled out of order) is dropped by movedTime.
func (m *Module) dealChanged(ctx context.Context, ev bitrix.Event) error {
	students, err := m.studentsOnDeal(ctx, ev.ID)
	if err != nil || len(students) == 0 {
		return err // most deals have no app student: no Bitrix24 call for them
	}

	var got struct {
		Item map[string]any `json:"item"`
	}
	err = m.d.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": ev.ID}, &got)
	if isNotFound(err) {
		_, err = m.d.DB.Exec(ctx, `delete from app.bitrix_deal_stages where deal_id = $1`, ev.ID)
		return err // deleted since the event
	}
	if err != nil {
		return err // Bitrix24 unreachable: the job retries
	}
	it := got.Item
	stage := str(it["stageId"])
	if stage == "" {
		slog.WarnContext(ctx, "journey: deal has no stage", "deal", ev.ID)
		return nil
	}
	moved, created := bxTime(it["movedTime"]), bxTime(it["createdTime"])
	evAt := eventTime(ev.TS)

	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// One event per deal at a time: the queue runs jobs side by side, and two events for one move must not
	// both see the old stage.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('bitrix-deal-stage'), hashtext($1))`,
		strconv.FormatInt(ev.ID, 10)); err != nil {
		return err
	}
	var savedStage string
	var savedMoved *time.Time
	err = tx.QueryRow(ctx, `select stage_id, moved_at from app.bitrix_deal_stages where deal_id = $1`, ev.ID).
		Scan(&savedStage, &savedMoved)
	first := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !first {
		return err
	}

	notify := false
	switch {
	case first:
		notify = ev.Event != "ONCRMDEALADD" && moved != nil && created != nil &&
			moved.Sub(*created) > createdGrace && evAt.Sub(*moved) <= freshMove
	case savedStage == stage:
		// Another field changed, or the same event came again. Keep the newer movedTime (it may have left and
		// come back between two reads: the student's stage is still the one they were told).
	case savedMoved != nil && moved != nil && moved.Before(*savedMoved):
		return nil // a read older than the saved one: keep the saved stage, say nothing
	default:
		notify = true
	}
	if _, err := tx.Exec(ctx, `
		insert into app.bitrix_deal_stages (deal_id, stage_id, moved_at) values ($1, $2, $3)
		on conflict (deal_id) do update set stage_id = excluded.stage_id,
		  moved_at = greatest(app.bitrix_deal_stages.moved_at, excluded.moved_at), updated_at = now()`,
		ev.ID, stage, moved); err != nil {
		return err
	}

	if notify {
		dealContact := num(it["contactId"])
		// Status() reads the deal again when the student opens the app: make sure it isn't a cached copy.
		m.d.Bitrix.Invalidate(strconv.FormatInt(ev.ID, 10))
		for _, s := range students {
			// Same rule as Status(): the deal must still belong to this student's contact.
			if s.contactID == nil || *s.contactID != dealContact {
				continue
			}
			// Skip study-abroad stage push for academy deals: the academy journey screen is Postgres-driven.
			if s.groupID == "academy" {
				continue
			}
			// In the same transaction as the saved stage: both happen, or neither and the retried job sends it.
			// (It also keeps this to one connection while the deal's lock is held.)
			data := map[string]any{"route": "/journey"}
			if s.groupID != "" {
				data["group"] = s.groupID
			}
			if err := m.notify.NotifyTx(ctx, tx, s.accountID, "bitrix", StageChangedTitle, "", data); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// studentsOnDeal: every active app student linked to the deal via an active student_programs row
// (falling back to app.students.bitrix_deal_id when no student_programs row holds that deal).
func (m *Module) studentsOnDeal(ctx context.Context, dealID int64) ([]linkedStudent, error) {
	rows, err := m.d.DB.Query(ctx, `
		select sp.student_id, s.bitrix_contact_id, sp.group_id
		from app.student_programs sp
		join app.students s on s.account_id = sp.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where sp.bitrix_deal_id = $1 and sp.status = 'active'
		union
		select s.account_id, s.bitrix_contact_id, coalesce(s.group_id, '')
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.bitrix_deal_id = $1
		  and not exists (select 1 from app.student_programs sp where sp.student_id = s.account_id and sp.bitrix_deal_id = $1)`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []linkedStudent
	for rows.Next() {
		var s linkedStudent
		if err := rows.Scan(&s.accountID, &s.contactID, &s.groupID); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func isNotFound(err error) bool {
	var apiErr *bitrix.APIError
	return errors.As(err, &apiErr) && (apiErr.Status == http.StatusNotFound || apiErr.Code == "NOT_FOUND")
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// num reads a Bitrix24 id that may come as a number or a string; 0 when missing.
func num(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	case json.Number:
		n, _ := x.Int64()
		return n
	}
	return 0
}

// bxTime parses Bitrix24's ISO 8601 times (2026-12-14T11:29:58+03:00); nil when missing or unreadable.
func bxTime(v any) *time.Time {
	s, _ := v.(string)
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

// eventTime is when Bitrix24 sent the event (ts, Unix seconds), or now when it didn't say.
func eventTime(ts string) time.Time {
	if n, err := strconv.ParseInt(ts, 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0)
	}
	return time.Now()
}

// rememberStage saves the stage a student was shown, if none is saved for the deal yet, so the next event has
// something to compare with. It never replaces a saved stage: events keep that one up to date. moved is the
// deal's MOVED_TIME: without it, a read taken just before a move but handled after this seed couldn't be told
// apart from a newer one, and would send a push and save the older stage.
func (m *Module) rememberStage(ctx context.Context, dealID int64, stage string, moved *time.Time) {
	if stage == "" || stage == "<nil>" {
		return
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.bitrix_deal_stages (deal_id, stage_id, moved_at) values ($1, $2, $3)
		on conflict (deal_id) do nothing`, dealID, stage, moved); err != nil {
		slog.WarnContext(ctx, "journey: stage not saved", "deal", dealID, "err", err)
	}
}
