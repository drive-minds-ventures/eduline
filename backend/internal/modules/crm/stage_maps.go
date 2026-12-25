package crm

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

// Settings → Stages: when the team replaces a stage in Bitrix24, an admin says here which one the app goes by now
// (app.stage_maps). Each change is in the activity log.

// The academy (3) has no consultation or contract stage of its own: its contract goes with the class.
var stageMapPipelines = []int{bitrix.PipelineLanguage, bitrix.PipelineDegreeMN, bitrix.PipelineDegreeKR}

// StageMapStage is one stage to pick from.
type StageMapStage struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Semantics string `json:"semantics"`
	Students  *int   `json:"students"` // app students whose deal is there now; null when our copy of the CRM is off
}

// StageMap is a pipeline's choices. …InUse is what the app goes by: another stage than the chosen one when that is gone
// from Bitrix24, "" when there is none.
type StageMap struct {
	CategoryID    int             `json:"categoryId"`
	Name          string          `json:"name"`
	Stages        []StageMapStage `json:"stages"`
	ConsultStage  string          `json:"consultStage"`
	ConsultInUse  string          `json:"consultInUse"`
	ContractStage string          `json:"contractStage"`
	ContractInUse string          `json:"contractInUse"`
	UpdatedBy     *string         `json:"updatedBy"` // null = never changed
	UpdatedAt     *time.Time      `json:"updatedAt"`
}

func (m *Module) stageMapOf(ctx context.Context, p *Portal, category int, students map[string]int) (*StageMap, error) {
	pipe := p.PipelineOf(2, category)
	if pipe == nil {
		return nil, nil
	}
	chosen, err := stagemap.Chosen(ctx, m.d.DB, category)
	if err != nil {
		return nil, err
	}
	exists := func(id string) bool { return pipe.stage(id) != nil }
	inUse := chosen.Existing(category, exists)
	out := &StageMap{
		CategoryID: category, Name: pipe.Name, Stages: []StageMapStage{},
		ConsultStage: chosen.Consult, ConsultInUse: inUse.Consult,
		ContractStage: chosen.Contract, ContractInUse: inUse.Contract,
	}
	for _, s := range pipe.Stages {
		x := StageMapStage{ID: s.ID, Name: s.Name, Semantics: s.Semantics}
		if students != nil {
			n := students[s.ID]
			x.Students = &n
		}
		out.Stages = append(out.Stages, x)
	}
	err = m.d.DB.QueryRow(ctx, `select updated_by, updated_at from app.stage_maps where category_id = $1`, category).Scan(&out.UpdatedBy, &out.UpdatedAt)
	if err != nil && !db.IsNoRows(err) {
		return nil, err
	}
	return out, nil
}

// studentsByStage counts the app's students by the stage their deal is at, so an admin sees whom a change touches.
func (m *Module) studentsByStage(ctx context.Context) (map[string]int, error) {
	if !m.copy.Holds(ctx, 2) {
		return nil, nil
	}
	rows, err := m.d.DB.Query(ctx, `select r.fields->>'stageId', count(*) from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		join app.crm_records r on r.entity_type_id = 2 and r.id = s.bitrix_deal_id and r.deleted_at is null
		where r.fields->>'stageId' is not null group by 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var stage string
		var n int
		if err := rows.Scan(&stage, &n); err != nil {
			return nil, err
		}
		out[stage] = n
	}
	return out, rows.Err()
}

// GET /admin/v1/crm/stage-maps
func (m *Module) stageMaps(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	students, err := m.studentsByStage(ctx)
	if err != nil {
		return err
	}
	p := m.portalNow(ctx, false).Portal
	out := []*StageMap{}
	for _, category := range stageMapPipelines {
		x, err := m.stageMapOf(ctx, p, category, students)
		if err != nil {
			return err
		}
		if x != nil {
			out = append(out, x)
		}
	}
	return httpx.OK(w, out)
}

type stageMapIn struct {
	ConsultStage  string `json:"consultStage"`
	ContractStage string `json:"contractStage"`
}

// check refuses a map the app couldn't go by: both stages are open ones of this pipeline, and the contract comes after
// the consultation.
func (in stageMapIn) check(pipe *Pipeline) error {
	bad := func(msg string) error { return httpx.NewError(http.StatusBadRequest, "bad_stage", msg) }
	open := func(id string) *Stage {
		if s := pipe.stage(id); s != nil && s.Semantics == "process" {
			return s
		}
		return nil
	}
	consult := open(in.ConsultStage)
	if consult == nil {
		return bad("consultStage is not an open stage of this pipeline")
	}
	contract := open(in.ContractStage)
	if contract == nil {
		return bad("contractStage is not an open stage of this pipeline")
	}
	if contract.Sort <= consult.Sort {
		return bad("contractStage must come after consultStage")
	}
	return nil
}

// PUT /admin/v1/crm/stage-maps/{categoryId}: every student of the pipeline sees the change on their next look.
func (m *Module) putStageMap(w http.ResponseWriter, r *http.Request) error {
	category, err := strconv.Atoi(chi.URLParam(r, "categoryId"))
	if err != nil || !slices.Contains(stageMapPipelines, category) {
		return httpx.ErrNotFound
	}
	var in stageMapIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	p := m.portalNow(ctx, false).Portal
	pipe := p.PipelineOf(2, category)
	if pipe == nil {
		return httpx.ErrNotFound
	}
	if err := in.check(pipe); err != nil {
		return err
	}
	after := stagemap.Map{Consult: in.ConsultStage, Contract: in.ContractStage}
	who := actualFrom(ctx)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('stage-map'), $1)`, category); err != nil {
			return err
		}
		before, err := stagemap.Chosen(ctx, tx, category)
		if err != nil {
			return err
		}
		if before == after {
			return nil
		}
		if _, err := tx.Exec(ctx, `insert into app.stage_maps (category_id, consult_stage, contract_stage, updated_by)
			values ($1, $2, $3, $4)
			on conflict (category_id) do update set consult_stage = excluded.consult_stage, contract_stage = excluded.contract_stage,
			  updated_by = excluded.updated_by, updated_at = now()`,
			category, after.Consult, after.Contract, who.Email); err != nil {
			return err
		}
		logged := func(x stagemap.Map) map[string]any {
			return map[string]any{"consultStage": x.Consult, "contractStage": x.Contract}
		}
		return audit.Log(ctx, tx, who.AccountID, "stage_map.change", "stage_map:"+strconv.Itoa(category),
			map[string]any{"before": logged(before), "after": logged(after)})
	})
	if err != nil {
		return err
	}
	students, err := m.studentsByStage(ctx)
	if err != nil {
		return err
	}
	out, err := m.stageMapOf(ctx, p, category, students)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}
