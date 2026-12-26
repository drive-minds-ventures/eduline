package finance

// The monthly payroll of one branch: the accountant calculates it (as often as needed while it is a draft), the
// approver (the general director unless Settings name someone) approves it, which locks it with everything it was
// worked out from, and the accountant marks it paid once the bank transfer is done.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Run struct {
	ID           int64      `json:"id"`
	Branch       string     `json:"branch"`
	Month        string     `json:"month"`
	Status       string     `json:"status"` // none | draft | approved | paid
	Lines        []PayLine  `json:"lines"`
	Totals       []Total    `json:"totals"`
	CalculatedBy *string    `json:"calculatedBy"`
	CalculatedAt *time.Time `json:"calculatedAt"`
	ApprovedBy   *string    `json:"approvedBy"`
	ApprovedAt   *time.Time `json:"approvedAt"`
	PaidBy       *string    `json:"paidBy"`
	PaidAt       *time.Time `json:"paidAt"`
	// Payouts: the days it goes out on, kept when it is approved (policy.go). A payroll approved before there were pay
	// days has none and is paid at once.
	Payouts []Payout `json:"-"`
}

func (m *Module) run(ctx context.Context, branch string, month time.Time) (*Run, error) {
	return loadRun(ctx, m.d.DB, branch, month)
}

// loadRun: the branch's payroll for the month, or nil when it hasn't been calculated.
func loadRun(ctx context.Context, q querier, branch string, month time.Time) (*Run, error) {
	var r Run
	var lines, totals, payouts []byte
	var mo time.Time
	err := q.QueryRow(ctx, `
		select id, branch, month, status, lines, totals, calculated_by::text, calculated_at, approved_by::text, approved_at, paid_by::text, paid_at, payouts
		from app.fin_payroll_runs where branch = $1 and month = $2`, branch, month).
		Scan(&r.ID, &r.Branch, &mo, &r.Status, &lines, &totals, &r.CalculatedBy, &r.CalculatedAt, &r.ApprovedBy, &r.ApprovedAt, &r.PaidBy, &r.PaidAt, &payouts)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Month = monthKey(mo)
	if err := json.Unmarshal(lines, &r.Lines); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(totals, &r.Totals); err != nil {
		return nil, err
	}
	if payouts != nil {
		if err := json.Unmarshal(payouts, &r.Payouts); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

func runParams(r *http.Request) (string, time.Time, error) {
	branch := chi.URLParam(r, "branch")
	if err := validBranch(branch); err != nil {
		return "", time.Time{}, err
	}
	month, err := parseMonth(chi.URLParam(r, "month"))
	return branch, month, err
}

// GET /finance/payroll?branch=: the branch's payrolls, newest first (no lines).
func (m *Module) listRuns(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	seen := a.seenBranches()
	if b := r.URL.Query().Get("branch"); b != "" {
		if !a.seesBranch(b) {
			return httpx.ErrForbidden
		}
		seen = []string{b}
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select id, branch, month, status, totals, calculated_at, approved_at, paid_at from app.fin_payroll_runs
		where branch = any($1) order by month desc, branch limit 48`, seen)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var x Run
		var mo time.Time
		var totals []byte
		if err := rows.Scan(&x.ID, &x.Branch, &mo, &x.Status, &totals, &x.CalculatedAt, &x.ApprovedAt, &x.PaidAt); err != nil {
			return err
		}
		x.Month = monthKey(mo)
		_ = json.Unmarshal(totals, &x.Totals)
		x.Lines = []PayLine{}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"runs": out})
}

type contractRef struct {
	Title       string     `json:"title"`
	Team        string     `json:"team"`
	SignedAt    time.Time  `json:"signedAt"`
	CancelledAt *time.Time `json:"cancelledAt"`
}

// GET /finance/payroll/{branch}/{month}: the payroll with its lines, who did each step, and the contracts it names.
func (m *Module) getRun(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	branch, month, err := runParams(r)
	if err != nil {
		return err
	}
	if !a.seesBranch(branch) {
		return httpx.ErrForbidden
	}
	run, err := m.run(r.Context(), branch, month)
	if err != nil {
		return err
	}
	if run == nil {
		run = &Run{Branch: branch, Month: monthKey(month), Status: "none", Lines: []PayLine{}, Totals: []Total{}}
	}
	return m.writeRun(w, r, run)
}

func (m *Module) writeRun(w http.ResponseWriter, r *http.Request, run *Run) error {
	ctx := r.Context()
	var ids []int64
	for _, l := range run.Lines {
		for _, p := range l.BonusParts {
			ids = append(ids, p.ContractIDs...)
		}
		for _, rv := range l.Reversals {
			ids = append(ids, rv.Cancelled...)
		}
	}
	refs := map[int64]contractRef{}
	if len(ids) > 0 {
		rows, err := m.d.DB.Query(ctx, `select id, title, team, signed_at, cancelled_at from app.fin_contracts where id = any($1)`, ids)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var c contractRef
			if err := rows.Scan(&id, &c.Title, &c.Team, &c.SignedAt, &c.CancelledAt); err != nil {
				rows.Close()
				return err
			}
			refs[id] = c
		}
		rows.Close()
	}
	stale := false
	if run.Status == "draft" {
		month, err := parseMonth(run.Month)
		if err != nil {
			return err
		}
		if stale, err = m.stale(ctx, run, month); err != nil {
			return err
		}
	}
	changes, err := m.payChanges(ctx, run)
	if err != nil {
		return err
	}
	var people []string
	for _, p := range []*string{run.CalculatedBy, run.ApprovedBy, run.PaidBy} {
		if p != nil {
			people = append(people, *p)
		}
	}
	for _, c := range changes {
		if c.By != nil {
			people = append(people, *c.By)
		}
	}
	names, err := m.names(ctx, people)
	if err != nil {
		return err
	}
	a := accessFrom(ctx)
	payouts := run.Payouts
	if run.Status == "none" || run.Status == "draft" {
		// Not approved yet: the days it would go out on.
		month, err := parseMonth(run.Month)
		if err != nil {
			return err
		}
		if payouts, err = m.payoutsFor(ctx, run.Branch, month); err != nil {
			return err
		}
	}
	parts, err := payoutStates(ctx, m.d.DB, run, payouts)
	if err != nil {
		return err
	}
	var locked *time.Time
	if locked, err = m.lockedThrough(ctx, run.Branch); err != nil {
		return err
	}
	var lockedMonth *string
	if locked != nil {
		s := monthKey(*locked)
		lockedMonth = &s
	}
	return httpx.OK(w, map[string]any{"run": run, "contracts": refs, "names": names, "lockedThrough": lockedMonth, "changes": changes, "stale": stale, "toPay": stillToPay(parts), "payouts": parts,
		"can": map[string]bool{
			"calculate": !a.ReadOnly && a.keepsBooks(run.Branch) && (run.Status == "none" || run.Status == "draft"),
			"approve":   !a.ReadOnly && slices.Contains(a.PayrollApprover, run.Branch) && run.Status == "draft" && !stale && !calculatedBy(run, a),
			"paid":      !a.ReadOnly && a.keepsBooks(run.Branch) && run.Status == "approved",
			"reopen":    !a.ReadOnly && a.Admin && run.Status == "approved",
		}})
}

// stale: the hours, contracts, rules or an earlier payroll changed since this draft was calculated, so calculating it
// again would pay someone differently. A changed name or position doesn't count.
func (m *Module) stale(ctx context.Context, run *Run, month time.Time) (bool, error) {
	now, err := m.compute(ctx, run.Branch, month)
	if err != nil {
		return false, err
	}
	was, err := payKeys(run.Lines)
	if err != nil {
		return false, err
	}
	is, err := payKeys(now)
	if err != nil {
		return false, err
	}
	return !maps.Equal(was, is), nil
}

// payKeys: each person's line as JSON, without their name and position.
func payKeys(lines []PayLine) (map[string]string, error) {
	out := make(map[string]string, len(lines))
	for _, l := range lines {
		l.Name, l.Position = "", ""
		raw, err := json.Marshal(l)
		if err != nil {
			return nil, err
		}
		out[l.EmployeeID] = string(raw)
	}
	return out, nil
}

// owedBefore: what each person of the branch still owes from their last approved payroll before month (in whichever
// branch it was).
func (m *Module) owedBefore(ctx context.Context, branch string, month time.Time) (map[string]Owed, error) {
	rows, err := m.d.DB.Query(ctx, `
		select distinct on (e.id) e.id::text, l.line
		from app.fin_payroll_runs r
		cross join lateral jsonb_array_elements(r.lines) as l(line)
		join app.fin_employees e on e.id::text = l.line ->> 'employeeId'
		where e.branch = $1 and r.month < $2 and r.status in ('approved', 'paid')
		order by e.id, r.month desc`, branch, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Owed{}
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var l PayLine
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, err
		}
		if o := l.owes(); o.Amount > 0 {
			out[id] = o
		}
	}
	return out, rows.Err()
}

// ToPay: what is still to leave the bank for a payroll, in one currency.
type ToPay struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// PayoutState is one of a payroll's payments as the dashboard shows it. PaidOn is set once every currency of it has a
// standing payment.
type PayoutState struct {
	Part    int              `json:"part"` // 1, 2
	On      string           `json:"on"`
	Pct     float64          `json:"pct"`
	Totals  []ToPay          `json:"totals"`
	People  map[string]int64 `json:"people"` // employee id → their part
	Unpaid  []ToPay          `json:"unpaid"`
	PaidOn  *string          `json:"paidOn"`
	payment bool             // a standing payment covers some of it
}

// payoutStates: each part of the payroll and what of it no standing payment covers yet. A voided payment doesn't count,
// so what it paid can be paid again; a payment without a part covered its whole currency.
func payoutStates(ctx context.Context, q querier, run *Run, payouts []Payout) ([]PayoutState, error) {
	if len(payouts) == 0 {
		payouts = []Payout{{Pct: 100}}
	}
	type paid struct {
		part     *int
		currency string
		on       string
	}
	var done []paid
	if run.ID != 0 {
		rows, err := q.Query(ctx, `select payout, currency, to_char(paid_on, 'YYYY-MM-DD') from app.fin_payments where payroll_run_id = $1 and voided_at is null order by paid_on`, run.ID)
		if err != nil {
			return nil, err
		}
		if done, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p paid, err error) {
			err = r.Scan(&p.part, &p.currency, &p.on)
			return p, err
		}); err != nil {
			return nil, err
		}
	}
	out := []PayoutState{}
	for i, p := range payouts {
		s := PayoutState{Part: i + 1, On: p.On, Pct: p.Pct, Totals: []ToPay{}, Unpaid: []ToPay{}, People: map[string]int64{}}
		for _, t := range run.Totals {
			// Added up from the lines: a payroll approved before negative pay was carried over has it inside its totals.
			due := ToPay{Currency: t.Currency}
			for _, l := range run.Lines {
				if l.Currency == t.Currency {
					s.People[l.EmployeeID] = partOf(l.Net, payouts, i)
					due.Amount += s.People[l.EmployeeID]
				}
			}
			if due.Amount == 0 {
				continue
			}
			s.Totals = append(s.Totals, due)
			if j := slices.IndexFunc(done, func(d paid) bool { return d.currency == t.Currency && (d.part == nil || *d.part == s.Part) }); j >= 0 {
				s.payment = true
				if s.PaidOn == nil || done[j].on > *s.PaidOn {
					s.PaidOn = &done[j].on
				}
			} else {
				s.Unpaid = append(s.Unpaid, due)
			}
		}
		if len(s.Unpaid) > 0 {
			s.PaidOn = nil
		}
		out = append(out, s)
	}
	return out, nil
}

// stillToPay adds up what the parts have left, per currency.
func stillToPay(parts []PayoutState) []ToPay {
	out := []ToPay{}
	for _, p := range parts {
		for _, u := range p.Unpaid {
			if i := slices.IndexFunc(out, func(t ToPay) bool { return t.Currency == u.Currency }); i >= 0 {
				out[i].Amount += u.Amount
			} else {
				out = append(out, u)
			}
		}
	}
	return out
}

type querier interface {
	rowQuerier
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// PayChange: a pay rule, bonus plan or month's quota set since the branch's last approved payroll, so the approver
// sees what changed before approving the money it leads to.
type PayChange struct {
	Kind           string    `json:"kind"` // payRule | bonusPlan | quota
	EmployeeID     string    `json:"employeeId"`
	EmployeeName   string    `json:"employeeName"`
	EffectiveMonth string    `json:"effectiveMonth"`
	Note           string    `json:"note"`
	By             *string   `json:"by"`
	At             time.Time `json:"at"`
}

// payChanges: the rules and plans that count for run's month and were added after the branch's previous approved
// payroll (all of them before the first one), and the quotas set for that month. Newest first.
func (m *Module) payChanges(ctx context.Context, run *Run) ([]PayChange, error) {
	out := []PayChange{}
	month, err := parseMonth(run.Month)
	if err != nil {
		return out, nil
	}
	rows, err := m.d.DB.Query(ctx, `
		with since as (
		  select max(approved_at) as t from app.fin_payroll_runs where branch = $1 and month < $2 and approved_at is not null
		)
		select 'payRule', e.id::text, e.name, to_char(r.effective_month, 'YYYY-MM'), r.note, r.created_by::text, r.created_at
		from app.fin_pay_rules r join app.fin_employees e on e.id = r.employee_id, since
		where e.branch = $1 and r.effective_month <= $2 and (since.t is null or r.created_at > since.t)
		union all
		select 'bonusPlan', e.id::text, e.name, to_char(p.effective_month, 'YYYY-MM'), p.note, p.created_by::text, p.created_at
		from app.fin_bonus_plans p join app.fin_employees e on e.id = p.employee_id, since
		where e.branch = $1 and p.effective_month <= $2 and (since.t is null or p.created_at > since.t)
		union all
		select 'quota', e.id::text, e.name, to_char(q.month, 'YYYY-MM'), '', (array_agg(q.updated_by::text order by q.updated_at desc))[1], max(q.updated_at)
		from app.fin_quotas q join app.fin_employees e on e.id = q.employee_id
		where e.branch = $1 and q.month = $2
		group by e.id, e.name, q.month
		order by 7 desc
		limit 200`, run.Branch, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c PayChange
		if err := rows.Scan(&c.Kind, &c.EmployeeID, &c.EmployeeName, &c.EffectiveMonth, &c.Note, &c.By, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// POST /finance/payroll/{branch}/{month}/calculate: read Bitrix24's contracts (when it answers), then work out
// every line again. Only while the month is not approved.
func (m *Module) calculate(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	ctx := r.Context()
	branch, month, err := runParams(r)
	if err != nil {
		return err
	}
	if !a.keepsBooks(branch) {
		return httpx.ErrForbidden
	}
	if err := m.checkPayrollOpen(ctx, branch, month); err != nil {
		return err
	}
	if err := m.checkMonthOpen(ctx, branch, month); err != nil {
		return err
	}
	syncErr := ""
	if m.feed != nil {
		if _, err := m.sync(ctx, a.AccountID); err != nil {
			syncErr = err.Error()
		}
	}
	lines, err := m.compute(ctx, branch, month)
	if err != nil {
		return err
	}
	totals := Totals(lines)
	rawLines, _ := json.Marshal(lines)
	rawTotals, _ := json.Marshal(totals)
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			insert into app.fin_payroll_runs (branch, month, status, lines, totals, calculated_by, calculated_at)
			values ($1, $2, 'draft', $3, $4, $5, now())
			on conflict (branch, month) do update set lines = excluded.lines, totals = excluded.totals,
			  calculated_by = excluded.calculated_by, calculated_at = now()
			where app.fin_payroll_runs.status = 'draft'`, branch, month, rawLines, rawTotals, a.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("month_locked", "This month's payroll is already approved.")
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.payroll.calculate", "finance:payroll:"+branch+":"+monthKey(month),
			map[string]any{"totals": totals, "people": len(lines), "syncError": syncErr})
	})
	if err != nil {
		return err
	}
	run, err := m.run(ctx, branch, month)
	if err != nil {
		return err
	}
	if syncErr != "" {
		w.Header().Set("X-Finance-Sync-Error", "1")
	}
	return m.writeRun(w, r, run)
}

// compute works out every line of a branch's month: the people of the branch who are active or have hours that
// month, with the rule and plan versions in force, and the bonus reversals for earlier months' contracts
// cancelled this month.
func (m *Module) compute(ctx context.Context, branch string, month time.Time) ([]PayLine, error) {
	loc := Zone(branch)
	period := MonthPeriod(month, loc)
	owed, err := m.owedBefore(ctx, branch, month)
	if err != nil {
		return nil, err
	}
	// Someone who left still has a line while they owe something, so it stays in sight.
	rows, err := m.d.DB.Query(ctx, `select `+employeeCols+` from app.fin_employees e
		where e.branch = $1 and (e.active or e.id::text = any($3) or exists (select 1 from app.fin_timesheets t where t.employee_id = e.id and t.month = $2))
		order by e.name`, branch, month, slices.Collect(maps.Keys(owed)))
	if err != nil {
		return nil, err
	}
	var emps []Employee
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		emps = append(emps, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, len(emps))
	for i, e := range emps {
		ids[i] = e.ID
	}
	sheets, err := m.timesheetsAt(ctx, ids, month)
	if err != nil {
		return nil, err
	}

	// Contracts signed up to two years back (earlier months' bonuses may be reversed now); not those whose fee is unpaid.
	list, err := m.contracts(ctx, `c.signed_at >= $1 and c.signed_at < $2 and not c.fee_pending`, period.Start.AddDate(-2, 0, 0), period.End)
	if err != nil {
		return nil, err
	}
	cs := make([]Contract, 0, len(list))
	cancelled := map[int64]time.Time{}
	priorMonths := map[time.Time]bool{}
	for _, c := range list {
		emp := ""
		if c.CreditedTo != nil {
			emp = *c.CreditedTo
		}
		// For the bonus, "signed" is when it is earned and "cancelled" when it is taken back.
		earned, lost, ok := c.bonusDates()
		if !ok {
			continue
		}
		cs = append(cs, Contract{ID: c.ID, Team: c.Team, EmployeeID: emp, SignedAt: earned, CancelledAt: lost, Excluded: c.Excluded})
		if lost != nil {
			cancelled[c.ID] = *lost
			if !lost.Before(period.Start) && lost.Before(period.End) && earned.Before(period.Start) {
				priorMonths[monthOf(earned, branch)] = true
			}
		}
	}

	// What earlier months paid: their approved payroll when there is one, else worked out the same way again.
	approved := map[time.Time]map[string]PayLine{}
	for pm := range priorMonths {
		run, err := m.run(ctx, branch, pm)
		if err != nil {
			return nil, err
		}
		if run != nil && run.Status != "draft" {
			byEmp := map[string]PayLine{}
			for _, l := range run.Lines {
				byEmp[l.EmployeeID] = l
			}
			approved[pm] = byEmp
		}
	}
	sortedPrior := make([]time.Time, 0, len(priorMonths))
	for pm := range priorMonths {
		sortedPrior = append(sortedPrior, pm)
	}
	slices.SortFunc(sortedPrior, func(a, b time.Time) int { return a.Compare(b) })

	policy, err := m.payPolicy(ctx)
	if err != nil {
		return nil, err
	}
	lines := make([]PayLine, 0, len(emps))
	for _, e := range emps {
		in := Input{EmployeeID: e.ID, Name: e.Name, Position: e.Position, Timesheet: sheets[e.ID], Contracts: cs, Period: period, Cancelled: cancelled, Owed: owed[e.ID], Policy: policy}
		rule, err := m.ruleAt(ctx, e.ID, month)
		if err != nil {
			return nil, err
		}
		if rule != nil {
			in.Rule, in.RuleID = &rule.Rule, rule.ID
		}
		plan, err := m.planAt(ctx, e.ID, month)
		if err != nil {
			return nil, err
		}
		if plan != nil {
			in.Plan, in.PlanID = &plan.Plan, plan.ID
		}
		if in.Quotas, err = m.quotasAt(ctx, e.ID, month); err != nil {
			return nil, err
		}
		for _, pm := range sortedPrior {
			prior := PriorMonth{Month: monthKey(pm), Paid: map[string][]int64{}, Quotas: map[string]int{}}
			if byEmp, ok := approved[pm]; ok {
				l, ok := byEmp[e.ID]
				if !ok || l.Plan == nil {
					continue // not paid a bonus that month
				}
				prior.Plan = l.Plan
				for _, p := range l.BonusParts {
					prior.Paid[p.PartID] = p.ContractIDs
					prior.Quotas[p.PartID] = p.Quota
				}
			} else {
				pv, err := m.planAt(ctx, e.ID, pm)
				if err != nil {
					return nil, err
				}
				if pv == nil {
					continue
				}
				q, err := m.quotasAt(ctx, e.ID, pm)
				if err != nil {
					return nil, err
				}
				prior.Plan = &pv.Plan
				pp := MonthPeriod(pm, loc)
				for _, part := range pv.Plan.Parts {
					prior.Paid[part.ID] = part.Paid(cs, e.ID, pp)
					prior.Quotas[part.ID] = part.Quota
					if v, ok := q[part.ID]; ok {
						prior.Quotas[part.ID] = v
					}
				}
			}
			in.Prior = append(in.Prior, prior)
		}
		l := Compute(in)
		if l.Rule == nil && l.Plan == nil && l.Gross == 0 && l.CarriedIn == 0 && l.CarriedOut == 0 {
			continue // nothing set up for this person yet, and nothing to pay
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// POST /finance/payroll/{branch}/{month}/approve
func (m *Module) approveRun(w http.ResponseWriter, r *http.Request) error {
	return m.step(w, r, "approve")
}

// POST /finance/payroll/{branch}/{month}/paid
func (m *Module) paidRun(w http.ResponseWriter, r *http.Request) error {
	return m.step(w, r, "paid")
}

// POST /finance/payroll/{branch}/{month}/reopen: admins only, for a mistake found after approval (not once paid).
func (m *Module) reopenRun(w http.ResponseWriter, r *http.Request) error {
	return m.step(w, r, "reopen")
}

// calculatedBy: a worked out this run, so a may not also approve it (a recalculation by someone else frees it).
func calculatedBy(run *Run, a access) bool {
	return run.CalculatedBy != nil && *run.CalculatedBy == a.AccountID
}

// laterSettled: a month after this one is already approved or paid.
func laterSettled(ctx context.Context, q querier, branch string, month time.Time) (bool, error) {
	var later bool
	err := q.QueryRow(ctx, `select exists(select 1 from app.fin_payroll_runs where branch = $1 and month > $2 and status <> 'draft')`, branch, month).Scan(&later)
	return later, err
}

func (m *Module) step(w http.ResponseWriter, r *http.Request, action string) error {
	a := accessFrom(r.Context())
	ctx := r.Context()
	branch, month, err := runParams(r)
	if err != nil {
		return err
	}
	var allowed bool
	var from, sql string
	switch action {
	case "approve":
		allowed, from = slices.Contains(a.PayrollApprover, branch), "draft"
		sql = `update app.fin_payroll_runs set status = 'approved', approved_by = $3, approved_at = now(), payouts = $5
			where branch = $1 and month = $2 and status = 'draft' and calculated_by is distinct from $3 and calculated_at = $4`
	case "paid":
		allowed, from = a.keepsBooks(branch), "approved"
		// Locked first, so two presses can't both record a payment; it becomes paid once nothing is left (below).
		sql = `update app.fin_payroll_runs set paid_by = $3 where branch = $1 and month = $2 and status = 'approved'`
	case "reopen":
		allowed, from = a.Admin, "approved"
		sql = `update app.fin_payroll_runs set status = 'draft', approved_by = null, approved_at = null, paid_by = null, paid_at = null, payouts = null where branch = $1 and month = $2 and status = 'approved' and $3::uuid is not null`
	}
	if !allowed {
		return httpx.ErrForbidden
	}
	// A closed month's payroll stays as it is; paying it later is still recorded (in the first open month).
	if action != "paid" {
		if err := m.checkMonthOpen(ctx, branch, month); err != nil {
			return err
		}
	}
	var note struct {
		Note      string `json:"note"`
		PaidOn    string `json:"paidOn"`
		Method    string `json:"method"`
		Reference string `json:"reference"`
		Part      int    `json:"part"` // 1 or 2: only that pay day's part; 0 = everything still unpaid
		// CalculatedAt: the calculation the approver had on screen; another one since then has to be looked at first.
		CalculatedAt *time.Time `json:"calculatedAt"`
	}
	if r.ContentLength > 0 {
		if err := httpx.Decode(r, &note); err != nil {
			return err
		}
	}
	args := []any{branch, month, a.AccountID}
	if action == "approve" {
		run, err := m.run(ctx, branch, month)
		if err != nil {
			return err
		}
		if run == nil || run.Status != "draft" {
			return conflict("wrong_status", "The payroll must be draft for this.")
		}
		if calculatedBy(run, a) {
			return conflict("own_calculation", "Someone other than the person who calculated this payroll has to approve it.")
		}
		if note.CalculatedAt != nil && !note.CalculatedAt.Equal(*run.CalculatedAt) {
			return conflict("recalculated", "This payroll was calculated again since you opened it. Check the new numbers, then approve.")
		}
		old, err := m.stale(ctx, run, month)
		if err != nil {
			return err
		}
		if old {
			return conflict("stale_calculation", "Hours, contracts or pay settings changed after this payroll was calculated. The accountant has to calculate it again first.")
		}
		// What this month leaves owing comes off the next payroll, so that one can't be settled already. Nor can a later
		// one when something is taken off here: it has taken the same debt.
		if slices.ContainsFunc(run.Lines, func(l PayLine) bool { return l.CarriedOut > 0 || l.CarriedIn != 0 }) {
			later, err := laterSettled(ctx, m.d.DB, branch, month)
			if err != nil {
				return err
			}
			if later {
				return conflict("later_month_approved", "Someone's pay is carried over between months, and a later month is already approved. Reopen that one first.")
			}
		}
		payouts, err := m.payoutsFor(ctx, branch, month)
		if err != nil {
			return err
		}
		args = append(args, *run.CalculatedAt, payoutsJSON(payouts)) // only the calculation checked here
	}
	if action == "reopen" && textIn(note.Note, 500) == "" {
		return httpx.BadRequest("write why the payroll is reopened")
	}
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if action == "reopen" {
			// Keep the version that was approved before a recalculation replaces it (rolled back if it isn't approved).
			if _, err := tx.Exec(ctx, `
				insert into app.fin_payroll_history (run_id, branch, month, lines, totals, calculated_by, calculated_at, approved_by, approved_at, reopened_by, reason)
				select id, branch, month, lines, totals, calculated_by, calculated_at, approved_by, approved_at, $3, $4
				from app.fin_payroll_runs where branch = $1 and month = $2 and status = 'approved'`,
				branch, month, a.AccountID, textIn(note.Note, 500)); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("wrong_status", "The payroll must be "+from+" for this.")
		}
		if action == "paid" {
			// The take-home pay leaves the bank as one payment per currency, on each pay day.
			on := time.Now().In(Zone(branch)).Format("2006-01-02")
			if note.PaidOn != "" {
				if _, err := parseDate(note.PaidOn); err != nil {
					return err
				}
				on = note.PaidOn
			}
			run, err := loadRun(ctx, tx, branch, month)
			if err != nil {
				return err
			}
			parts, err := payoutStates(ctx, tx, run, run.Payouts)
			if err != nil {
				return err
			}
			if note.Part < 0 || note.Part > len(parts) {
				return httpx.BadRequest("there is no such pay day in this payroll")
			}
			if note.Part > 0 && len(parts[note.Part-1].Unpaid) == 0 && len(parts[note.Part-1].Totals) > 0 { // no totals: nothing to pay out, only to finish
				return conflict("part_paid", "This pay day is already recorded as paid.")
			}
			pay := func(due []ToPay, part *int, what string) error {
				for _, t := range due {
					id, err := recordPayment(r, tx, a.AccountID, paymentIn{Branch: branch, Direction: "out", Kind: "payroll", Amount: float64(t.Amount),
						Currency: t.Currency, PaidOn: on, Method: note.Method, Reference: note.Reference, Description: "Цалин " + monthKey(month) + what,
						Note: note.Note}, nil, &run.ID)
					if err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `update app.fin_payments set payout = $2 where id = $1`, id, part); err != nil {
						return err
					}
				}
				return nil
			}
			if note.Part == 0 && !slices.ContainsFunc(parts, func(p PayoutState) bool { return p.payment }) {
				// Everything at once.
				if err := pay(stillToPay(parts), nil, ""); err != nil {
					return err
				}
			} else {
				for i := range parts {
					if note.Part != 0 && note.Part != parts[i].Part {
						continue
					}
					what := ""
					if len(parts) > 1 {
						what = fmt.Sprintf(" (%d/%d)", parts[i].Part, len(parts))
					}
					if err := pay(parts[i].Unpaid, &parts[i].Part, what); err != nil {
						return err
					}
				}
			}
			if parts, err = payoutStates(ctx, tx, run, run.Payouts); err != nil {
				return err
			}
			if len(stillToPay(parts)) == 0 {
				_, err = tx.Exec(ctx, `update app.fin_payroll_runs set status = 'paid', paid_at = now() where id = $1`, run.ID)
			} else {
				_, err = tx.Exec(ctx, `update app.fin_payroll_runs set paid_by = null where id = $1`, run.ID)
			}
			if err != nil {
				return err
			}
		}
		if action == "reopen" {
			// A later month that already counted on this one would no longer match it.
			later, err := laterSettled(ctx, tx, branch, month)
			if err != nil {
				return err
			}
			if later {
				return conflict("later_month_approved", "A later month is already approved. Reopen that one first.")
			}
			// Part of it already left the bank (one of two currencies was voided): its amounts can't change under that payment.
			var paid bool
			if err := tx.QueryRow(ctx, `select exists(select 1 from app.fin_payments p join app.fin_payroll_runs r on r.id = p.payroll_run_id
				where r.branch = $1 and r.month = $2 and p.voided_at is null)`, branch, month).Scan(&paid); err != nil {
				return err
			}
			if paid {
				return conflict("partly_paid", "Part of this payroll is already paid. Void that payment first.")
			}
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.payroll."+action, "finance:payroll:"+branch+":"+monthKey(month), map[string]any{"note": textIn(note.Note, 500), "part": note.Part})
	})
	if err != nil {
		return err
	}
	run, err := m.run(ctx, branch, month)
	if err != nil {
		return err
	}
	return m.writeRun(w, r, run)
}
