package finance

// People the company pays, their pay rules and bonus plans (new versions only, never edited), monthly quotas
// and hours. Only the accountants of a person's branch (and admins) change these; the director reads them.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Employee struct {
	ID           string    `json:"id"`
	AccountID    *string   `json:"accountId"`
	Name         string    `json:"name"`
	Branch       string    `json:"branch"`
	Position     string    `json:"position"`
	Teams        []string  `json:"teams"`
	BitrixUserID *int64    `json:"bitrixUserId"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"createdAt"`
	// The versions in force this month (for the list), nil when none is set yet.
	Rule *RuleVersion `json:"rule,omitempty"`
	Plan *PlanVersion `json:"plan,omitempty"`
}

type RuleVersion struct {
	ID             int64     `json:"id"`
	EffectiveMonth string    `json:"effectiveMonth"`
	Rule           PayRule   `json:"rule"`
	Note           string    `json:"note"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
}

type PlanVersion struct {
	ID             int64     `json:"id"`
	EffectiveMonth string    `json:"effectiveMonth"`
	Plan           BonusPlan `json:"plan"`
	Note           string    `json:"note"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
}

const employeeCols = `e.id::text, e.account_id::text, e.name, e.branch, e.position, e.teams, e.bitrix_user_id, e.active, e.created_at`

func scanEmployee(row pgx.Row) (Employee, error) {
	var e Employee
	err := row.Scan(&e.ID, &e.AccountID, &e.Name, &e.Branch, &e.Position, &e.Teams, &e.BitrixUserID, &e.Active, &e.CreatedAt)
	if e.Teams == nil {
		e.Teams = []string{}
	}
	return e, err
}

func (m *Module) employee(ctx context.Context, id string) (Employee, error) {
	e, err := scanEmployee(m.d.DB.QueryRow(ctx, `select `+employeeCols+` from app.fin_employees e where e.id::text = $1`, id))
	if db.IsNoRows(err) {
		return e, httpx.ErrNotFound
	}
	return e, err
}

// GET /finance/employees?branch=&month=: the people in the branches the caller sees, with the rule and plan of month.
func (m *Module) listEmployees(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	seen := a.seenBranches()
	if b := r.URL.Query().Get("branch"); b != "" {
		if !a.seesBranch(b) {
			return httpx.ErrForbidden
		}
		seen = []string{b}
	}
	if len(seen) == 0 {
		return httpx.ErrForbidden
	}
	month := firstOfThisMonth(m.now())
	if s := r.URL.Query().Get("month"); s != "" {
		var err error
		if month, err = parseMonth(s); err != nil {
			return err
		}
	}
	rows, err := m.d.DB.Query(r.Context(), `select `+employeeCols+` from app.fin_employees e where e.branch = any($1) order by e.active desc, e.name`, seen)
	if err != nil {
		return err
	}
	out := []Employee{}
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			rows.Close()
			return err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range out {
		if out[i].Rule, err = m.ruleAt(r.Context(), out[i].ID, month); err != nil {
			return err
		}
		if out[i].Plan, err = m.planAt(r.Context(), out[i].ID, month); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"employees": out, "month": monthKey(month)})
}

func firstOfThisMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

type employeeIn struct {
	AccountID    *string   `json:"accountId"`
	Name         *string   `json:"name"`
	Branch       *string   `json:"branch"`
	Position     *string   `json:"position"`
	Teams        *[]string `json:"teams"`
	BitrixUserID *int64    `json:"bitrixUserId"`
	Active       *bool     `json:"active"`
}

func cleanTeams(ts []string) []string {
	out := []string{}
	for _, t := range ts {
		t = strings.TrimSpace(t)
		if t != "" && len(t) <= 30 && !slices.Contains(out, t) && len(out) < 20 {
			out = append(out, t)
		}
	}
	return out
}

// POST /finance/employees
// errOwnRecord: nobody, an admin included, changes their own employee record, pay rule, bonus plan, quotas or hours,
// so a second person always sees a change to what someone is paid.
var errOwnRecord = httpx.NewError(http.StatusForbidden, "own_record", "Someone else has to change your own pay record.")

// ownRecord: the pay record is the person's own, by their account or by their Bitrix24 user (which is what
// credits contracts to it).
func ownRecord(a access, accountID *string, bitrixUserID *int64) bool {
	if accountID != nil && *accountID != "" && *accountID == a.AccountID {
		return true
	}
	return bitrixUserID != nil && a.BitrixUserID != nil && *bitrixUserID == *a.BitrixUserID
}

func sameID(a, b *int64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// checkBitrixFree refuses a Bitrix24 user that another pay record already has, since contracts are credited by it.
func (m *Module) checkBitrixFree(ctx context.Context, bitrixUserID *int64, employeeID string) error {
	if bitrixUserID == nil {
		return nil
	}
	var taken bool
	if err := m.d.DB.QueryRow(ctx, `select exists(select 1 from app.fin_employees where bitrix_user_id = $1 and id::text <> $2)`,
		*bitrixUserID, employeeID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return conflict("bitrix_user_taken", "Another pay record already has this Bitrix24 user.")
	}
	return nil
}

func (m *Module) createEmployee(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	var in employeeIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil || textIn(*in.Name, 120) == "" || in.Branch == nil {
		return httpx.BadRequest("name and branch are needed")
	}
	if err := validBranch(*in.Branch); err != nil {
		return err
	}
	if !a.keepsBooks(*in.Branch) {
		return httpx.ErrForbidden
	}
	if in.BitrixUserID != nil && *in.BitrixUserID == 0 {
		in.BitrixUserID = nil
	}
	if ownRecord(a, in.AccountID, in.BitrixUserID) {
		return errOwnRecord
	}
	if err := m.checkBitrixFree(r.Context(), in.BitrixUserID, ""); err != nil {
		return err
	}
	teams := []string{}
	if in.Teams != nil {
		teams = cleanTeams(*in.Teams)
	}
	var id string
	err := m.inTx(r.Context(), func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `
			insert into app.fin_employees (account_id, name, branch, position, teams, bitrix_user_id)
			values ($1::uuid, $2, $3, $4, $5, $6) returning id::text`,
			in.AccountID, textIn(*in.Name, 120), *in.Branch, textIn(deref(in.Position), 80), teams, in.BitrixUserID).Scan(&id)
		if err != nil {
			return uniqueErr(err)
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.employee.create", target("employee", id), in)
	})
	if err != nil {
		return err
	}
	e, err := m.employee(r.Context(), id)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, e)
}

// POST /finance/employees/import-staff {branch}: one employee for each active staff member who has none yet,
// with their name, teams and Bitrix24 user. Their branch is the one their teams are in.
func (m *Module) importStaff(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin && len(a.Accountant) == 0 {
		return httpx.ErrForbidden
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select s.account_id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), s.teams,
		       coalesce(s.bitrix_user_id, (select t.bitrix_user_id from app.crm_bitrix_tokens t where t.account_id = s.account_id))
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and a.deleted_at is null
		  and not exists (select 1 from app.fin_employees e where e.account_id = s.account_id)`)
	if err != nil {
		return err
	}
	type cand struct {
		id, name string
		teams    []string
		bitrix   *int64
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.name, &c.teams, &c.bitrix); err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	added := 0
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		for _, c := range cs {
			branch := "mn"
			for _, t := range c.teams {
				if BranchOfTeam(t) == "kr" {
					branch = "kr"
				}
			}
			if !a.keepsBooks(branch) {
				continue
			}
			bitrix := c.bitrix
			var taken bool
			if bitrix != nil {
				if err := tx.QueryRow(r.Context(), `select exists(select 1 from app.fin_employees where bitrix_user_id = $1)`, *bitrix).Scan(&taken); err != nil {
					return err
				}
				if taken {
					bitrix = nil
				}
			}
			if c.teams == nil {
				c.teams = []string{}
			}
			if _, err := tx.Exec(r.Context(), `insert into app.fin_employees (account_id, name, branch, teams, bitrix_user_id) values ($1, $2, $3, $4, $5)`,
				c.id, c.name, branch, c.teams, bitrix); err != nil {
				return err
			}
			added++
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.employee.import", "finance:employees", map[string]any{"added": added})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"added": added})
}

// PATCH /finance/employees/{id}
func (m *Module) patchEmployee(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	e, err := m.employee(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !a.keepsBooks(e.Branch) {
		return httpx.ErrForbidden
	}
	if ownRecord(a, e.AccountID, e.BitrixUserID) {
		return errOwnRecord
	}
	var in employeeIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Branch != nil {
		if err := validBranch(*in.Branch); err != nil {
			return err
		}
		if !a.keepsBooks(*in.Branch) {
			return httpx.ErrForbidden
		}
	}
	before := e
	if in.Name != nil && textIn(*in.Name, 120) != "" {
		e.Name = textIn(*in.Name, 120)
	}
	if in.Branch != nil {
		e.Branch = *in.Branch
	}
	if in.Position != nil {
		e.Position = textIn(*in.Position, 80)
	}
	if in.Teams != nil {
		e.Teams = cleanTeams(*in.Teams)
	}
	if in.BitrixUserID != nil {
		e.BitrixUserID = in.BitrixUserID
		if *in.BitrixUserID == 0 {
			e.BitrixUserID = nil
		}
	}
	if in.AccountID != nil {
		e.AccountID = in.AccountID
		if *in.AccountID == "" {
			e.AccountID = nil
		}
	}
	if in.Active != nil {
		e.Active = *in.Active
	}
	if ownRecord(a, e.AccountID, e.BitrixUserID) {
		return errOwnRecord
	}
	if !sameID(before.BitrixUserID, e.BitrixUserID) {
		if err := m.checkBitrixFree(r.Context(), e.BitrixUserID, e.ID); err != nil {
			return err
		}
	}
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `
			update app.fin_employees set name = $2, branch = $3, position = $4, teams = $5, bitrix_user_id = $6, account_id = $7::uuid, active = $8
			where id::text = $1`, e.ID, e.Name, e.Branch, e.Position, e.Teams, e.BitrixUserID, e.AccountID, e.Active); err != nil {
			return uniqueErr(err)
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.employee.update", target("employee", e.ID), map[string]any{"before": before, "after": e})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, e)
}

/* ───────────── Rule and plan versions ───────────── */

func (m *Module) ruleAt(ctx context.Context, employeeID string, month time.Time) (*RuleVersion, error) {
	var v RuleVersion
	var raw []byte
	var eff time.Time
	err := m.d.DB.QueryRow(ctx, `
		select id, effective_month, rule, note, coalesce(created_by::text, ''), created_at from app.fin_pay_rules
		where employee_id::text = $1 and effective_month <= $2 order by effective_month desc, id desc limit 1`, employeeID, month).
		Scan(&v.ID, &eff, &raw, &v.Note, &v.CreatedBy, &v.CreatedAt)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.EffectiveMonth = monthKey(eff)
	return &v, json.Unmarshal(raw, &v.Rule)
}

func (m *Module) planAt(ctx context.Context, employeeID string, month time.Time) (*PlanVersion, error) {
	var v PlanVersion
	var raw []byte
	var eff time.Time
	err := m.d.DB.QueryRow(ctx, `
		select id, effective_month, plan, note, coalesce(created_by::text, ''), created_at from app.fin_bonus_plans
		where employee_id::text = $1 and effective_month <= $2 order by effective_month desc, id desc limit 1`, employeeID, month).
		Scan(&v.ID, &eff, &raw, &v.Note, &v.CreatedBy, &v.CreatedAt)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.EffectiveMonth = monthKey(eff)
	return &v, json.Unmarshal(raw, &v.Plan)
}

func (m *Module) quotasAt(ctx context.Context, employeeID string, month time.Time) (map[string]int, error) {
	rows, err := m.d.DB.Query(ctx, `select part_id, quota from app.fin_quotas where employee_id::text = $1 and month = $2`, employeeID, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var q int
		if err := rows.Scan(&k, &q); err != nil {
			return nil, err
		}
		out[k] = q
	}
	return out, rows.Err()
}

// GET /finance/employees/{id}/rules: every version, newest first, with who set it, and this year's quotas.
func (m *Module) employeeRules(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	e, err := m.employee(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !a.seesBranch(e.Branch) {
		return httpx.ErrForbidden
	}
	ctx := r.Context()
	rules := []RuleVersion{}
	rows, err := m.d.DB.Query(ctx, `select id, effective_month, rule, note, coalesce(created_by::text, ''), created_at from app.fin_pay_rules
		where employee_id::text = $1 order by effective_month desc, id desc`, e.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v RuleVersion
		var raw []byte
		var eff time.Time
		if err := rows.Scan(&v.ID, &eff, &raw, &v.Note, &v.CreatedBy, &v.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		v.EffectiveMonth = monthKey(eff)
		_ = json.Unmarshal(raw, &v.Rule)
		rules = append(rules, v)
	}
	rows.Close()
	plans := []PlanVersion{}
	rows, err = m.d.DB.Query(ctx, `select id, effective_month, plan, note, coalesce(created_by::text, ''), created_at from app.fin_bonus_plans
		where employee_id::text = $1 order by effective_month desc, id desc`, e.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v PlanVersion
		var raw []byte
		var eff time.Time
		if err := rows.Scan(&v.ID, &eff, &raw, &v.Note, &v.CreatedBy, &v.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		v.EffectiveMonth = monthKey(eff)
		_ = json.Unmarshal(raw, &v.Plan)
		plans = append(plans, v)
	}
	rows.Close()
	type quota struct {
		Month  string `json:"month"`
		PartID string `json:"partId"`
		Quota  int    `json:"quota"`
	}
	quotas := []quota{}
	rows, err = m.d.DB.Query(ctx, `select month, part_id, quota from app.fin_quotas where employee_id::text = $1 order by month desc, part_id limit 240`, e.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var q quota
		var mo time.Time
		if err := rows.Scan(&mo, &q.PartID, &q.Quota); err != nil {
			rows.Close()
			return err
		}
		q.Month = monthKey(mo)
		quotas = append(quotas, q)
	}
	rows.Close()
	var ids []string
	for _, v := range rules {
		ids = append(ids, v.CreatedBy)
	}
	for _, v := range plans {
		ids = append(ids, v.CreatedBy)
	}
	names, err := m.names(ctx, ids)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"employee": e, "payRules": rules, "bonusPlans": plans, "quotas": quotas, "names": names})
}

// lockedThrough: the newest month of the branch with an approved payroll. A new rule can't start in or before it,
// because that payroll was paid with the old one.
func (m *Module) lockedThrough(ctx context.Context, branch string) (*time.Time, error) {
	var t *time.Time
	err := m.d.DB.QueryRow(ctx, `select max(month) from app.fin_payroll_runs where branch = $1 and status in ('approved', 'paid')`, branch).Scan(&t)
	return t, err
}

func (m *Module) checkUnlocked(ctx context.Context, branch string, month time.Time) error {
	locked, err := m.lockedThrough(ctx, branch)
	if err != nil {
		return err
	}
	if locked != nil && !month.After(*locked) {
		return conflict("month_locked", "Payroll for "+monthKey(*locked)+" is already approved. New rules can start from the month after it.")
	}
	return nil
}

type ruleIn struct {
	EffectiveMonth string          `json:"effectiveMonth"`
	Rule           json.RawMessage `json:"rule"`
	Plan           json.RawMessage `json:"plan"`
	Note           string          `json:"note"`
}

// POST /finance/employees/{id}/pay-rules {effectiveMonth, rule, note}
func (m *Module) addPayRule(w http.ResponseWriter, r *http.Request) error {
	return m.addVersion(w, r, "rule")
}

// POST /finance/employees/{id}/bonus-plans {effectiveMonth, plan, note}
func (m *Module) addBonusPlan(w http.ResponseWriter, r *http.Request) error {
	return m.addVersion(w, r, "plan")
}

func (m *Module) addVersion(w http.ResponseWriter, r *http.Request, kind string) error {
	a := accessFrom(r.Context())
	e, err := m.employee(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !a.keepsBooks(e.Branch) {
		return httpx.ErrForbidden
	}
	if ownRecord(a, e.AccountID, e.BitrixUserID) {
		return errOwnRecord
	}
	var in ruleIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	month, err := parseMonth(in.EffectiveMonth)
	if err != nil {
		return err
	}
	if err := m.checkUnlocked(r.Context(), e.Branch, month); err != nil {
		return err
	}
	var value any
	var raw json.RawMessage
	if kind == "rule" {
		var rule PayRule
		if err := strictJSON(in.Rule, &rule); err != nil {
			return err
		}
		if rule.Deductions == nil {
			rule.Deductions = []Deduction{}
		}
		if err := rule.Validate(); err != nil {
			return httpx.BadRequest(err.Error())
		}
		value = rule
	} else {
		var plan BonusPlan
		if err := strictJSON(in.Plan, &plan); err != nil {
			return err
		}
		if plan.Parts == nil {
			plan.Parts = []BonusPart{}
		}
		for i := range plan.Parts {
			plan.Parts[i].Label = textIn(plan.Parts[i].Label, 80)
			plan.Parts[i].Teams = cleanTeams(plan.Parts[i].Teams)
		}
		if err := plan.Validate(); err != nil {
			return httpx.BadRequest(err.Error())
		}
		value = plan
	}
	raw, _ = json.Marshal(value)
	table, action := "app.fin_pay_rules", "finance.pay_rule.add"
	if kind == "plan" {
		table, action = "app.fin_bonus_plans", "finance.bonus_plan.add"
	}
	var id int64
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `insert into `+table+` (employee_id, effective_month, `+kind+`, note, created_by)
			values ($1::uuid, $2, $3, $4, $5) returning id`, e.ID, month, raw, textIn(in.Note, 500), a.AccountID).Scan(&id); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, a.AccountID, action, target("employee", e.ID),
			map[string]any{"id": id, "effectiveMonth": monthKey(month), kind: value, "note": in.Note})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "effectiveMonth": monthKey(month), kind: value})
}

// PUT /finance/employees/{id}/quotas/{month} {partId: quota, …}: that month's quotas (a part left out keeps the plan's).
func (m *Module) putQuotas(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	e, err := m.employee(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !a.keepsBooks(e.Branch) {
		return httpx.ErrForbidden
	}
	if ownRecord(a, e.AccountID, e.BitrixUserID) {
		return errOwnRecord
	}
	month, err := parseMonth(chi.URLParam(r, "month"))
	if err != nil {
		return err
	}
	if err := m.checkUnlocked(r.Context(), e.Branch, month); err != nil {
		return err
	}
	var in map[string]int
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in) > 12 {
		return httpx.BadRequest("too many parts")
	}
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `delete from app.fin_quotas where employee_id::text = $1 and month = $2`, e.ID, month); err != nil {
			return err
		}
		for part, q := range in {
			if part == "" || len(part) > 40 || q < 0 || q > 10000 {
				return httpx.BadRequest("each quota needs a part id and a number from 0")
			}
			if _, err := tx.Exec(r.Context(), `insert into app.fin_quotas (employee_id, month, part_id, quota, updated_by) values ($1::uuid, $2, $3, $4, $5)`,
				e.ID, month, part, q, a.AccountID); err != nil {
				return err
			}
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.quota.set", target("employee", e.ID), map[string]any{"month": monthKey(month), "quotas": in})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"month": monthKey(month), "quotas": in})
}

/* ───────────── Hours ───────────── */

type TimesheetRow struct {
	EmployeeID string `json:"employeeId"`
	Timesheet
	UpdatedBy *string    `json:"updatedBy,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

func (m *Module) timesheetsAt(ctx context.Context, ids []string, month time.Time) (map[string]Timesheet, error) {
	rows, err := m.d.DB.Query(ctx, `
		select employee_id::text, regular_hours::float8, overtime_hours::float8, late_minutes, late_count, absent_days::float8,
		       other_additions, other_deductions, note
		from app.fin_timesheets where employee_id::text = any($1) and month = $2`, ids, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Timesheet{}
	for rows.Next() {
		var id string
		var t Timesheet
		if err := rows.Scan(&id, &t.RegularHours, &t.OvertimeHours, &t.LateMinutes, &t.LateCount, &t.AbsentDays, &t.OtherAdditions, &t.OtherDeductions, &t.Note); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// GET /finance/timesheets?branch=&month=
func (m *Module) listTimesheets(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	branch := r.URL.Query().Get("branch")
	if err := validBranch(branch); err != nil {
		return err
	}
	if !a.seesBranch(branch) {
		return httpx.ErrForbidden
	}
	month, err := parseMonth(r.URL.Query().Get("month"))
	if err != nil {
		return err
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select e.id::text, t.regular_hours::float8, t.overtime_hours::float8, t.late_minutes, t.late_count, t.absent_days::float8,
		       t.other_additions, t.other_deductions, t.note, t.updated_by::text, t.updated_at
		from app.fin_employees e join app.fin_timesheets t on t.employee_id = e.id and t.month = $2
		where e.branch = $1`, branch, month)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []TimesheetRow{}
	for rows.Next() {
		var t TimesheetRow
		if err := rows.Scan(&t.EmployeeID, &t.RegularHours, &t.OvertimeHours, &t.LateMinutes, &t.LateCount, &t.AbsentDays,
			&t.OtherAdditions, &t.OtherDeductions, &t.Note, &t.UpdatedBy, &t.UpdatedAt); err != nil {
			return err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"rows": out, "month": monthKey(month)})
}

// PUT /finance/timesheets/{month} {rows: [{employeeId, regularHours, …}]}: typed in or imported from the attendance
// export. Rows not sent are left as they were.
func (m *Module) putTimesheets(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	month, err := parseMonth(chi.URLParam(r, "month"))
	if err != nil {
		return err
	}
	var in struct {
		Rows []TimesheetRow `json:"rows"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Rows) == 0 || len(in.Rows) > 500 {
		return httpx.BadRequest("send 1 to 500 rows")
	}
	checked := map[string]bool{}
	err = m.inTx(r.Context(), func(tx pgx.Tx) error {
		for _, t := range in.Rows {
			if !checked[t.EmployeeID] {
				e, err := m.employee(r.Context(), t.EmployeeID)
				if err != nil {
					return err
				}
				if !a.keepsBooks(e.Branch) {
					return httpx.ErrForbidden
				}
				if ownRecord(a, e.AccountID, e.BitrixUserID) {
					return errOwnRecord
				}
				if err := m.checkPayrollOpen(r.Context(), e.Branch, month); err != nil {
					return err
				}
				checked[t.EmployeeID] = true
			}
			if t.RegularHours < 0 || t.RegularHours > 744 || t.OvertimeHours < 0 || t.OvertimeHours > 744 || t.LateMinutes < 0 || t.LateCount < 0 ||
				t.AbsentDays < 0 || t.AbsentDays > 31 || t.OtherAdditions < 0 || t.OtherDeductions < 0 {
				return httpx.BadRequest("hours and amounts must be within a month and not negative")
			}
			if _, err := tx.Exec(r.Context(), `
				insert into app.fin_timesheets (employee_id, month, regular_hours, overtime_hours, late_minutes, late_count, absent_days,
				                                other_additions, other_deductions, note, updated_by, updated_at)
				values ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
				on conflict (employee_id, month) do update set regular_hours = excluded.regular_hours, overtime_hours = excluded.overtime_hours,
				  late_minutes = excluded.late_minutes, late_count = excluded.late_count, absent_days = excluded.absent_days,
				  other_additions = excluded.other_additions, other_deductions = excluded.other_deductions, note = excluded.note,
				  updated_by = excluded.updated_by, updated_at = now()`,
				t.EmployeeID, month, t.RegularHours, t.OvertimeHours, t.LateMinutes, t.LateCount, t.AbsentDays,
				t.OtherAdditions, t.OtherDeductions, textIn(t.Note, 500), a.AccountID); err != nil {
				return err
			}
		}
		return audit.Log(r.Context(), tx, a.AccountID, "finance.timesheet.save", "finance:timesheets:"+monthKey(month), map[string]any{"rows": in.Rows})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"saved": len(in.Rows)})
}

// checkPayrollOpen: hours can't change once the month's payroll is approved.
func (m *Module) checkPayrollOpen(ctx context.Context, branch string, month time.Time) error {
	var status string
	err := m.d.DB.QueryRow(ctx, `select status from app.fin_payroll_runs where branch = $1 and month = $2`, branch, month).Scan(&status)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != "draft" {
		return conflict("month_locked", "This month's payroll is already approved.")
	}
	return nil
}

/* ───────────── helpers ───────────── */

func (m *Module) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func strictJSON(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return httpx.BadRequest("missing rule")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return httpx.BadRequest("invalid rule: " + err.Error())
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func uniqueErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "23505") {
		return conflict("taken", "Another person already has that Bitrix24 user or dashboard account.")
	}
	if err != nil && (strings.Contains(err.Error(), "22P02") || strings.Contains(err.Error(), "23503")) {
		return httpx.BadRequest("unknown account")
	}
	return err
}
