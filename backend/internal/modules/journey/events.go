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
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/alerts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

/* ───────────── Bitrix events → cache + notifications ───────────── */

// dealPush is what a student is told when their deal reaches a stage, and the screen it opens (a screen every
// supported app build knows).
type dealPush struct{ title, body, route string }

var (
	pushAdvice = dealPush{"Зөвлөгөө эхэллээ", "Зөвлөх тань тантай ажиллаж эхэллээ. Асуух зүйлээ чатаар бичээрэй.", "/chat"}
	pushSign   = dealPush{"Гэрээ бэлэн боллоо", "Гэрээгээ аппаас уншиж, гарын үсгээ зурна уу.", "/contract"}
	pushFee    = dealPush{"Гэрээний төлбөр төлөх", "Дүн, дансаа аппаас хараад төлбөрөө төлнө үү.", "/contract"}
	pushWon    = dealPush{SPAGoodNewsTitle, "Гэрээ тань баталгаажлаа. Дараагийн алхмаа Үйл явцаас хараарай.", "/journey"}
	pushClass  = dealPush{SPAGoodNewsTitle, "Сургалтын гэрээ тань баталгаажлаа. Хичээлийн хуваариа аппаас хараарай.", "/journey"}
)

// dealPushes: the deal stages a student hears about. Every other deal stage is staff's own sorting (new, "can be
// registered", call back later, moved to another programme, lost): the stage is saved, but nothing is sent. A stage
// added in Bitrix24 is silent until it is listed here, or picked as a consultation or contract stage in the dashboard.
var dealPushes = map[string]dealPush{
	// A consultant took the student on: the app now shows their name.
	"C5:UC_8O3XVR": pushAdvice, "C7:PREPARATION": pushAdvice, "C9:PREPARATION": pushAdvice,
	// The contract is open in the app.
	"C5:PREPARATION": pushSign, "C7:PREPAYMENT_INVOICE": pushSign, "C9:EXECUTING": pushSign,
	// The fee is due.
	"C3:UC_OQQN2T": pushFee, "C5:PREPAYMENT_INVOICE": pushFee, "C7:EXECUTING": pushFee, "C9:PREPAYMENT_INVOICE": pushFee,
	// Confirmed.
	"C3:WON": pushClass, "C5:WON": pushWon, "C7:WON": pushWon, "C9:WON": pushWon,
}

// After the contract, a move of one of the student's smart-process items says what happened (crm/spa_steps.go).
const (
	SPAGoodNewsTitle = "Баяр хүргэе! 🎉"
	SPAYourTurnTitle = "Танаас хүлээгдэж буй алхам"
	SPAMovedTitle    = "Элсэлтийн явц шинэчлэгдлээ"
)

// spaPush: the push for a smart-process stage. shown=false for stages the student doesn't see; quiet=true for the
// ones they see but aren't told about (crm.SPAStep.Quiet).
func spaPush(steps crm.Steps, stageID string) (title, body string, quiet, shown bool) {
	place, ok := steps.Of(stageID)
	if !ok {
		return "", "", false, false
	}
	switch {
	case place.News || place.Outcome == crm.OutcomeAccepted || place.Outcome == crm.OutcomeChosen || place.Outcome == crm.OutcomeDone:
		title = SPAGoodNewsTitle
	case place.WaitingOn == crm.WaitYou:
		title = SPAYourTurnTitle
	default:
		title = SPAMovedTitle
	}
	// shortcut: the push doesn't name the school (this module can't read school lists); add it if students ask.
	return title, place.Label, place.Quiet, true
}

// opensPhase: a record at this stage starts a later phase (visa, payment) with something for the student to do. A
// robot makes such a record when the phase before it ends, so being made is the news: there is no move to tell of.
func opensPhase(steps crm.Steps, stageID string) bool {
	place, ok := steps.Of(stageID)
	return ok && place.Milestone > 0 && place.Index == 0 && place.WaitingOn == crm.WaitYou
}

// saidAlready: the student heard this news at the stage before. Language students learn of the visa at 2.5 (the
// ticket), so ВИЗ ГАРСАН after it says nothing new.
func saidAlready(from, to string) bool {
	return from == "DT1042_21:UC_PPYECO" && to == "DT1042_21:SUCCESS"
}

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
		return m.itemChanged(ctx, ev, 2)
	case "ONCRMDEALDELETE":
		_, err := m.d.DB.Exec(ctx, `delete from app.bitrix_stages where entity_type_id = 2 and item_id = $1`, ev.ID)
		return err
	case "ONCRMDYNAMICITEMUPDATE", "ONCRMDYNAMICITEMADD":
		if crm.SPAProcessOf(ev.EntityTypeID) != nil {
			return m.itemChanged(ctx, ev, ev.EntityTypeID)
		}
	case "ONCRMDYNAMICITEMDELETE":
		_, err := m.d.DB.Exec(ctx, `delete from app.bitrix_stages where entity_type_id = $1 and item_id = $2`, ev.EntityTypeID, ev.ID)
		return err
	}
	return nil
}

type linkedStudent struct {
	accountID string
	contactID *int64
	groupID   string
}

// spaGroupOf maps a Bitrix smart-process entityTypeId to its Eduline program group.
func spaGroupOf(et int) string {
	switch et {
	case bitrix.SPALanguage:
		return "language"
	case bitrix.SPADegreeMN, bitrix.SPADegreeKR:
		return "higher"
	default:
		return ""
	}
}

// itemChanged reads the deal or smart-process item now (not the event, which says nothing about what changed) and
// compares its stage with the last one saved. Duplicate and retried events find the same stage and send nothing; a
// read older than the saved one (events handled out of order) is dropped by movedTime. A deal's students are the
// ones linked to it; a smart-process item's, the ones on its contact (items aren't linked to the deal).
func (m *Module) itemChanged(ctx context.Context, ev bitrix.Event, et int) error {
	var students []linkedStudent
	spaGroup := spaGroupOf(et)
	// Records made here first keep our own number, which is what students and to-dos carry (crmsync/ids.go).
	ownID, err := m.ownID(ctx, et, ev.ID)
	if err != nil {
		return err
	}
	if et == 2 {
		if students, err = m.studentsOnDeal(ctx, ownID); err != nil || len(students) == 0 {
			return err // most deals have no app student: no Bitrix24 call for them
		}
	}

	var got struct {
		Item map[string]any `json:"item"`
	}
	err = m.d.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": ev.ID}, &got)
	if isNotFound(err) {
		_, err = m.d.DB.Exec(ctx, `delete from app.bitrix_stages where entity_type_id = $1 and item_id = $2`, et, ev.ID)
		return err // deleted since the event
	}
	if err != nil {
		return err // Bitrix24 unreachable: the job retries
	}
	it := got.Item
	stage := str(it["stageId"])
	if stage == "" {
		slog.WarnContext(ctx, "journey: item has no stage", "entityTypeId", et, "id", ev.ID)
		return nil
	}
	deal, told := dealPushes[stage]
	if et == 2 && !told {
		// A stage that took the place of the consultation or contract one tells the student the same.
		as, err := stagemap.StandsFor(ctx, m.d.DB, stage)
		if err != nil {
			return err
		}
		deal, told = dealPushes[as]
	}
	title, body, route, quiet := deal.title, deal.body, deal.route, !told
	moved, created := bxTime(it["movedTime"]), bxTime(it["createdTime"])
	var steps crm.Steps
	talk := false
	if et != 2 {
		if steps, err = crm.StepsNow(ctx, m.d.DB); err != nil {
			return err
		}
		route = "/journey"
		var shown bool
		if title, body, quiet, shown = spaPush(steps, stage); !shown {
			return nil
		}
		// For every student, with the app or without: the to-do and the e-mail are theirs too.
		if _, err = m.talks.ResultStage(ctx, et, ownID, stage, moved); err != nil {
			return err
		}
		if talk = crm.NeedsTalk(stage); talk {
			title, body, route = crm.TalkTitle, crm.TalkBody, "/chat"
		}
	}
	itemContact, err := m.ownID(ctx, 3, num(it["contactId"]))
	if err != nil {
		return err
	}
	if et != 2 {
		if students, err = m.studentsOnContact(ctx, itemContact, spaGroup); err != nil || len(students) == 0 {
			return err
		}
	}
	evAt := eventTime(ev.TS)

	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// One event per item at a time: the queue runs jobs side by side, and two events for one move must not
	// both see the old stage.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('bitrix-deal-stage'), hashtext($1))`,
		fmt.Sprintf("%d:%d", et, ev.ID)); err != nil {
		return err
	}
	var savedStage string
	var savedMoved *time.Time
	err = tx.QueryRow(ctx, `select stage_id, moved_at from app.bitrix_stages where entity_type_id = $1 and item_id = $2`, et, ev.ID).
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
		if et != 2 && opensPhase(steps, stage) && created != nil && evAt.Sub(*created) <= freshMove {
			notify = true // whichever of its first events comes first
		}
	case savedStage == stage:
		// Another field changed, or the same event came again. Keep the newer movedTime (it may have left and
		// come back between two reads: the student's stage is still the one they were told).
	case savedMoved != nil && moved != nil && moved.Before(*savedMoved):
		return nil // a read older than the saved one: keep the saved stage, say nothing
	default:
		notify = !saidAlready(savedStage, stage)
	}
	if _, err := tx.Exec(ctx, `
		insert into app.bitrix_stages (entity_type_id, item_id, stage_id, moved_at) values ($1, $2, $3, $4)
		on conflict (entity_type_id, item_id) do update set stage_id = excluded.stage_id,
		  moved_at = greatest(app.bitrix_stages.moved_at, excluded.moved_at), updated_at = now()`,
		et, ev.ID, stage, moved); err != nil {
		return err
	}

	if et == 2 && moved != nil {
		if err := crm.CloseSignedTodos(ctx, tx, ownID, stage, *moved, "bitrix24"); err != nil {
			return err
		}
	}

	// An amount or visa decision may arrive after the stage change.
	if m.d.Config.BitrixDemo && m.d.Config.QPay.Mode == "mock" || m.d.Config.QPay.Mode == "bank" {
		kind := jobs.KindDemoFeeSync
		if m.d.Config.QPay.Mode == "bank" {
			kind = jobs.KindBankFeeSync
		}
		for _, s := range students {
			if s.contactID != nil && *s.contactID == itemContact {
				if err := jobs.EnqueueTx(ctx, tx, kind, s.accountID); err != nil {
					return err
				}
			}
		}
	}
	// A quiet stage is saved above like any other, so the next move is compared with where the item really is.
	if notify && !quiet {
		// The app reads the item again when the student opens it: make sure it isn't a cached copy.
		m.d.Bitrix.Invalidate(strconv.FormatInt(ev.ID, 10))
		for _, s := range students {
			// Same rule as Status(): the record must still belong to this student's contact.
			if s.contactID == nil || *s.contactID != itemContact {
				continue
			}
			// In the same transaction as the saved stage: both happen, or neither and the retried job sends it.
			// (It also keeps this to one connection while the item's lock is held.)
			data := map[string]any{"route": route}
			if s.groupID != "" {
				data["group"] = s.groupID
			}
			meta := alerts.Meta{About: &alerts.Record{ET: et, ID: ev.ID, Stage: stage}}
			if talk {
				meta.Kind = alerts.Consultant
				// Two schools' answers on one day are one talk.
				var told bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from app.notifications where account_id = $1 and title = $2
					and read_at is null and created_at > now() - interval '1 day')`, s.accountID, title).Scan(&told); err != nil {
					return err
				}
				if told {
					continue
				}
			}
			if err := m.notify.NotifyTx(ctx, tx, s.accountID, "bitrix", title, body, alerts.With(data, meta)); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// ownID: our number for a record Bitrix24 knows as id, or id itself for one that has no number of ours.
func (m *Module) ownID(ctx context.Context, et int, id int64) (int64, error) {
	var own int64
	err := m.d.DB.QueryRow(ctx, `select own_id from app.crm_ids where entity_type_id = $1 and bitrix_id = $2`, et, id).Scan(&own)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, nil
	}
	return own, err
}

// studentsOnDeal: every active app student linked to the deal via an active student_programs row
// (falling back to app.students.bitrix_deal_id when no student_programs row holds that deal).
func (m *Module) studentsOnDeal(ctx context.Context, dealID int64) ([]linkedStudent, error) {
	return m.students(ctx, `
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
}

// studentsOnContact: every active app student enrolled in spaGroup linked to the contact.
func (m *Module) studentsOnContact(ctx context.Context, contactID int64, spaGroup string) ([]linkedStudent, error) {
	if contactID == 0 || spaGroup == "" {
		return nil, nil
	}
	return m.students(ctx, `
		select sp.student_id, s.bitrix_contact_id, sp.group_id
		from app.student_programs sp
		join app.students s on s.account_id = sp.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.bitrix_contact_id = $1 and sp.group_id = $2 and sp.status = 'active'`, contactID, spaGroup)
}

func (m *Module) students(ctx context.Context, query string, args ...any) ([]linkedStudent, error) {
	rows, err := m.d.DB.Query(ctx, query, args...)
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
	if _, err := m.d.DB.Exec(ctx, `insert into app.bitrix_stages (entity_type_id, item_id, stage_id, moved_at) values (2, $1, $2, $3)
		on conflict (entity_type_id, item_id) do nothing`, dealID, stage, moved); err != nil {
		slog.WarnContext(ctx, "journey: stage not saved", "deal", dealID, "err", err)
	}
}
