package crm

// A refused visa or a school's no is told by a person. The student's phone says only that their consultant would like
// to talk with them, the app keeps showing the application as under way, the e-mail about it waits, and the consultant
// gets a to-do to call or write first. Once they press "ярилцсан" the app shows what happened and the e-mail goes.
//
// app.result_talks has one row per record and refusal. A record refused before this began has none and shows as it is
// (app.since); one refused after it whose row isn't written yet is held back too.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

const talkTodo = "talk:"

// What the student hears and reads until then.
const (
	TalkTitle = "Зөвлөхтэйгөө яриарай"
	TalkBody  = "Зөвлөх тань тантай ярилцахыг хүсэж байна. Удахгүй холбогдоно, та чатаар түрүүлж бичиж болно."
	talkStep  = "Зөвлөх тань тантай ярилцана"
)

// shownAt: the refusals, and the step each still seems to be at while nobody has talked with the student.
var shownAt = map[string]string{
	"DT1042_19:UC_NNSZ2P": "DT1042_19:UC_T9JOE9",
	"DT1042_21:FAIL":      "DT1042_21:UC_DKSYXZ",
	"DT1046_25:FAIL":      "DT1046_25:UC_EP0QW9",
	"DT1046_31:FAIL":      "DT1046_31:UC_N7DNTQ",
	"DT1050_27:FAIL":      "DT1050_27:UC_658QFR",
}

// NeedsTalk: a person tells the student about this stage, not the app.
func NeedsTalk(stageID string) bool { return shownAt[stageID] != "" }

// held is the place the student sees meanwhile.
func held(stageID string) SPAPlace {
	p, _ := SPAStepOf(shownAt[stageID])
	p.SPAStep = us(talkStep)
	return p
}

func talkSource(et int, id int64) string { return fmt.Sprintf("%s%d:%d", talkTodo, et, id) }

// talksPending: of these records, the ones whose refusal the student hasn't been told of in person.
func (m *Module) talksPending(ctx context.Context, items []spaItem) (map[itemKey]bool, error) {
	out := map[itemKey]bool{}
	for _, it := range items {
		if !NeedsTalk(it.stage) {
			continue
		}
		var moved *time.Time
		if t, err := time.Parse(time.RFC3339, it.movedAt); err == nil {
			moved = &t
		}
		var wait bool
		if err := m.d.DB.QueryRow(ctx, `select coalesce(
			(select talked_at is null from app.result_talks where entity_type_id = $1 and item_id = $2 and stage_id = $3),
			$4::timestamptz >= (select at from app.since where name = 'result_talks'), false)`, it.et, it.id, it.stage, moved).Scan(&wait); err != nil {
			return nil, err
		}
		out[itemKey{it.et, it.id}] = wait
	}
	return out, nil
}

// ResultStage keeps app.result_talks and the consultant's to-do in step with a record's stage: a new refusal opens
// them, any other stage closes what was open. Safe to run on every event about the record. id is our own number.
// opened: this call opened it (the student is told once).
func (m *Module) ResultStage(ctx context.Context, et int, id int64, stageID string, moved *time.Time) (opened bool, err error) {
	if !NeedsTalk(stageID) {
		return false, pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `delete from app.result_talks where entity_type_id = $1 and item_id = $2`, et, id)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			return todoDoneBySource(ctx, tx, talkSource(et, id), "robot")
		})
	}
	var known, before bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.result_talks where entity_type_id = $1 and item_id = $2 and stage_id = $3),
		coalesce($4::timestamptz < (select at from app.since where name = 'result_talks'), false)`, et, id, stageID, moved).Scan(&known, &before); err != nil || known || before {
		return false, err
	}
	title, category, responsible := fmt.Sprintf("#%d", id), 0, int64(0)
	if it, _, err := m.pageItem(ctx, et, id); err != nil {
		logWarn(ctx, "crm: a refused record not read", err) // the to-do goes to whoever hears about a deal nobody is on
	} else {
		title, responsible = str(it["title"]), num(it["assignedById"])
		if deal := num(it["parentId2"]); deal > 0 {
			if _, ref, err := m.pageItem(ctx, 2, deal); err == nil {
				category = ref.CategoryID
			}
		}
	}
	if category == 0 {
		category = map[int]int{1042: bitrix.PipelineLanguage, 1046: bitrix.PipelineDegreeMN, 1050: bitrix.PipelineDegreeKR}[et]
	}
	who, err := m.todoFor(ctx, responsible, category)
	if err != nil {
		return false, err
	}
	what := "Сургуульд тэнцээгүй"
	if p, _ := SPAStepOf(stageID); p.Milestone > 0 {
		what = "Виз татгалзсан"
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into app.result_talks (entity_type_id, item_id, stage_id) values ($1, $2, $3) on conflict do nothing`, et, id, stageID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		opened = true
		_, err = tx.Exec(ctx, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source)
			select who, $2, $3, $4, $5, $6 from unnest($1::bigint[]) as who
			where not exists (select 1 from app.staff_todos where source = $6 and done_at is null)`, who, et, id, title,
			what+". Сурагч хариуг апп-аас хараагүй: эхлээд залгах эсвэл чатаар бичээд, дараа нь «Ярилцсан» дарна уу.", talkSource(et, id))
		return err
	})
	return opened, err
}

// ResultStage is what journey's Bitrix24 events call.
func (a *Activity) ResultStage(ctx context.Context, et int, id int64, stageID string, moved *time.Time) (bool, error) {
	return a.m.ResultStage(ctx, et, id, stageID, moved)
}

// holdResultEmail keeps a refusal's e-mail back until the consultant has talked with the student. held: it waits.
func (m *Module) holdResultEmail(ctx context.Context, j emailJob, stageID string) (held bool, err error) {
	if !NeedsTalk(stageID) {
		return false, nil
	}
	it, _, err := m.pageItem(ctx, j.ET, j.DealID)
	if err != nil {
		return false, err
	}
	if str(it["stageId"]) == stageID {
		var moved *time.Time
		if t, err := time.Parse(time.RFC3339, str(it["movedTime"])); err == nil {
			moved = &t
		}
		if _, err := m.ResultStage(ctx, j.ET, j.DealID, stageID, moved); err != nil {
			return false, err
		}
	}
	raw, err := json.Marshal([]emailJob{j})
	if err != nil {
		return false, err
	}
	tag, err := m.d.DB.Exec(ctx, `update app.result_talks set emails = case when emails @> $4::jsonb then emails else emails || $4::jsonb end
		where entity_type_id = $1 and item_id = $2 and stage_id = $3 and talked_at is null`, j.ET, j.DealID, stageID, raw)
	return err == nil && tag.RowsAffected() > 0, err
}

// talked writes down that the student has been told, closes the to-do and lets the e-mails go. false: nothing waited.
func (m *Module) talked(ctx context.Context, tx pgx.Tx, et int, id int64, a Actual) (bool, error) {
	rows, err := tx.Query(ctx, `with t as (select entity_type_id, item_id, stage_id, emails from app.result_talks
			where entity_type_id = $1 and item_id = $2 and talked_at is null for update)
		update app.result_talks r set talked_at = now(), talked_by = $3, emails = '[]' from t
		where r.entity_type_id = t.entity_type_id and r.item_id = t.item_id and r.stage_id = t.stage_id returning t.emails`, et, id, a.AccountID)
	if err != nil {
		return false, err
	}
	waiting, err := pgx.CollectRows(rows, pgx.RowTo[[]emailJob])
	if err != nil || len(waiting) == 0 {
		return false, err
	}
	for _, list := range waiting {
		for _, j := range list {
			if err := jobs.EnqueueTx(ctx, tx, KindCRMEmail, j); err != nil {
				return false, err
			}
		}
	}
	if err := todoDoneBySource(ctx, tx, talkSource(et, id), a.Email); err != nil {
		return false, err
	}
	return true, audit.Log(ctx, tx, a.AccountID, "result.talked", RecordTarget(et, id), LogData{})
}

// POST /admin/v1/crm/record/{et}/{id}/talked: the consultant has told the student.
func (m *Module) resultTalked(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	it, ref, err := m.pageItem(r.Context(), et, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(r.Context()), ref) {
		return errCantEdit
	}
	// The event that opens it may not have come yet: this very move was made a moment ago.
	if stage := str(it["stageId"]); NeedsTalk(stage) {
		var moved *time.Time
		if t, err := time.Parse(time.RFC3339, str(it["movedTime"])); err == nil {
			moved = &t
		}
		if _, err := m.ResultStage(r.Context(), et, id, stage, moved); err != nil {
			return err
		}
	}
	if err := pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		_, err := m.talked(r.Context(), tx, et, id, actualFrom(r.Context()))
		return err
	}); err != nil {
		return err
	}
	return m.record(w, r)
}

// resultWaits: the card asks the consultant to talk with the student first.
func (m *Module) resultWaits(ctx context.Context, et int, id int64, stageID, moved string) (bool, error) {
	if !NeedsTalk(stageID) {
		return false, nil
	}
	got, err := m.talksPending(ctx, []spaItem{{et: et, id: id, stage: stageID, movedAt: moved}})
	return got[itemKey{et, id}], err
}

// talkOf reads a "talk:<et>:<id>" to-do's record.
func talkOf(source string) (et int, id int64, ok bool) {
	rest, ok := strings.CutPrefix(source, talkTodo)
	if !ok {
		return 0, 0, false
	}
	_, err := fmt.Sscanf(rest, "%d:%d", &et, &id)
	return et, id, err == nil
}
