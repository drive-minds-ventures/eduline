package crm

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Settings → Automation (dashboard admins): each pipeline's robots, which stages our app can run, the switch, and
// what the engine did or would do. And each person's to-dos from robots (their home page).

type automationStage struct {
	TemplateID int      `json:"templateId"`
	Stage      string   `json:"stage"`
	StageName  string   `json:"stageName"`
	RunsHere   bool     `json:"runsHere"`
	Stays      []string `json:"stays"`
}

type automationPipeline struct {
	Pipeline     string            `json:"pipeline"`
	Name         string            `json:"name"`
	EntityTypeID int               `json:"entityTypeId"`
	CategoryID   int               `json:"categoryId"`
	Mode         string            `json:"mode"`
	Since        *time.Time        `json:"since"`
	ChangedBy    string            `json:"changedBy"`
	Stages       []automationStage `json:"stages"`
	// LastWeek: steps done, previewed and failed in the last 7 days.
	LastWeek map[string]int `json:"lastWeek"`
}

func (m *Module) automation(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	type sw struct {
		mode, by string
		since    time.Time
	}
	switches := map[string]sw{}
	rows, err := m.d.DB.Query(ctx, `select pipeline, mode, since, changed_by from app.crm_rule_pipelines`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var s sw
		if err := rows.Scan(&k, &s.mode, &s.since, &s.by); err != nil {
			rows.Close()
			return err
		}
		switches[k] = s
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	counts := map[string]map[string]int{}
	rows, err = m.d.DB.Query(ctx, `select s.entity_type_id, s.template_id, coalesce(e.stage_id, ''), s.status, count(*)
		from app.crm_bizproc_steps s left join app.crm_rule_entries e on e.entry_id = s.entry_id
		where s.at > now() - interval '7 days' and s.status in ('done', 'would', 'failed')
		group by 1, 2, 3, 4`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var et, template, n int
		var stage, status string
		if err := rows.Scan(&et, &template, &stage, &status, &n); err != nil {
			rows.Close()
			return err
		}
		k := logPipeline(et, template, stepStage(et, template, stage))
		if counts[k] == nil {
			counts[k] = map[string]int{}
		}
		counts[k][status] += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	portal := m.portalNow(ctx, false).Portal
	row := func(key string) automationPipeline {
		ap := automationPipeline{Pipeline: key, Mode: "off", Stages: []automationStage{},
			LastWeek: map[string]int{"done": 0, "would": 0, "failed": 0}}
		if s, ok := switches[key]; ok {
			ap.Mode, ap.ChangedBy = s.mode, s.by
			ap.Since = &s.since
		}
		for k, v := range counts[key] {
			ap.LastWeek[k] = v
		}
		return ap
	}
	out := []automationPipeline{}
	for _, p := range bizprocPipelines() {
		ap := row(p.Pipeline)
		ap.Name, ap.EntityTypeID, ap.CategoryID = p.Name, p.EntityTypeID, p.CategoryID
		names := map[string]string{}
		if pl := portal.PipelineOf(p.EntityTypeID, p.CategoryID); pl != nil {
			ap.Name = pl.Name
			for _, s := range pl.Stages {
				names[s.ID] = s.Name
			}
		}
		for _, t := range p.Templates {
			st := automationStage{TemplateID: t.ID, Stage: t.Stage, StageName: names[t.Stage], RunsHere: len(t.Stays) == 0,
				Stays: t.Stays}
			if st.Stays == nil {
				st.Stays = []string{}
			}
			ap.Stages = append(ap.Stages, st)
		}
		out = append(out, ap)
	}
	out = append(out, changePipelines(row)...)
	return httpx.OK(w, map[string]any{"engine": m.d.Config.CRMRules, "pipelines": out})
}

type automationLogRow struct {
	At           time.Time  `json:"at"`
	EntityTypeID int        `json:"entityTypeId"`
	ItemID       int64      `json:"itemId"`
	Title        string     `json:"title"`
	Stage        string     `json:"stage"`
	TemplateID   int        `json:"templateId"`
	Step         string     `json:"step"`
	Status       string     `json:"status"`
	Note         string     `json:"note"`
	DueAt        *time.Time `json:"dueAt"`
}

// automationLog: the engine's last steps (actions and pauses), newest first.
func (m *Module) automationLog(w http.ResponseWriter, r *http.Request) error {
	pipeline := r.URL.Query().Get("pipeline")
	rows, err := m.d.DB.Query(r.Context(), `select s.at, s.entity_type_id, s.item_id, coalesce(c.fields->>'title', ''),
			coalesce(e.stage_id, ''), s.template_id, s.step, s.status, s.note, s.due_at
		from app.crm_bizproc_steps s
		left join app.crm_rule_entries e on e.entry_id = s.entry_id
		left join app.crm_records c on c.entity_type_id = s.entity_type_id and c.id = s.item_id
		where s.status <> 'entered'
		order by s.at desc limit 500`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (automationLogRow, error) {
		var x automationLogRow
		err := row.Scan(&x.At, &x.EntityTypeID, &x.ItemID, &x.Title, &x.Stage, &x.TemplateID, &x.Step, &x.Status, &x.Note, &x.DueAt)
		return x, err
	})
	if err != nil {
		return err
	}
	out := make([]automationLogRow, 0, len(list))
	for _, x := range list {
		x.Stage = stepStage(x.EntityTypeID, x.TemplateID, x.Stage)
		if pipeline == "" || logPipeline(x.EntityTypeID, x.TemplateID, x.Stage) == pipeline {
			out = append(out, x)
		}
		if len(out) == 100 {
			break
		}
	}
	return httpx.OK(w, out)
}

// switchAutomation sets a pipeline's switch: off, preview or on. Records already at a stage keep the robots they
// have; only those entering a stage from now on are the engine's.
func (m *Module) switchAutomation(w http.ResponseWriter, r *http.Request) error {
	key := chi.URLParam(r, "pipeline")
	known := changeFlowOf(key) != nil
	for _, p := range bizprocPipelines() {
		known = known || p.Pipeline == key
	}
	if !known {
		return httpx.ErrNotFound
	}
	var in struct {
		Mode string `json:"mode"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Mode != "off" && in.Mode != "preview" && in.Mode != "on" {
		return httpx.BadRequest("mode must be off, preview or on")
	}
	if in.Mode == "on" && m.d.Config.CRMRules != "all" {
		// With CRM_RULES off or test, an "on" pipeline would run for nobody (or test students only) while Bitrix24's
		// robots are being switched off: preview only until the engine runs for everyone.
		return httpx.NewError(http.StatusConflict, "engine_not_all", "Set CRM_RULES=all on the server before switching a pipeline on.")
	}
	if in.Mode == "on" && key == fmt.Sprintf("2-%d", bitrix.PipelineCustomerCenter) {
		// Our copy leaves Customer Center deals out (crmsync), so our robots would never see one, while Bitrix24's
		// would be switched off: every real inquiry would lose its robots. Preview is harmless and stays allowed.
		return httpx.NewError(http.StatusConflict, "not_copied",
			"Customer Center deals aren't in our copy of the CRM, so our robots can't run them: keep this pipeline's robots in Bitrix24.")
	}
	ctx := r.Context()
	who := actualFrom(ctx)
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		before := "off"
		if err := tx.QueryRow(ctx, `select mode from app.crm_rule_pipelines where pipeline = $1 for update`, key).Scan(&before); err != nil && !db.IsNoRows(err) {
			return err
		}
		if before == in.Mode {
			return nil
		}
		if _, err := tx.Exec(ctx, `insert into app.crm_rule_pipelines (pipeline, mode, since, changed_by) values ($1, $2, now(), $3)
			on conflict (pipeline) do update set mode = excluded.mode, since = now(), changed_by = excluded.changed_by`, key, in.Mode, who.Email); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, who.AccountID, "automation.switch", "automation:"+key,
			map[string]any{"before": before, "after": in.Mode}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"mode": in.Mode})
}

type staffTodo struct {
	ID           string     `json:"id"`
	EntityTypeID int        `json:"entityTypeId"`
	ItemID       int64      `json:"itemId"`
	Title        string     `json:"title"`
	Text         string     `json:"text"`
	DueAt        *time.Time `json:"dueAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// todos: what robots and the app asked of the person (as viewed: an admin viewing as someone sees theirs), open ones, soonest first.
// A meeting's to-do goes away once the meeting is over.
func (m *Module) todos(w http.ResponseWriter, r *http.Request) error {
	p := personaFrom(r.Context())
	out := []staffTodo{}
	if p.BitrixUserID == nil {
		return httpx.OK(w, out)
	}
	rows, err := m.d.DB.Query(r.Context(), `select id::text, entity_type_id, item_id, title, text, due_at, created_at from app.staff_todos t
		where bitrix_user_id = $1 and done_at is null
		and not (source like 'meeting:%' and exists (select 1 from app.calendar_events e where e.id::text = split_part(t.source, ':', 2) and e.ends_at < now()))
		order by coalesce(due_at, created_at), created_at limit 200`, *p.BitrixUserID)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (staffTodo, error) {
		var x staffTodo
		err := row.Scan(&x.ID, &x.EntityTypeID, &x.ItemID, &x.Title, &x.Text, &x.DueAt, &x.CreatedAt)
		return x, err
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, append(out, list...))
}

// todoDone ticks off one of the to-dos of the person shown.
func (m *Module) todoDone(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	ctx := r.Context()
	// The to-dos of the person shown (an admin viewing as someone ticks theirs), done by the one signed in.
	who, p := actualFrom(ctx), personaFrom(ctx)
	if p.BitrixUserID == nil {
		return httpx.ErrNotFound
	}
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var et int
		var item int64
		var source string
		err := tx.QueryRow(ctx, `update app.staff_todos set done_at = now(), done_by = $3
			where id::text = $1 and bitrix_user_id = $2 and done_at is null returning entity_type_id, item_id, source`, id, *p.BitrixUserID, who.Email).Scan(&et, &item, &source)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if et, id, ok := talkOf(source); ok { // ticked off: the student has been told (result_talks.go)
			if _, err := m.talked(ctx, tx, et, id, who); err != nil {
				return err
			}
		}
		if ownSource(source) { // the same to-do went to several managers: one of them is enough
			if err := todoDoneBySource(ctx, tx, source, who.Email); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, who.AccountID, "todo.done", "todo:"+id,
			map[string]any{"record": strconv.Itoa(et) + "/" + strconv.FormatInt(item, 10)})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
