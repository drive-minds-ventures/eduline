package kt

// KT plans (app.kt_plans): the KT agent's list of what KT sells through Eduline, and the plans students read.
// A plan is never deleted: a request keeps a snapshot of the plan as it was, and a plan no longer sold is
// switched off (or given an "until" date).

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var planKinds = []string{"sim", "esim", "rental", "purchase"}

type plan struct {
	ID                    string    `json:"id"`
	NameMn                string    `json:"nameMn"`
	NameOriginal          string    `json:"nameOriginal"`
	Kind                  string    `json:"kind"`
	MonthlyKRW            *int      `json:"monthlyKrw"`
	ConnectionFee         *float64  `json:"connectionFee"`
	ConnectionFeeCurrency string    `json:"connectionFeeCurrency"`
	IncludesMn            string    `json:"includesMn"`
	ContractMonths        *int      `json:"contractMonths"`
	DocsMn                string    `json:"docsMn"`
	StepsMn               string    `json:"stepsMn"`
	Active                bool      `json:"active"`
	AvailableUntil        *string   `json:"availableUntil"`
	Sort                  int       `json:"sort"`
	UpdatedBy             string    `json:"updatedBy,omitempty"`
	UpdatedAt             time.Time `json:"updatedAt"`
	// Deals: how many requests and numbers use it (staff only).
	Deals *int `json:"deals,omitempty"`
}

// planSnapshot is what a request keeps of its plan: the price the student saw when they asked.
type planSnapshot struct {
	ID                    string   `json:"id"`
	NameMn                string   `json:"nameMn"`
	NameOriginal          string   `json:"nameOriginal"`
	Kind                  string   `json:"kind"`
	MonthlyKRW            *int     `json:"monthlyKrw"`
	ConnectionFee         *float64 `json:"connectionFee"`
	ConnectionFeeCurrency string   `json:"connectionFeeCurrency"`
	ContractMonths        *int     `json:"contractMonths"`
	IncludesMn            string   `json:"includesMn"`
}

func (p plan) snapshot() planSnapshot {
	return planSnapshot{ID: p.ID, NameMn: p.NameMn, NameOriginal: p.NameOriginal, Kind: p.Kind, MonthlyKRW: p.MonthlyKRW,
		ConnectionFee: p.ConnectionFee, ConnectionFeeCurrency: p.ConnectionFeeCurrency, ContractMonths: p.ContractMonths,
		IncludesMn: p.IncludesMn}
}

const planSelect = `
	select p.id::text, p.name_mn, p.name_original, p.kind, p.monthly_krw, p.connection_fee::float8, p.connection_fee_currency,
	       p.includes_mn, p.contract_months, p.docs_mn, p.steps_mn, p.active, p.available_until, p.sort,
	       coalesce((select coalesce(nullif(sm.display_name, ''), split_part(coalesce(ac.email, ''), '@', 1))
	                 from app.accounts ac left join app.staff_members sm on sm.account_id = ac.id where ac.id = p.updated_by), ''),
	       p.updated_at
	from app.kt_plans p`

func scanPlan(row pgx.Row) (plan, error) {
	var p plan
	var until *time.Time
	err := row.Scan(&p.ID, &p.NameMn, &p.NameOriginal, &p.Kind, &p.MonthlyKRW, &p.ConnectionFee, &p.ConnectionFeeCurrency,
		&p.IncludesMn, &p.ContractMonths, &p.DocsMn, &p.StepsMn, &p.Active, &until, &p.Sort, &p.UpdatedBy, &p.UpdatedAt)
	p.AvailableUntil = dateStr(until)
	return p, err
}

// forSale: what students may pick today: switched on, and not past its "until" day (Seoul).
func (m *Module) forSale(p plan) bool {
	return p.Active && (p.AvailableUntil == nil || *p.AvailableUntil >= m.today().Format(time.DateOnly))
}

func (m *Module) plansForSale(ctx context.Context, q querier) ([]plan, error) {
	rows, err := q.Query(ctx, planSelect+` where p.active and (p.available_until is null or p.available_until >= $1)
		order by p.sort, p.name_mn`, m.today())
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (plan, error) { return scanPlan(r) })
	if list == nil {
		list = []plan{}
	}
	for i := range list {
		list[i].UpdatedBy = "" // students don't see who edited
	}
	return list, err
}

func (m *Module) loadPlan(ctx context.Context, q querier, id string) (plan, error) {
	if _, err := uuid.Parse(id); err != nil {
		return plan{}, httpx.ErrNotFound
	}
	p, err := scanPlan(q.QueryRow(ctx, planSelect+` where p.id = $1`, id))
	if db.IsNoRows(err) {
		return p, httpx.ErrNotFound
	}
	return p, err
}

/* ───────────── Staff ───────────── */

// GET /admin/v1/kt/plans — every plan, on and off, with how many deals use it.
func (m *Module) listPlans(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canSeeDeals() {
		return httpx.ErrForbidden
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select x.*, (select count(*)::int from app.kt_deals d where d.plan_id = x.id::uuid)
		from (`+planSelect+`) x order by x.active desc, x.sort, x.name_mn`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (plan, error) {
		var p plan
		var until *time.Time
		var n int
		err := r.Scan(&p.ID, &p.NameMn, &p.NameOriginal, &p.Kind, &p.MonthlyKRW, &p.ConnectionFee, &p.ConnectionFeeCurrency,
			&p.IncludesMn, &p.ContractMonths, &p.DocsMn, &p.StepsMn, &p.Active, &until, &p.Sort, &p.UpdatedBy, &p.UpdatedAt, &n)
		p.AvailableUntil, p.Deals = dateStr(until), &n
		return p, err
	})
	if err != nil {
		return err
	}
	if list == nil {
		list = []plan{}
	}
	return httpx.OK(w, map[string]any{"items": list})
}

// planInput is a plan as the KT agent writes it. In a PATCH, a field left out stays as it is.
type planInput struct {
	NameMn                *string      `json:"nameMn"`
	NameOriginal          *string      `json:"nameOriginal"`
	Kind                  *string      `json:"kind"`
	MonthlyKRW            opt[int]     `json:"monthlyKrw"`
	ConnectionFee         opt[float64] `json:"connectionFee"`
	ConnectionFeeCurrency *string      `json:"connectionFeeCurrency"`
	IncludesMn            *string      `json:"includesMn"`
	ContractMonths        opt[int]     `json:"contractMonths"`
	DocsMn                *string      `json:"docsMn"`
	StepsMn               *string      `json:"stepsMn"`
	Active                *bool        `json:"active"`
	AvailableUntil        opt[string]  `json:"availableUntil"`
	Sort                  *int         `json:"sort"`
}

// apply checks the input and writes it over p.
func (in planInput) apply(p *plan) error {
	text := func(v *string, dst *string, field string, max int, required bool) error {
		if v == nil {
			return nil
		}
		s := strings.TrimSpace(*v)
		if required && s == "" {
			return httpx.BadRequest(field + " is required")
		}
		if len([]rune(s)) > max {
			return httpx.BadRequest(field + " is too long")
		}
		*dst = s
		return nil
	}
	for _, f := range []struct {
		v        *string
		dst      *string
		name     string
		max      int
		required bool
	}{
		{in.NameMn, &p.NameMn, "nameMn", 120, true},
		{in.NameOriginal, &p.NameOriginal, "nameOriginal", 120, false},
		{in.IncludesMn, &p.IncludesMn, "includesMn", 2000, false},
		{in.DocsMn, &p.DocsMn, "docsMn", 2000, false},
		{in.StepsMn, &p.StepsMn, "stepsMn", 4000, false},
	} {
		if err := text(f.v, f.dst, f.name, f.max, f.required); err != nil {
			return err
		}
	}
	if in.Kind != nil {
		if !contains(planKinds, *in.Kind) {
			return httpx.BadRequest("kind must be sim, esim, rental or purchase")
		}
		p.Kind = *in.Kind
	}
	if in.MonthlyKRW.Set {
		if v := in.MonthlyKRW.V; v != nil && (*v < 0 || *v > 10_000_000) {
			return httpx.BadRequest("monthlyKrw must be 0 to 10,000,000 won")
		}
		p.MonthlyKRW = in.MonthlyKRW.V
	}
	if in.ConnectionFee.Set {
		if v := in.ConnectionFee.V; v != nil && (*v < 0 || *v > 100_000_000) {
			return httpx.BadRequest("connectionFee must be 0 to 100,000,000")
		}
		p.ConnectionFee = in.ConnectionFee.V
	}
	if in.ConnectionFeeCurrency != nil {
		if *in.ConnectionFeeCurrency != "KRW" && *in.ConnectionFeeCurrency != "MNT" {
			return httpx.BadRequest("connectionFeeCurrency must be KRW or MNT")
		}
		p.ConnectionFeeCurrency = *in.ConnectionFeeCurrency
	}
	if in.ContractMonths.Set {
		if v := in.ContractMonths.V; v != nil && (*v < 1 || *v > 60) {
			return httpx.BadRequest("contractMonths must be 1 to 60")
		}
		p.ContractMonths = in.ContractMonths.V
	}
	if in.Active != nil {
		p.Active = *in.Active
	}
	if in.AvailableUntil.Set {
		if v := in.AvailableUntil.V; v != nil && *v != "" {
			if _, err := time.Parse(time.DateOnly, *v); err != nil {
				return httpx.BadRequest("availableUntil must be YYYY-MM-DD")
			}
			p.AvailableUntil = v
		} else {
			p.AvailableUntil = nil
		}
	}
	if in.Sort != nil {
		if *in.Sort < -10_000 || *in.Sort > 10_000 {
			return httpx.BadRequest("sort must be -10,000 to 10,000")
		}
		p.Sort = *in.Sort
	}
	if p.NameMn == "" {
		return httpx.BadRequest("nameMn is required")
	}
	return nil
}

func (m *Module) savePlan(ctx context.Context, tx pgx.Tx, p plan, by string) (string, error) {
	args := []any{p.NameMn, p.NameOriginal, p.Kind, p.MonthlyKRW, p.ConnectionFee, p.ConnectionFeeCurrency, p.IncludesMn,
		p.ContractMonths, p.DocsMn, p.StepsMn, p.Active, p.AvailableUntil, p.Sort, by}
	if p.ID == "" {
		var id string
		err := tx.QueryRow(ctx, `
			insert into app.kt_plans (name_mn, name_original, kind, monthly_krw, connection_fee, connection_fee_currency,
			  includes_mn, contract_months, docs_mn, steps_mn, active, available_until, sort, updated_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::date, $13, $14) returning id::text`, args...).Scan(&id)
		return id, err
	}
	_, err := tx.Exec(ctx, `
		update app.kt_plans set name_mn = $1, name_original = $2, kind = $3, monthly_krw = $4, connection_fee = $5,
		  connection_fee_currency = $6, includes_mn = $7, contract_months = $8, docs_mn = $9, steps_mn = $10, active = $11,
		  available_until = $12::date, sort = $13, updated_by = $14
		where id = $15`, append(args, p.ID)...)
	return p.ID, err
}

// POST /admin/v1/kt/plans
func (m *Module) createPlan(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in planInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	p := plan{Kind: "sim", ConnectionFeeCurrency: "KRW", Active: true}
	if in.Kind == nil {
		return httpx.BadRequest("kind is required")
	}
	if err := in.apply(&p); err != nil {
		return err
	}
	ctx := r.Context()
	var id string
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) (err error) {
		if id, err = m.savePlan(ctx, tx, p, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.plan.create", id, in)
	})
	if err != nil {
		return err
	}
	p, err = m.loadPlan(ctx, m.d.DB, id)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, p)
}

// PATCH /admin/v1/kt/plans/{id} — requests already made keep the plan as it was when they were made.
func (m *Module) patchPlan(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var raw json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return err
	}
	var in planInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return httpx.BadRequest("bad plan")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := uuid.Parse(id); err != nil {
			return httpx.ErrNotFound
		}
		// Two edits at once: the second waits and applies its fields over the first, not over a stale copy.
		if _, err := tx.Exec(ctx, `select 1 from app.kt_plans where id = $1 for update`, id); err != nil {
			return err
		}
		p, err := m.loadPlan(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := in.apply(&p); err != nil {
			return err
		}
		if _, err := m.savePlan(ctx, tx, p, a.AccountID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.plan.edit", id, raw)
	})
	if err != nil {
		return err
	}
	p, err := m.loadPlan(ctx, m.d.DB, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, p)
}

// opt is a field that may be left out, sent as null (cleared) or sent with a value.
type opt[T any] struct {
	Set bool
	V   *T
}

func (o *opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.V = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.V = &v
	return nil
}

func (o opt[T]) MarshalJSON() ([]byte, error) { return json.Marshal(o.V) }
