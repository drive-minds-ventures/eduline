// Package finance is the staff dashboard's accounting side, under /admin/v1/finance: people's pay rules and bonus
// plans (versioned by month), hours, the contracts bonuses are paid on (read from Bitrix24), the monthly payroll
// (calculate → approve → paid), budget requests (team manager → branch manager → accountant), hand-entered income
// and expenses, and the rows the dashboard turns into Excel reports.
//
// It is internal to the website: its data is only in Postgres, and nothing is written to Bitrix24. Every change
// is written to app.audit_log ("finance.*") with who made it.
//
// Who may do what (access below) comes from the person's dashboard teams and role (app.staff_members):
//   - accountants: members of acc_mn / acc_kr (that branch), or dashboard role "accountant" (both branches)
//   - the general director: team mgmt (reads everything, approves payroll by default)
//   - team managers: dashboard role "manager" (ask for budgets)
//   - approvers: who approves budgets (approvers.go: Нурсауле in Mongolia, Индра in Seoul) and payroll (Settings) in each branch
//   - admins: everything
package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // branch time zones, even on an image without zoneinfo

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// ContractFeed reads signed and cancelled contracts from Bitrix24 (implemented by the crm module).
type ContractFeed interface {
	ContractDeals(ctx context.Context, since time.Time, open, pending []int64) ([]DealSignal, error)
	// BonusSignals: what the students' applications and visas mean for these deals' bonuses.
	BonusSignals(ctx context.Context, deals []int64) ([]BonusSignal, error)
	// MediationFees: Mongolia's mediation fees that are agreed, paid or not.
	MediationFees(ctx context.Context) ([]MediationFee, error)
}

// MediationFee: AgreedAt = when it became due (the student reached the fee's step), PaidAt = when it was paid. ItemID
// is the visa record it was read from. A student pays it once per deal.
type MediationFee struct {
	DealID   int64
	ItemID   int64
	Team     string
	Amount   int64 // with VAT
	Currency string
	AgreedAt time.Time
	PaidAt   *time.Time
}

// BonusSignal: VisaAt = the visa is approved; LostAt = accepted by LostReason's universities and enrolling in none.
// Which of them counts is the team's rule (bonus_rules.go). Deals with neither aren't listed.
type BonusSignal struct {
	DealID     int64
	VisaAt     *time.Time
	LostAt     *time.Time
	LostReason string
}

// DealSignal: one deal that is at its pipeline's success stage ("signed") or, for a deal we already hold as
// signed, at a failure stage ("cancelled"). At is when it moved there.
type DealSignal struct {
	DealID     int64
	CategoryID int
	Team       string
	Title      string
	AssignedTo int64
	Amount     float64
	Currency   string
	State      string // signed | deferred (at the success stage, fee not paid yet) | cancelled
	StageName  string
	At         time.Time
}

type Module struct {
	training TrainingActivation
	d        *deps.Deps
	feed     ContractFeed
	now      func() time.Time
}

// New builds the module; feed reads the contracts Bitrix24 shows as signed (bonuses are paid on them).
func New(d *deps.Deps, feed ContractFeed, training TrainingActivation) *Module {
	m := &Module{d: d, feed: feed, now: time.Now, training: training}
	d.Jobs.Handle(advanceJob, m.advance)
	m.registerFeeSync()
	return m
}

// SetClock swaps the time clock-ins are recorded at. Only tests use it.
func (m *Module) SetClock(now func() time.Time) { m.now = now }

// SetFeed swaps the contract reader. Only tests use it, to feed made-up contracts.
func (m *Module) SetFeed(f ContractFeed) { m.feed = f }

func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/payments", httpx.H(m.studentInvoices))
		r.Post("/payments/{id}/method", httpx.H(m.mockMethod))
		r.Post("/payments/refresh", httpx.H(m.refreshPayments))
		r.Post("/payments/proofs", httpx.H(m.uploadProof))
		r.Post("/payments/{id}/simulate", httpx.H(m.simulate))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	m.clockRoutes(r)
	write := auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor) // viewers only read, as everywhere
	r.Route("/finance", func(r chi.Router) {
		r.Use(m.withAccess)
		r.Get("/qpay", httpx.H(m.staffInvoices))
		r.Get("/qpay/proofs/{id}", httpx.H(m.proofURL))
		r.With(write).Post("/qpay/proofs/{id}", httpx.H(m.reviewProof))
		r.With(write).Post("/qpay/{id}/retry", httpx.H(m.retryProgress))
		r.With(write).Post("/qpay/{id}/bank", httpx.H(m.bankReceipt))
		r.With(write).Post("/qpay", httpx.H(m.issue))
		r.Get("/me", httpx.H(m.me))
		r.Get("/inbox", httpx.H(m.inbox))
		r.Get("/people", httpx.H(m.people))
		r.Get("/settings", httpx.H(m.getSettings))
		r.With(write).Put("/settings", httpx.H(m.putSettings))

		r.Get("/employees", httpx.H(m.listEmployees))
		r.With(write).Post("/employees", httpx.H(m.createEmployee))
		r.With(write).Post("/employees/import-staff", httpx.H(m.importStaff))
		r.With(write).Patch("/employees/{id}", httpx.H(m.patchEmployee))
		r.Get("/employees/{id}/rules", httpx.H(m.employeeRules))
		r.With(write).Post("/employees/{id}/pay-rules", httpx.H(m.addPayRule))
		r.With(write).Post("/employees/{id}/bonus-plans", httpx.H(m.addBonusPlan))
		r.With(write).Put("/employees/{id}/quotas/{month}", httpx.H(m.putQuotas))

		r.Get("/timesheets", httpx.H(m.listTimesheets))
		r.With(write).Put("/timesheets/{month}", httpx.H(m.putTimesheets))

		r.Get("/contracts", httpx.H(m.listContracts))
		r.With(write).Post("/contracts", httpx.H(m.addContract))
		r.With(write).Patch("/contracts/{id}", httpx.H(m.patchContract))
		r.With(write).Post("/contracts/sync", httpx.H(m.syncContracts))

		r.Get("/payroll", httpx.H(m.listRuns))
		r.Get("/payroll/{branch}/{month}", httpx.H(m.getRun))
		r.With(write).Post("/payroll/{branch}/{month}/calculate", httpx.H(m.calculate))
		r.With(write).Post("/payroll/{branch}/{month}/approve", httpx.H(m.approveRun))
		r.With(write).Post("/payroll/{branch}/{month}/paid", httpx.H(m.paidRun))
		r.With(write).Post("/payroll/{branch}/{month}/reopen", httpx.H(m.reopenRun))

		r.Get("/budget", httpx.H(m.listBudget))
		r.With(write).Post("/budget", httpx.H(m.createBudget))
		r.Get("/budget/{id}", httpx.H(m.getBudget))
		r.With(write).Post("/budget/{id}/{action}", httpx.H(m.budgetAction))

		r.Get("/ledger", httpx.H(m.listLedger))
		r.With(write).Post("/ledger", httpx.H(m.addLedger))
		r.With(write).Post("/ledger/{id}/void", httpx.H(m.voidLedger))

		r.Get("/payments", httpx.H(m.listPayments))
		r.With(write).Post("/payments", httpx.H(m.addPayment))
		r.With(write).Post("/payments/{id}/void", httpx.H(m.voidPayment))

		r.Get("/closes", httpx.H(m.listCloses))
		r.With(write).Post("/closes/{branch}/{month}", httpx.H(m.closeMonth))
		r.With(write).Post("/closes/{branch}/{month}/reopen", httpx.H(m.reopenMonth))

		r.Get("/reports/income-expense", httpx.H(m.incomeExpense))
	})
}

/* ───────────── Who the caller is ───────────── */

var branches = []string{"mn", "kr"}

// Zone: a branch's months start and end in its own time.
func Zone(branch string) *time.Location {
	name := "Asia/Ulaanbaatar"
	if branch == "kr" {
		name = "Asia/Seoul"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// BranchOfTeam: the Seoul teams are kr, every other team works from Mongolia.
func BranchOfTeam(team string) string {
	if team == "d2kr" || team == "acc_kr" {
		return "kr"
	}
	return "mn"
}

type access struct {
	AccountID string   `json:"accountId"`
	Name      string   `json:"name"`
	Teams     []string `json:"teams"`
	Branch    string   `json:"branch"` // home branch
	Admin     bool     `json:"admin"`
	Director  bool     `json:"director"`
	Manager   bool     `json:"manager"`
	ReadOnly  bool     `json:"readOnly"`
	// Branches the person keeps the books for, approves budgets for, approves payroll for.
	Accountant      []string `json:"accountant"`
	BudgetApprover  []string `json:"budgetApprover"`
	PayrollApprover []string `json:"payrollApprover"`
	// Their Bitrix24 user, so a pay record linked only by Bitrix24 user still counts as their own.
	BitrixUserID *int64 `json:"-"`
	budgetBy     map[string]BudgetApprovers
}

func (a access) keepsBooks(b string) bool { return a.Admin || slices.Contains(a.Accountant, b) }

// seesBranch: the whole branch's money (payroll, every budget request, reports).
func (a access) seesBranch(b string) bool {
	return a.Admin || a.Director || slices.Contains(a.Accountant, b) || slices.Contains(a.BudgetApprover, b) || slices.Contains(a.PayrollApprover, b)
}

func (a access) seenBranches() []string {
	out := []string{}
	for _, b := range branches {
		if a.seesBranch(b) {
			out = append(out, b)
		}
	}
	return out
}

// anyFinance: the person sees the finance area at all beyond their own budget requests.
func (a access) anyFinance() bool { return len(a.seenBranches()) > 0 }

func (a access) canRequestBudget() bool {
	return !a.ReadOnly && (a.Admin || a.Director || a.Manager || len(a.Accountant) > 0 || len(a.BudgetApprover) > 0)
}

type ctxKey struct{}

func accessFrom(ctx context.Context) access { a, _ := ctx.Value(ctxKey{}).(access); return a }

func (m *Module) withAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := m.loadAccess(r.Context(), auth.MustFrom(r.Context()))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, a)))
	})
}

func (m *Module) loadAccess(ctx context.Context, p auth.Principal) (access, error) {
	a := access{AccountID: p.AccountID, Admin: p.StaffRole == auth.RoleAdmin, ReadOnly: p.StaffRole == auth.RoleViewer}
	var role string
	err := m.d.DB.QueryRow(ctx, `
		select coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), s.dashboard_role, s.teams,
		       coalesce(s.bitrix_user_id, (select t.bitrix_user_id from app.crm_bitrix_tokens t where t.account_id = s.account_id))
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.active`, p.AccountID).Scan(&a.Name, &role, &a.Teams, &a.BitrixUserID)
	if db.IsNoRows(err) {
		return a, httpx.ErrForbidden
	}
	if err != nil {
		return a, err
	}
	if a.Teams == nil {
		a.Teams = []string{}
	}
	if role == "admin" {
		a.Admin = true
	}
	a.Manager = role == "manager"
	a.Director = slices.Contains(a.Teams, "mgmt")
	a.Branch = "mn"
	for _, t := range a.Teams {
		if BranchOfTeam(t) == "kr" {
			a.Branch = "kr"
		}
	}
	if slices.Contains(a.Teams, "acc_mn") {
		a.Accountant = append(a.Accountant, "mn")
	}
	if slices.Contains(a.Teams, "acc_kr") {
		a.Accountant = append(a.Accountant, "kr")
	}
	if role == "accountant" && len(a.Accountant) == 0 {
		a.Accountant = slices.Clone(branches)
	}
	s, err := m.settings(ctx)
	if err != nil {
		return a, err
	}
	if a.budgetBy, err = m.budgetApprovers(ctx, s); err != nil {
		return a, err
	}
	for _, b := range branches {
		if slices.Contains(a.budgetBy[b].IDs, a.AccountID) {
			a.BudgetApprover = append(a.BudgetApprover, b)
		}
		if s.Approvers.Payroll.has(b, a.AccountID) || (len(s.Approvers.Payroll[b]) == 0 && (a.Admin || a.Director)) {
			a.PayrollApprover = append(a.PayrollApprover, b)
		}
	}
	if a.Accountant == nil {
		a.Accountant = []string{}
	}
	if a.BudgetApprover == nil {
		a.BudgetApprover = []string{}
	}
	if a.PayrollApprover == nil {
		a.PayrollApprover = []string{}
	}
	return a, nil
}

/* ───────────── Settings ───────────── */

type perBranch map[string][]string

func (p perBranch) has(branch, accountID string) bool { return slices.Contains(p[branch], accountID) }

type Settings struct {
	Approvers struct {
		Budget  perBranch `json:"budget"`
		Payroll perBranch `json:"payroll"`
	} `json:"approvers"`
	BudgetCategories  []string `json:"budgetCategories"`
	IncomeCategories  []string `json:"incomeCategories"`
	ExpenseCategories []string `json:"expenseCategories"`
}

func defaultSettings() Settings {
	var s Settings
	s.Approvers.Budget = perBranch{"mn": {}, "kr": {}}
	s.Approvers.Payroll = perBranch{"mn": {}, "kr": {}}
	s.BudgetCategories = []string{"event", "service", "office", "marketing", "travel", "other"}
	s.IncomeCategories = []string{"service_fee", "course_fee", "commission", "other"}
	s.ExpenseCategories = []string{"rent", "utilities", "salary", "tax", "service", "office", "marketing", "travel", "other"}
	return s
}

func (m *Module) settings(ctx context.Context) (Settings, error) {
	s := defaultSettings()
	var raw []byte
	err := m.d.DB.QueryRow(ctx, `select value from app.fin_settings where key = 'config'`).Scan(&raw)
	if db.IsNoRows(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return defaultSettings(), nil //nolint:nilerr // unreadable settings: the defaults
	}
	for _, p := range []*perBranch{&s.Approvers.Budget, &s.Approvers.Payroll} {
		if *p == nil {
			*p = perBranch{}
		}
		for _, b := range branches {
			if (*p)[b] == nil {
				(*p)[b] = []string{}
			}
		}
	}
	return s, nil
}

func (m *Module) names(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := m.d.DB.Query(ctx, `
		select a.id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1))
		from app.accounts a left join app.staff_members s on s.account_id = a.id where a.id::text = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func (m *Module) getSettings(w http.ResponseWriter, r *http.Request) error {
	s, err := m.settings(r.Context())
	if err != nil {
		return err
	}
	var ids []string
	for _, p := range []perBranch{s.Approvers.Budget, s.Approvers.Payroll} {
		for _, b := range branches {
			ids = append(ids, p[b]...)
		}
	}
	names, err := m.names(r.Context(), ids)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"settings": s, "names": names})
}

// PUT /finance/settings: admins only (who approves money is the company's call, not the approver's).
func (m *Module) putSettings(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin {
		return httpx.ErrForbidden
	}
	var in Settings
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	clean := func(xs []string, n int) []string {
		out := []string{}
		for _, x := range xs {
			x = strings.TrimSpace(x)
			if x != "" && len(x) <= 60 && !slices.Contains(out, x) && len(out) < n {
				out = append(out, x)
			}
		}
		return out
	}
	s := defaultSettings()
	for _, b := range branches {
		s.Approvers.Budget[b] = clean(in.Approvers.Budget[b], 10)
		s.Approvers.Payroll[b] = clean(in.Approvers.Payroll[b], 10)
		for _, id := range append(slices.Clone(s.Approvers.Budget[b]), s.Approvers.Payroll[b]...) {
			var ok bool
			if err := m.d.DB.QueryRow(r.Context(), `select exists(select 1 from app.staff_members where account_id::text = $1 and active)`, id).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return httpx.BadRequest("an approver is not an active staff member")
			}
		}
	}
	if c := clean(in.BudgetCategories, 30); len(c) > 0 {
		s.BudgetCategories = c
	}
	if c := clean(in.IncomeCategories, 30); len(c) > 0 {
		s.IncomeCategories = c
	}
	if c := clean(in.ExpenseCategories, 30); len(c) > 0 {
		s.ExpenseCategories = c
	}
	old, err := m.settings(r.Context())
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(s)
	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	if _, err := tx.Exec(r.Context(), `
		insert into app.fin_settings (key, value, updated_by) values ('config', $1, $2)
		on conflict (key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`, raw, a.AccountID); err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, a.AccountID, "finance.settings", "finance:settings", map[string]any{"before": old, "after": s}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"settings": s})
}

/* ───────────── Me, inbox, people ───────────── */

func (m *Module) me(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	s, err := m.settings(r.Context())
	if err != nil {
		return err
	}
	// Lists go out as [] rather than null, so the dashboard can count them.
	for _, l := range []*[]string{&a.Teams, &a.Accountant, &a.BudgetApprover, &a.PayrollApprover} {
		if *l == nil {
			*l = []string{}
		}
	}
	return httpx.OK(w, map[string]any{
		"invoicesEnabled": m.d.Config.QPay.Mode != "" && m.d.Config.QPay.Mode != "off",
		"access":          a, "branches": a.seenBranches(), "canRequestBudget": a.canRequestBudget(),
		"budgetCategories": s.BudgetCategories, "incomeCategories": s.IncomeCategories, "expenseCategories": s.ExpenseCategories,
		"approversSet": a.budgetBy["mn"].From != "" && a.budgetBy["kr"].From != "", "budgetApprovers": a.budgetBy,
	})
}

// GET /finance/inbox: what is waiting on the caller (the numbers on the home screen and the Санхүү tab).
func (m *Module) inbox(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	ctx := r.Context()
	out := map[string]int{"toApprove": 0, "toPay": 0, "payrollToApprove": 0, "myOpen": 0, "payrollToPay": 0}
	payIn := a.Accountant
	if a.Admin {
		payIn = branches
	}
	rows, err := m.d.DB.Query(ctx, `select branch, requested_by::text from app.fin_budget_requests where status = 'pending'`)
	if err != nil {
		return err
	}
	pending, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (b BudgetRequest, err error) {
		err = r.Scan(&b.Branch, &b.RequestedBy)
		return b, err
	})
	if err != nil {
		return err
	}
	for _, b := range pending {
		if a.approvesBudget(b) {
			out["toApprove"]++
		}
	}
	var n int
	if err := m.d.DB.QueryRow(ctx, `select count(*) from app.fin_budget_requests where status = 'approved' and branch = any($1) and requested_by::text <> $2`,
		payIn, a.AccountID).Scan(&n); err != nil {
		return err
	}
	out["toPay"] = n
	if err := m.d.DB.QueryRow(ctx, `select count(*) from app.fin_payroll_runs where status = 'draft' and branch = any($1) and calculated_by is distinct from $2::uuid`,
		a.PayrollApprover, a.AccountID).Scan(&n); err != nil {
		return err
	}
	out["payrollToApprove"] = n
	// Payrolls with a pay day that has come and isn't recorded as paid.
	if err := m.d.DB.QueryRow(ctx, `select count(*) from app.fin_payroll_runs r where r.status = 'approved' and r.branch = any($1) and exists (
		select 1 from jsonb_array_elements(r.payouts) with ordinality x(p, n) where (x.p ->> 'on')::date <= $2::date
		and not exists (select 1 from app.fin_payments f where f.payroll_run_id = r.id and f.voided_at is null and (f.payout is null or f.payout = x.n)))`,
		payIn, m.now().In(Zone("mn")).Format("2006-01-02")).Scan(&n); err != nil {
		return err
	}
	out["payrollToPay"] = n
	if err := m.d.DB.QueryRow(ctx, `select count(*) from app.fin_budget_requests where status in ('pending', 'approved') and requested_by::text = $1`, a.AccountID).Scan(&n); err != nil {
		return err
	}
	out["myOpen"] = n
	if mode := m.d.Config.QPay.Mode; mode != "" && mode != "off" && (a.keepsBooks("mn") || a.keepsBooks("kr")) {
		if err := m.d.DB.QueryRow(ctx, `select count(*) from app.qpay_invoices where mode=$1 and paid_at is null and ((currency='MNT' and $2) or (currency='KRW' and $3))`, mode, a.keepsBooks("mn"), a.keepsBooks("kr")).Scan(&n); err != nil {
			return err
		}
		out["unpaidInvoices"] = n
		if (mode == "mock" || mode == "bank") && a.keepsBooks("kr") {
			if err := m.d.DB.QueryRow(ctx, `select count(*) from app.transfer_proofs where status='pending' and mode=$1`, mode).Scan(&n); err != nil {
				return err
			}
			out["pendingProofs"] = n
		}
	}
	return httpx.OK(w, out)
}

// GET /finance/people: active staff, for choosing approvers and linking employees to their dashboard account.
func (m *Module) people(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin && len(a.Accountant) == 0 {
		return httpx.ErrForbidden
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select a.id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), coalesce(a.email, ''),
		       s.teams, s.dashboard_role, s.bitrix_user_id
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and a.deleted_at is null order by 2`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type person struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		Email        string   `json:"email"`
		Teams        []string `json:"teams"`
		Role         string   `json:"role"`
		BitrixUserID *int64   `json:"bitrixUserId"`
	}
	out := []person{}
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.ID, &p.Name, &p.Email, &p.Teams, &p.Role, &p.BitrixUserID); err != nil {
			return err
		}
		if p.Teams == nil {
			p.Teams = []string{}
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"people": out})
}

/* ───────────── Small helpers ───────────── */

// parseMonth reads "YYYY-MM" as the first of that month (a date, no zone).
func parseMonth(s string) (time.Time, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return time.Time{}, httpx.BadRequest("month must look like 2026-11")
	}
	if t.Year() < 2020 || t.Year() > 2100 {
		return time.Time{}, httpx.BadRequest("month is out of range")
	}
	return t, nil
}

func monthKey(t time.Time) string { return t.Format("2006-01") }

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, httpx.BadRequest("dates must look like 2026-11-30")
	}
	return t, nil
}

func validBranch(b string) error {
	if !slices.Contains(branches, b) {
		return httpx.BadRequest(`branch must be "mn" or "kr"`)
	}
	return nil
}

func textIn(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// money keeps two decimals (KRW and MNT have none in practice, USD has cents).
func money(v float64) (float64, error) {
	if v <= 0 || v > 1e12 {
		return 0, httpx.BadRequest("amount must be more than 0")
	}
	return fromCents(cents(v)), nil
}

// Money is kept as numeric(14,2) in Postgres and travels as a JSON number; anything added up in Go is added in whole
// cents, so a total never picks up a float's stray fractions (0.1 + 0.2 ≠ 0.3).
func cents(v float64) int64     { return int64(math.Round(v * 100)) }
func fromCents(c int64) float64 { return float64(c) / 100 }

func validCurrency(c string) error {
	if !slices.Contains(currencies, c) {
		return httpx.BadRequest("currency must be MNT, KRW or USD")
	}
	return nil
}

func conflict(code, msg string) error { return httpx.NewError(http.StatusConflict, code, msg) }

func forbidden(msg string) error { return httpx.NewError(http.StatusForbidden, "forbidden", msg) }

func target(kind string, id any) string { return fmt.Sprintf("finance:%s:%v", kind, id) }
