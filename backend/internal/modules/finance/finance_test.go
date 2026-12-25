package finance_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type staff struct {
	id, tok string
}

// seed adds a staff member with dashboard teams and role (app role consultant, so they may write).
func seed(t *testing.T, env *testutil.Env, appRole auth.StaffRole, dashRole string, teams ...string) staff {
	t.Helper()
	id, _ := env.SeedStaff(t, appRole)
	if teams == nil {
		teams = []string{}
	}
	env.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3 where account_id = $1`, id, dashRole, teams)
	return staff{id, env.Token(t, id)}
}

func call(t *testing.T, env *testutil.Env, s staff, method, path string, body any, want int) map[string]any {
	t.Helper()
	rec := env.Do(t, method, "/admin/v1/finance"+path, s.tok, body)
	if rec.Code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

// The finance tables are only used by this package, so each run starts them empty (the test database is shared).
func clean(t *testing.T, env *testutil.Env) {
	env.Exec(t, `truncate app.fin_payroll_runs, app.fin_contracts, app.fin_timesheets, app.fin_quotas, app.fin_bonus_plans,
		app.fin_pay_rules, app.fin_payments, app.fin_month_closes, app.fin_payroll_history, app.fin_budget_events, app.fin_budget_requests, app.fin_ledger, app.fin_settings, app.fin_mediation_fees, app.fin_employees cascade`)
	env.Exec(t, `delete from app.org_settings where key like 'bonus.%' or key like 'refunds.%'`)
}

func set(t *testing.T, env *testutil.Env, key, value string) {
	t.Helper()
	env.Exec(t, `insert into app.org_settings (key, value) values ($1, $2::jsonb) on conflict (key) do update set value = excluded.value`, key, value)
}

func TestBudgetRequestFlow(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	admin := seed(t, env, auth.RoleAdmin, "admin")
	manager := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	indra := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	accKR := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	accMN := seed(t, env, auth.RoleConsultant, "accountant", "acc_mn")
	consultant := seed(t, env, auth.RoleConsultant, "staff", "d2kr")

	// Only an admin names the approvers.
	settings := map[string]any{"approvers": map[string]any{"budget": map[string]any{"kr": []string{indra.id}, "mn": []string{}}, "payroll": map[string]any{}}}
	call(t, env, indra, "PUT", "/settings", settings, http.StatusForbidden)
	call(t, env, admin, "PUT", "/settings", settings, http.StatusOK)

	// A consultant can't ask for a budget; a manager can.
	req := map[string]any{"category": "event", "title": "Seoul info session", "amount": 450000, "currency": "KRW", "vendor": "Hall Co", "neededBy": "2026-12-20"}
	call(t, env, consultant, "POST", "/budget", req, http.StatusForbidden)
	b := call(t, env, manager, "POST", "/budget", req, http.StatusCreated)
	id := int(b["id"].(float64))
	if b["branch"] != "kr" || b["status"] != "pending" {
		t.Fatalf("new request = %v", b)
	}

	// The Mongolian accountant doesn't see Seoul's request; the requester can't approve it; Индра can.
	call(t, env, accMN, "GET", fmt.Sprintf("/budget/%d", id), nil, http.StatusNotFound)
	call(t, env, manager, "POST", fmt.Sprintf("/budget/%d/approve", id), nil, http.StatusConflict)
	call(t, env, accKR, "POST", fmt.Sprintf("/budget/%d/pay", id), nil, http.StatusConflict) // not approved yet
	inbox := call(t, env, indra, "GET", "/inbox", nil, http.StatusOK)
	if inbox["toApprove"].(float64) != 1 {
		t.Fatalf("Индра's inbox = %v", inbox)
	}
	call(t, env, indra, "POST", fmt.Sprintf("/budget/%d/reject", id), map[string]any{}, http.StatusBadRequest) // needs a reason
	call(t, env, indra, "POST", fmt.Sprintf("/budget/%d/approve", id), map[string]any{"note": "ok"}, http.StatusOK)

	// The Seoul accountant pays it; it shows in the income and expense report.
	paid := call(t, env, accKR, "POST", fmt.Sprintf("/budget/%d/pay", id), map[string]any{"paidAmount": 440000, "paidOn": "2026-12-15", "note": "hall gave a discount"}, http.StatusOK)
	if paid["status"] != "paid" || len(paid["events"].([]any)) != 3 {
		t.Fatalf("paid request = %v", paid)
	}
	rep := call(t, env, accKR, "GET", "/reports/income-expense?from=2026-12-01&to=2026-12-31", nil, http.StatusOK)
	rows := rep["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["amount"].(float64) != 440000 || rows[0].(map[string]any)["source"] != "budget" {
		t.Fatalf("report rows = %v", rows)
	}
	// Each step is in the audit log with who did it.
	var n int
	if err := env.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where target = $1 and actor_id is not null`, fmt.Sprintf("finance:budget:%d", id)).Scan(&n); err != nil || n != 3 {
		t.Fatalf("audit rows = %d %v", n, err)
	}
}

func TestPayrollBonusAndCancellation(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	director := seed(t, env, auth.RoleConsultant, "staff", "mgmt")
	viewer := seed(t, env, auth.RoleViewer, "accountant", "acc_kr")
	// Out of the box a cancelled Seoul contract keeps its bonus (TestBonusRulesPerTeam); here the company takes it back.
	set(t, env, "bonus.rules", `[{"team": "d2kr", "earned": "signed", "cancelled": true, "declined": true}]`)

	emp := call(t, env, acc, "POST", "/employees", map[string]any{"name": "Bat (Seoul)", "branch": "kr", "teams": []string{"d2kr"}}, http.StatusCreated)
	eid := emp["id"].(string)
	call(t, env, viewer, "POST", "/employees", map[string]any{"name": "x", "branch": "kr"}, http.StatusForbidden)

	call(t, env, acc, "POST", "/employees/"+eid+"/pay-rules", map[string]any{"effectiveMonth": "2026-10",
		"rule": map[string]any{"currency": "KRW", "hourlyWage": 10000, "overtimeMultiplier": 1.5, "latePerMinute": 100,
			"deductions": []map[string]any{{"name": "소득세", "pct": 3.3, "base": "gross"}}}}, http.StatusCreated)
	call(t, env, acc, "POST", "/employees/"+eid+"/bonus-plans", map[string]any{"effectiveMonth": "2026-10",
		"plan": map[string]any{"currency": "KRW", "parts": []map[string]any{{"id": "own", "label": "Own students", "basis": "own", "quota": 4, "mode": "marginal",
			"tiers": []map[string]any{{"upToPct": 80, "amount": 50000}, {"upToPct": 100, "amount": 70000}, {"upToPct": nil, "amount": 100000}}}}}}, http.StatusCreated)

	// Five students in October against a quota of 4: 3×50k (25–75%) + 1×70k (100%) + 1×100k (125%) = 320k.
	var ids []int
	for i := 1; i <= 5; i++ {
		c := call(t, env, acc, "POST", "/contracts", map[string]any{"team": "d2kr", "title": fmt.Sprintf("Student %d", i), "employeeId": eid,
			"signedOn": fmt.Sprintf("2026-10-%02d", i+1), "amount": 1500000, "currency": "KRW"}, http.StatusCreated)
		ids = append(ids, int(c["id"].(float64)))
	}
	call(t, env, acc, "PUT", "/timesheets/2026-10", map[string]any{"rows": []map[string]any{{"employeeId": eid, "regularHours": 160, "overtimeHours": 2, "lateMinutes": 10}}}, http.StatusOK)

	oct := call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	line := oct["run"].(map[string]any)["lines"].([]any)[0].(map[string]any)
	// 1,600,000 + 30,000 overtime + 320,000 bonus = 1,950,000 (no fine for being late); 3.3% = 64,350
	if line["bonus"].(float64) != 320000 || line["gross"].(float64) != 1950000 || line["net"].(float64) != 1950000-64350 {
		t.Fatalf("October line = bonus %v gross %v net %v", line["bonus"], line["gross"], line["net"])
	}

	// The approver sees the rule and plan set up before the first payroll.
	if ch := oct["changes"].([]any); len(ch) != 2 || ch[0].(map[string]any)["by"] != acc.id {
		t.Fatalf("October changes = %v", ch)
	}

	// Only the approver (the director, as nobody is named) approves; then the month is locked.
	call(t, env, acc, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusForbidden)
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)
	call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusConflict)
	call(t, env, acc, "PUT", "/timesheets/2026-10", map[string]any{"rows": []map[string]any{{"employeeId": eid, "regularHours": 1}}}, http.StatusConflict)
	call(t, env, acc, "POST", "/employees/"+eid+"/pay-rules", map[string]any{"effectiveMonth": "2026-10", "rule": map[string]any{"currency": "KRW", "hourlyWage": 1}}, http.StatusConflict)

	// A new plan from November doesn't change October's reversal: it re-runs October's own tiers.
	call(t, env, acc, "POST", "/employees/"+eid+"/bonus-plans", map[string]any{"effectiveMonth": "2026-11",
		"plan": map[string]any{"currency": "KRW", "parts": []map[string]any{{"id": "own", "label": "Own", "basis": "own", "quota": 10, "mode": "flat",
			"tiers": []map[string]any{{"upToPct": nil, "amount": 1}}}}}}, http.StatusCreated)

	// One October student cancels in November: 5 → 4 students, the top one (100k) comes off November's pay.
	call(t, env, acc, "PATCH", fmt.Sprintf("/contracts/%d", ids[2]), map[string]any{"cancelledOn": "2026-11-12", "cancelReason": "visa refused"}, http.StatusOK)
	// Cancelling into the approved month is refused.
	call(t, env, acc, "PATCH", fmt.Sprintf("/contracts/%d", ids[3]), map[string]any{"cancelledOn": "2026-10-30"}, http.StatusConflict)
	call(t, env, acc, "PUT", "/timesheets/2026-11", map[string]any{"rows": []map[string]any{{"employeeId": eid, "regularHours": 100}}}, http.StatusOK)
	nov := call(t, env, acc, "POST", "/payroll/kr/2026-11/calculate", nil, http.StatusOK)
	nl := nov["run"].(map[string]any)["lines"].([]any)[0].(map[string]any)
	// November shows only what changed after October was approved: the new plan.
	if ch := nov["changes"].([]any); len(ch) != 1 || ch[0].(map[string]any)["kind"] != "bonusPlan" || ch[0].(map[string]any)["effectiveMonth"] != "2026-11" {
		t.Fatalf("November changes = %v", ch)
	}
	if nl["reversal"].(float64) != -100000 || nl["gross"].(float64) != 1000000-100000 {
		t.Fatalf("November line = reversal %v gross %v reversals %v", nl["reversal"], nl["gross"], nl["reversals"])
	}

	// The October payroll still reads back as approved, unchanged.
	again := call(t, env, director, "GET", "/payroll/kr/2026-10", nil, http.StatusOK)
	if again["run"].(map[string]any)["status"] != "approved" || again["run"].(map[string]any)["lines"].([]any)[0].(map[string]any)["bonus"].(float64) != 320000 {
		t.Fatalf("October changed: %v", again["run"])
	}

	// Approved payroll is an expense in the report.
	rep := call(t, env, acc, "GET", "/reports/income-expense?from=2026-10-01&to=2026-10-31&branch=kr", nil, http.StatusOK)
	var salary, income float64
	for _, r := range rep["rows"].([]any) {
		row := r.(map[string]any)
		if row["source"] == "payroll" {
			salary += row["amount"].(float64)
		}
		if row["source"] == "contract" {
			income += row["amount"].(float64)
		}
	}
	if salary != 1950000 || income != 5*1500000 {
		t.Fatalf("report salary %v income %v", salary, income)
	}

	// Marking October paid records the take-home pay leaving the bank, on the day it was paid.
	call(t, env, acc, "POST", "/payroll/kr/2026-10/paid", map[string]any{"paidOn": "2026-11-10", "method": "bank", "reference": "batch 11"}, http.StatusOK)
	cash := call(t, env, acc, "GET", "/payments?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)
	if rows := cash["rows"].([]any); len(rows) != 1 || rows[0].(map[string]any)["amount"].(float64) != 1949000-64317 ||
		rows[0].(map[string]any)["kind"] != "payroll" || rows[0].(map[string]any)["direction"] != "out" {
		t.Fatalf("payroll payment = %v", rows)
	}

	// The student who cancelled on 12 November takes the fee back out of November's income; October stays as it was.
	nrep := call(t, env, acc, "GET", "/reports/income-expense?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)
	var back []map[string]any
	for _, r := range nrep["rows"].([]any) {
		if row := r.(map[string]any); row["source"] == "contract" {
			back = append(back, row)
		}
	}
	if len(back) != 1 || back[0]["amount"].(float64) != -1500000 || back[0]["date"] != "2026-11-12" || back[0]["direction"] != "income" {
		t.Fatalf("November contract rows = %v", back)
	}

	// Reopening keeps the version that was approved, with who approved it and why it was reopened.
	admin := seed(t, env, auth.RoleAdmin, "admin")
	call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusOK)
	call(t, env, admin, "POST", "/payroll/kr/2026-11/reopen", map[string]any{"note": "hours were wrong"}, http.StatusOK)
	var kept float64
	var approver, reason string
	if err := env.Pool.QueryRow(t.Context(), `select (lines -> 0 ->> 'gross')::float8, approved_by::text, reason from app.fin_payroll_history
		where branch = 'kr' and month = '2026-11-01'`).Scan(&kept, &approver, &reason); err != nil || kept != 900000 || approver != director.id || reason != "hours were wrong" {
		t.Fatalf("kept history = %v %v %q %v", kept, approver, reason, err)
	}
}

func TestOnlyFinancePeopleSeePayroll(t *testing.T) {
	env := testutil.Open(t)
	consultant := seed(t, env, auth.RoleConsultant, "staff", "d2mn")
	accMN := seed(t, env, auth.RoleConsultant, "accountant", "acc_mn")
	call(t, env, consultant, "GET", "/payroll/mn/2026-10", nil, http.StatusForbidden)
	call(t, env, consultant, "GET", "/employees", nil, http.StatusForbidden)
	call(t, env, consultant, "GET", "/budget", nil, http.StatusOK) // their own requests only
	call(t, env, accMN, "GET", "/payroll/kr/2026-10", nil, http.StatusForbidden)
	call(t, env, accMN, "GET", "/payroll/mn/2026-10", nil, http.StatusOK)

	// Someone who sees no branch still gets empty lists, not null (the dashboard counts them).
	me := call(t, env, consultant, "GET", "/me", nil, http.StatusOK)
	if b, ok := me["branches"].([]any); !ok || len(b) != 0 {
		t.Fatalf("branches = %#v, want []", me["branches"])
	}
	if acc, ok := me["access"].(map[string]any)["accountant"].([]any); !ok || len(acc) != 0 {
		t.Fatalf("access.accountant = %#v, want []", me["access"].(map[string]any)["accountant"])
	}
}

// On the demo portal, a sync reads the consultant teams' confirmed (WON) deals as signed contracts.
func TestSyncFromDemoPortal(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	clean(t, env)
	acc := seed(t, env, auth.RoleConsultant, "accountant")
	res := call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	t.Logf("sync: %v", res)
	again := call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	if again["added"].(float64) != 0 {
		t.Fatalf("a second sync added %v again", again["added"])
	}
	list := call(t, env, acc, "GET", "/contracts?from=2020-01-01&to=2100-01-01", nil, http.StatusOK)
	// Seoul deals the demo confirmed without a fee date are held (pending), but still listed.
	if len(list["contracts"].([]any)) != int(res["added"].(float64)+res["pending"].(float64)) {
		t.Fatalf("listed %d, added %v + pending %v", len(list["contracts"].([]any)), res["added"], res["pending"])
	}
}

// fakeFeed stands in for Bitrix24: it answers with the deals the test sets, and keeps what sync asked about.
type fakeFeed struct {
	deals   []finance.DealSignal
	pending []int64
	bonus   []finance.BonusSignal
	fees    []finance.MediationFee
}

func (f *fakeFeed) MediationFees(context.Context) ([]finance.MediationFee, error) { return f.fees, nil }

func (f *fakeFeed) BonusSignals(context.Context, []int64) ([]finance.BonusSignal, error) {
	return f.bonus, nil
}

func (f *fakeFeed) ContractDeals(_ context.Context, _ time.Time, _, pending []int64) ([]finance.DealSignal, error) {
	f.pending = pending
	return f.deals, nil
}

// A Seoul deal that went ahead before the student paid earns no bonus and isn't income until the fee date is filled;
// then it counts from the fee date.
func TestUnpaidFeeIsHeldUntilPaid(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	feed := &fakeFeed{}
	env.App.Finance.SetFeed(feed)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	kst, _ := time.LoadLocation("Asia/Seoul")
	deal := finance.DealSignal{DealID: 9001, CategoryID: 9, Team: "d2kr", Title: "Unpaid student", AssignedTo: 77,
		Amount: 1500000, Currency: "KRW", State: "deferred", At: time.Date(2026, 11, 5, 15, 0, 0, 0, kst)}
	feed.deals = []finance.DealSignal{deal}

	res := call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	if res["pending"].(float64) != 1 || res["added"].(float64) != 0 {
		t.Fatalf("first sync: %v", res)
	}
	income := func(from, to string) float64 {
		rep := call(t, env, acc, "GET", "/reports/income-expense?from="+from+"&to="+to+"&branch=kr", nil, http.StatusOK)
		sum := 0.0
		for _, r := range rep["rows"].([]any) {
			if row := r.(map[string]any); row["source"] == "contract" {
				sum += row["amount"].(float64)
			}
		}
		return sum
	}
	if got := income("2026-11-01", "2026-12-31"); got != 0 {
		t.Fatalf("unpaid fee counted as income: %v", got)
	}
	list := call(t, env, acc, "GET", "/contracts?from=2026-01-01&to=2027-01-01", nil, http.StatusOK)["contracts"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["feePending"] != true {
		t.Fatalf("contract list: %v", list)
	}

	// The next sync asks Bitrix24 about the held deal; it's now paid on 3 Dec.
	deal.State, deal.At = "signed", time.Date(2026, 12, 3, 12, 0, 0, 0, kst)
	feed.deals = []finance.DealSignal{deal}
	res = call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	if len(feed.pending) != 1 || feed.pending[0] != 9001 || res["paid"].(float64) != 1 {
		t.Fatalf("second sync: %v (asked about %v)", res, feed.pending)
	}
	if got := income("2026-11-01", "2026-11-30"); got != 0 {
		t.Fatalf("November income after payment: %v", got)
	}
	if got := income("2026-12-01", "2026-12-31"); got != 1500000 {
		t.Fatalf("December income after payment: %v", got)
	}

	// Syncing again changes nothing.
	res = call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	if res["paid"].(float64) != 0 || res["pending"].(float64) != 0 || res["added"].(float64) != 0 {
		t.Fatalf("third sync: %v", res)
	}
	// A fee changed in Bitrix24 after signing is written to the audit log with what it was.
	deal.Amount = 1200000
	feed.deals = []finance.DealSignal{deal}
	call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	var before float64
	if err := env.Pool.QueryRow(t.Context(), `select (data -> 'before' ->> 'amount')::float8 from app.audit_log
		where action = 'finance.contract.amount' and actor_id = $1`, acc.id).Scan(&before); err != nil || before != 1500000 {
		t.Fatalf("amount change audit = %v %v", before, err)
	}
}

// A Bitrix24 sync never changes a closed month: a late deal counts from the first open day, an amount change shows
// as its own line, and an old deal that turns out unpaid isn't taken back out of the closed month.
func TestSyncKeepsClosedMonths(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	feed := &fakeFeed{}
	env.App.Finance.SetFeed(feed)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	kst, _ := time.LoadLocation("Asia/Seoul")
	a := finance.DealSignal{DealID: 9101, CategoryID: 9, Team: "d2kr", Title: "Student A", AssignedTo: 77,
		Amount: 1000000, Currency: "KRW", State: "signed", At: time.Date(2026, 11, 10, 12, 0, 0, 0, kst)}
	c := finance.DealSignal{DealID: 9103, CategoryID: 9, Team: "d2kr", Title: "Student C", AssignedTo: 77,
		Amount: 300000, Currency: "KRW", State: "signed", At: time.Date(2026, 11, 12, 12, 0, 0, 0, kst)}
	feed.deals = []finance.DealSignal{a, c}
	call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	call(t, env, acc, "POST", "/closes/kr/2026-11", nil, http.StatusOK)

	later := time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	income := func(from, to string) map[string]float64 {
		rep := call(t, env, acc, "GET", "/reports/income-expense?from="+from+"&to="+to+"&branch=kr", nil, http.StatusOK)
		sum := map[string]float64{}
		for _, r := range rep["rows"].([]any) {
			if row := r.(map[string]any); row["source"] == "contract" {
				sum[row["currency"].(string)] += row["amount"].(float64)
			}
		}
		return sum
	}
	check := func(step string, from, to string, want map[string]float64) {
		t.Helper()
		got := income(from, to)
		for cur, v := range want {
			if got[cur] != v {
				t.Fatalf("%s: income %s..%s = %v, want %v", step, from, to, got, want)
			}
		}
		for cur, v := range got {
			if _, ok := want[cur]; !ok && v != 0 {
				t.Fatalf("%s: income %s..%s = %v, want %v", step, from, to, got, want)
			}
		}
	}
	check("closed", "2026-11-01", "2026-11-30", map[string]float64{"KRW": 1300000})

	// A's fee goes up, B reaches the success stage dated in November, and C turns out to be unpaid.
	a.Amount = 1500000
	b := finance.DealSignal{DealID: 9102, CategoryID: 9, Team: "d2kr", Title: "Student B", AssignedTo: 77,
		Amount: 2000000, Currency: "KRW", State: "signed", At: time.Date(2026, 11, 20, 12, 0, 0, 0, kst)}
	c.State = "deferred"
	feed.deals = []finance.DealSignal{a, b, c}
	call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	check("after changes", "2026-11-01", "2026-11-30", map[string]float64{"KRW": 1300000})
	check("after changes", "2026-12-01", later, map[string]float64{"KRW": 2500000})
	list := call(t, env, acc, "GET", "/contracts?from=2026-01-01&to="+later, nil, http.StatusOK)["contracts"].([]any)
	for _, x := range list {
		row := x.(map[string]any)
		if row["title"] == "Student B" && (!strings.HasPrefix(row["signedAt"].(string), "2026-12-01") || !strings.Contains(row["note"].(string), "2026-11-20")) {
			t.Fatalf("late deal = %v", row)
		}
		if row["title"] == "Student C" && row["feePending"] != false {
			t.Fatalf("closed month's deal was held back: %v", row)
		}
	}

	// A's currency changes, then A is cancelled: November still holds, and A comes to nothing overall.
	a.Amount, a.Currency = 1100, "USD"
	feed.deals = []finance.DealSignal{a, b, c}
	call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	check("currency change", "2026-11-01", "2026-11-30", map[string]float64{"KRW": 1300000})
	check("currency change", "2026-12-01", later, map[string]float64{"KRW": 1000000, "USD": 1100})
	a.State, a.StageName, a.At = "cancelled", "Lost", time.Now()
	feed.deals = []finance.DealSignal{a, b, c}
	call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	check("cancelled", "2026-11-01", "2026-11-30", map[string]float64{"KRW": 1300000})
	check("cancelled", "2026-11-01", later, map[string]float64{"KRW": 2300000, "USD": 0})
}

// The cash report lists money that moved, by the day it moved: fees typed in, budget items and payrolls paid.
func TestPaymentsAndCashReport(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	admin := seed(t, env, auth.RoleAdmin, "admin")
	manager := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	acc2 := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	accMN := seed(t, env, auth.RoleConsultant, "accountant", "acc_mn")
	call(t, env, admin, "PUT", "/settings", map[string]any{"approvers": map[string]any{"budget": map[string]any{"kr": []string{admin.id}, "mn": []string{}}, "payroll": map[string]any{}}}, http.StatusOK)

	fee := map[string]any{"branch": "kr", "direction": "in", "kind": "fee", "amount": 500000, "currency": "KRW", "paidOn": "2026-12-03",
		"method": "cash", "reference": "receipt 12", "description": "Bat's fee", "bitrixDealId": 4410}
	call(t, env, accMN, "POST", "/payments", fee, http.StatusForbidden)
	call(t, env, acc, "POST", "/payments", map[string]any{"branch": "kr", "direction": "out", "kind": "budget", "amount": 1, "currency": "KRW", "paidOn": "2026-12-03"}, http.StatusBadRequest)
	id := int(call(t, env, acc, "POST", "/payments", fee, http.StatusCreated)["id"].(float64))

	b := call(t, env, manager, "POST", "/budget", map[string]any{"category": "event", "title": "Hall", "amount": 200000, "currency": "KRW", "vendor": "Hall Co"}, http.StatusCreated)
	bid := int(b["id"].(float64))
	call(t, env, admin, "POST", fmt.Sprintf("/budget/%d/approve", bid), nil, http.StatusOK)
	call(t, env, acc, "POST", fmt.Sprintf("/budget/%d/pay", bid), map[string]any{"paidOn": "2026-12-05", "method": "bank", "reference": "KB 77"}, http.StatusOK)

	cash := call(t, env, acc, "GET", "/payments?from=2026-12-01&to=2026-12-31&branch=kr", nil, http.StatusOK)
	tot := cash["totals"].([]any)
	if len(cash["rows"].([]any)) != 2 || len(tot) != 1 || tot[0].(map[string]any)["in"].(float64) != 500000 ||
		tot[0].(map[string]any)["out"].(float64) != 200000 || tot[0].(map[string]any)["net"].(float64) != 300000 {
		t.Fatalf("cash report = %v", cash)
	}

	// A wrong line is voided by someone else, with a reason, and leaves the totals.
	call(t, env, acc, "POST", fmt.Sprintf("/payments/%d/void", id), map[string]any{"reason": "typo"}, http.StatusConflict)
	call(t, env, acc2, "POST", fmt.Sprintf("/payments/%d/void", id), map[string]any{}, http.StatusBadRequest)
	call(t, env, acc2, "POST", fmt.Sprintf("/payments/%d/void", id), map[string]any{"reason": "recorded twice"}, http.StatusOK)
	cash = call(t, env, acc, "GET", "/payments?from=2026-12-01&to=2026-12-31&branch=kr&voided=1", nil, http.StatusOK)
	if tot := cash["totals"].([]any); len(cash["rows"].([]any)) != 2 || tot[0].(map[string]any)["in"].(float64) != 0 {
		t.Fatalf("after void = %v", cash)
	}
}

func TestMonthClose(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	admin := seed(t, env, auth.RoleAdmin, "admin")
	manager := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	acc2 := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	accMN := seed(t, env, auth.RoleConsultant, "accountant", "acc_mn")
	call(t, env, admin, "PUT", "/settings", map[string]any{"approvers": map[string]any{"budget": map[string]any{}, "payroll": map[string]any{"kr": []string{acc2.id}, "mn": []string{}}}}, http.StatusOK)
	call(t, env, acc, "POST", "/employees", map[string]any{"name": "Bat", "branch": "kr"}, http.StatusCreated)

	pay := func(on string) map[string]any {
		return map[string]any{"branch": "kr", "direction": "in", "kind": "fee", "amount": 100000, "currency": "KRW", "paidOn": on, "method": "bank"}
	}
	p1 := int(call(t, env, acc, "POST", "/payments", pay("2026-11-20"), http.StatusCreated)["id"].(float64))
	l1 := int(call(t, env, acc, "POST", "/ledger", map[string]any{"branch": "kr", "onDate": "2026-11-10", "direction": "expense", "category": "rent",
		"amount": 50000, "currency": "KRW", "description": "Rent"}, http.StatusCreated)["id"].(float64))

	// The branch's accountant closes an ended month; others can't, and not one still running.
	call(t, env, accMN, "POST", "/closes/kr/2026-11", nil, http.StatusForbidden)
	call(t, env, manager, "POST", "/closes/kr/2026-11", nil, http.StatusForbidden)
	call(t, env, acc, "POST", "/closes/kr/2026-12", nil, http.StatusConflict)

	// November's payroll is approved before November closes, because a closed month's payroll can't be calculated.
	call(t, env, acc, "POST", "/closes/kr/2026-11", nil, http.StatusConflict)
	call(t, env, acc, "POST", "/payroll/kr/2026-11/calculate", nil, http.StatusOK)
	call(t, env, acc, "POST", "/closes/kr/2026-11", nil, http.StatusConflict)
	call(t, env, acc2, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusOK)
	call(t, env, acc, "POST", "/closes/kr/2026-11", nil, http.StatusOK)
	call(t, env, acc, "POST", "/closes/kr/2026-10", nil, http.StatusConflict) // already closed with November
	got := call(t, env, acc, "GET", "/closes", nil, http.StatusOK)["closes"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["closedThrough"] != "2026-11" || got[0].(map[string]any)["canReopen"] != false {
		t.Fatalf("closes = %v", got)
	}

	// Nothing in November is voided or recalculated now.
	call(t, env, acc2, "POST", fmt.Sprintf("/payments/%d/void", p1), map[string]any{"reason": "typo"}, http.StatusConflict)
	call(t, env, acc2, "POST", fmt.Sprintf("/ledger/%d/void", l1), nil, http.StatusConflict)
	call(t, env, acc, "POST", "/payroll/kr/2026-11/calculate", nil, http.StatusConflict)

	// Money for November that arrives late goes on 1 December, keeping its date in the note.
	call(t, env, acc, "POST", "/payments", pay("2026-11-25"), http.StatusCreated)
	if on := call(t, env, acc, "POST", "/ledger", map[string]any{"branch": "kr", "onDate": "2026-11-28", "direction": "expense", "category": "rent",
		"amount": 1000, "currency": "KRW", "description": "Late bill"}, http.StatusCreated)["onDate"]; on != "2026-12-01" {
		t.Fatalf("late ledger line dated %v", on)
	}
	dec := call(t, env, acc, "GET", "/payments?from=2026-12-01&to=2026-12-31&branch=kr", nil, http.StatusOK)["rows"].([]any)
	if len(dec) != 1 || dec[0].(map[string]any)["paidOn"] != "2026-12-01" || !strings.Contains(dec[0].(map[string]any)["note"].(string), "2026-11-25") {
		t.Fatalf("December payments = %v", dec)
	}
	nov := call(t, env, acc, "GET", "/payments?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)["rows"].([]any)
	if len(nov) != 1 {
		t.Fatalf("November changed after closing: %v", nov)
	}

	// Only an admin reopens, with a reason, and only the newest closed month.
	call(t, env, acc, "POST", "/closes/kr/2026-11/reopen", map[string]any{"reason": "bank fee missing"}, http.StatusForbidden)
	call(t, env, admin, "POST", "/closes/kr/2026-11/reopen", map[string]any{}, http.StatusBadRequest)
	call(t, env, admin, "POST", "/closes/kr/2026-10/reopen", map[string]any{"reason": "x"}, http.StatusConflict)
	call(t, env, admin, "POST", "/closes/kr/2026-11/reopen", map[string]any{"reason": "bank fee missing"}, http.StatusOK)
	call(t, env, acc2, "POST", fmt.Sprintf("/payments/%d/void", p1), map[string]any{"reason": "typo"}, http.StatusOK)

	// A payroll sent back to draft keeps the month open.
	call(t, env, admin, "POST", "/payroll/kr/2026-11/reopen", map[string]any{"note": "hours were wrong"}, http.StatusOK)
	call(t, env, acc, "POST", "/closes/kr/2026-11", nil, http.StatusConflict)

	var n int
	if err := env.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where target = 'finance:month:kr:2026-11' and actor_id::text = any($1)`,
		[]string{acc.id, admin.id}).Scan(&n); err != nil || n != 2 {
		t.Fatalf("audit rows = %d %v", n, err)
	}
}

// Totals are added in whole cents, so 0.10 + 0.20 is 0.30, not 0.30000000000000004.
func TestTotalsAddUpInCents(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	for _, a := range []float64{0.1, 0.2} {
		call(t, env, acc, "POST", "/payments", map[string]any{"branch": "kr", "direction": "in", "kind": "other", "amount": a, "currency": "USD", "paidOn": "2026-11-03", "method": "bank"}, http.StatusCreated)
		call(t, env, acc, "POST", "/ledger", map[string]any{"branch": "kr", "onDate": "2026-11-03", "direction": "income", "category": "other", "amount": a, "currency": "USD"}, http.StatusCreated)
	}
	tot := call(t, env, acc, "GET", "/payments?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)["totals"].([]any)[0].(map[string]any)
	sum := call(t, env, acc, "GET", "/reports/income-expense?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)["summary"].([]any)[0].(map[string]any)
	if tot["in"].(float64) != 0.3 || sum["income"].(float64) != 0.3 {
		t.Fatalf("cash in %v, income %v", tot["in"], sum["income"])
	}
}

// Nobody approves what they set up themselves: their own budget request, a payroll they calculated, or their own pay record.
func TestDutiesAreSeparated(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	admin := seed(t, env, auth.RoleAdmin, "admin")
	indra := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	acc2 := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	director := seed(t, env, auth.RoleConsultant, "staff", "mgmt")

	call(t, env, admin, "PUT", "/settings", map[string]any{"approvers": map[string]any{"budget": map[string]any{"kr": []string{indra.id}, "mn": []string{}}, "payroll": map[string]any{}}}, http.StatusOK)

	// An admin's own budget request needs someone else to approve and pay it, and it can't be paid above what was approved.
	b := call(t, env, admin, "POST", "/budget", map[string]any{"branch": "kr", "category": "event", "title": "Fair stand", "amount": 450000, "currency": "KRW", "neededBy": "2026-12-20"}, http.StatusCreated)
	id := int(b["id"].(float64))
	call(t, env, admin, "POST", fmt.Sprintf("/budget/%d/approve", id), nil, http.StatusConflict)
	call(t, env, indra, "POST", fmt.Sprintf("/budget/%d/approve", id), nil, http.StatusOK)
	if inbox := call(t, env, admin, "GET", "/inbox", nil, http.StatusOK); inbox["toPay"].(float64) != 0 {
		t.Fatalf("admin's inbox counts their own request to pay: %v", inbox)
	}
	call(t, env, admin, "POST", fmt.Sprintf("/budget/%d/pay", id), nil, http.StatusConflict)
	call(t, env, acc, "POST", fmt.Sprintf("/budget/%d/pay", id), map[string]any{"paidAmount": 460000}, http.StatusConflict)
	call(t, env, acc, "POST", fmt.Sprintf("/budget/%d/pay", id), map[string]any{"paidAmount": 400000}, http.StatusBadRequest) // less needs a reason
	call(t, env, acc, "POST", fmt.Sprintf("/budget/%d/pay", id), map[string]any{"paidAmount": 450000}, http.StatusOK)

	// Whoever calculated a payroll can't approve it, even as an admin; the director (the approver by default) can.
	call(t, env, admin, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	run := call(t, env, admin, "GET", "/payroll/kr/2026-10", nil, http.StatusOK)
	if run["can"].(map[string]any)["approve"] != false {
		t.Fatalf("the calculator is offered approve: %v", run["can"])
	}
	call(t, env, admin, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusConflict)
	if inbox := call(t, env, director, "GET", "/inbox", nil, http.StatusOK); inbox["payrollToApprove"].(float64) != 1 {
		t.Fatalf("director's inbox = %v", inbox)
	}
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)

	// An accountant can't set up or change their own pay record; a colleague can.
	call(t, env, acc, "POST", "/employees", map[string]any{"name": "Me", "branch": "kr", "accountId": acc.id}, http.StatusForbidden)
	mine := call(t, env, acc2, "POST", "/employees", map[string]any{"name": "Acc (Seoul)", "branch": "kr", "accountId": acc.id}, http.StatusCreated)["id"].(string)
	rule := map[string]any{"effectiveMonth": "2026-11", "rule": map[string]any{"currency": "KRW", "hourlyWage": 12000}}
	call(t, env, acc, "POST", "/employees/"+mine+"/pay-rules", rule, http.StatusForbidden)
	call(t, env, acc, "PATCH", "/employees/"+mine, map[string]any{"position": "Head"}, http.StatusForbidden)
	call(t, env, acc, "PUT", "/timesheets/2026-11", map[string]any{"rows": []map[string]any{{"employeeId": mine, "regularHours": 200}}}, http.StatusForbidden)
	call(t, env, acc2, "POST", "/employees/"+mine+"/pay-rules", rule, http.StatusCreated)

	// Nor can they link someone else's record to their own account.
	other := call(t, env, acc, "POST", "/employees", map[string]any{"name": "Bat", "branch": "kr"}, http.StatusCreated)["id"].(string)
	call(t, env, acc, "PATCH", "/employees/"+other, map[string]any{"accountId": acc.id}, http.StatusForbidden)

	// A record linked only by their Bitrix24 user is their own too, since that is what credits contracts to it.
	env.Exec(t, `update app.staff_members set bitrix_user_id = 4242 where account_id = $1`, acc.id)
	call(t, env, acc, "POST", "/employees", map[string]any{"name": "Me again", "branch": "kr", "bitrixUserId": 4242}, http.StatusForbidden)
	call(t, env, acc, "PATCH", "/employees/"+other, map[string]any{"bitrixUserId": 4242}, http.StatusForbidden)
	byBitrix := call(t, env, acc2, "POST", "/employees", map[string]any{"name": "Acc by Bitrix", "branch": "kr", "bitrixUserId": 4242}, http.StatusCreated)["id"].(string)
	call(t, env, acc, "POST", "/employees/"+byBitrix+"/pay-rules", rule, http.StatusForbidden)
	call(t, env, acc, "PATCH", "/employees/"+byBitrix, map[string]any{"position": "Head"}, http.StatusForbidden)

	// One pay record per Bitrix24 user.
	call(t, env, acc2, "POST", "/employees", map[string]any{"name": "Twin", "branch": "kr", "bitrixUserId": 4242}, http.StatusConflict)
	call(t, env, acc2, "PATCH", "/employees/"+other, map[string]any{"bitrixUserId": 4242}, http.StatusConflict)
}

// A search finds a contract in any month by its code (or part of it), the student's name or the deal's number.
func TestContractSearch(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	env.Exec(t, `delete from app.contract_app_documents where deal_id = 987654`)
	env.Exec(t, `insert into app.fin_contracts (source, bitrix_deal_id, category_id, team, title, signed_at)
		values ('bitrix', 987654, 9, 'd2kr', 'Searchable Student', '2025-03-02')`)
	env.Exec(t, `insert into app.contract_app_documents (deal_id, template_id, title, pdf_key, pdf_sha256, token, code)
		values (987654, '53', 'Гэрээ D2KR2509-000042', 'k', 'h', 'search-test-token', 'D2KR2509-000042')`)
	for _, q := range []string{"D2KR2509-0000", "d2kr2509-000042", "searchable", "987654"} {
		list := call(t, env, acc, "GET", "/contracts?q="+url.QueryEscape(q), nil, http.StatusOK)["contracts"].([]any)
		if len(list) != 1 || list[0].(map[string]any)["code"] != "D2KR2509-000042" {
			t.Fatalf("search %q: %v", q, list)
		}
	}
	if list := call(t, env, acc, "GET", "/contracts?q=D2MN", nil, http.StatusOK)["contracts"].([]any); len(list) != 0 {
		t.Fatalf("D2MN found %v", list)
	}
}

// payTeam: an accountant, another one, the director, an admin and one Seoul employee on 10,000 an hour.
func payTeam(t *testing.T, env *testutil.Env) (acc, acc2, director, admin staff, eid string) {
	t.Helper()
	clean(t, env)
	acc = seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	acc2 = seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	director = seed(t, env, auth.RoleConsultant, "staff", "mgmt")
	admin = seed(t, env, auth.RoleAdmin, "admin")
	eid = call(t, env, acc, "POST", "/employees", map[string]any{"name": "Bat", "branch": "kr", "teams": []string{"d2kr"}}, http.StatusCreated)["id"].(string)
	call(t, env, acc, "POST", "/employees/"+eid+"/pay-rules", map[string]any{"effectiveMonth": "2026-09", "rule": map[string]any{"currency": "KRW", "hourlyWage": 10000}}, http.StatusCreated)
	return
}

func setHours(t *testing.T, env *testutil.Env, s staff, eid, month string, hours float64, deduct int) {
	t.Helper()
	call(t, env, s, "PUT", "/timesheets/"+month, map[string]any{"rows": []map[string]any{{"employeeId": eid, "regularHours": hours, "otherDeductions": deduct}}}, http.StatusOK)
}

func firstLine(answer map[string]any) map[string]any {
	return answer["run"].(map[string]any)["lines"].([]any)[0].(map[string]any)
}

func errCode(t *testing.T, answer map[string]any) string {
	t.Helper()
	e, ok := answer["error"].(map[string]any)
	if !ok {
		t.Fatalf("not an error: %v", answer)
	}
	return e["code"].(string)
}

// Approving locks the numbers on screen, so it is refused once hours change or someone calculates again.
func TestApproveNeedsAnUpToDateCalculation(t *testing.T) {
	env := testutil.Open(t)
	acc, _, director, _, eid := payTeam(t, env)
	setHours(t, env, acc, eid, "2026-10", 100, 0)
	first := call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	if first["stale"] != false {
		t.Fatalf("fresh calculation is stale")
	}
	// A new job title doesn't change anyone's pay.
	call(t, env, acc, "PATCH", "/employees/"+eid, map[string]any{"position": "Senior"}, http.StatusOK)
	if got := call(t, env, director, "GET", "/payroll/kr/2026-10", nil, http.StatusOK); got["stale"] != false || got["can"].(map[string]any)["approve"] != true {
		t.Fatalf("after a new title: stale %v can %v", got["stale"], got["can"])
	}

	setHours(t, env, acc, eid, "2026-10", 120, 0)
	if got := call(t, env, director, "GET", "/payroll/kr/2026-10", nil, http.StatusOK); got["stale"] != true || got["can"].(map[string]any)["approve"] != false {
		t.Fatalf("after new hours: stale %v can %v", got["stale"], got["can"])
	}
	if code := errCode(t, call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusConflict)); code != "stale_calculation" {
		t.Fatalf("code = %s", code)
	}

	second := call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	seen := func(a map[string]any) map[string]any {
		return map[string]any{"calculatedAt": a["run"].(map[string]any)["calculatedAt"]}
	}
	if code := errCode(t, call(t, env, director, "POST", "/payroll/kr/2026-10/approve", seen(first), http.StatusConflict)); code != "recalculated" {
		t.Fatalf("code = %s", code)
	}
	done := call(t, env, director, "POST", "/payroll/kr/2026-10/approve", seen(second), http.StatusOK)
	if firstLine(done)["net"].(float64) != 1_200_000 {
		t.Fatalf("approved %v", firstLine(done)["net"])
	}
}

// Someone who earns less than is taken off gets nothing, and the rest comes off their next payroll, even after they leave.
func TestNegativePayComesOffTheNextPayroll(t *testing.T) {
	env := testutil.Open(t)
	acc, _, director, admin, eid := payTeam(t, env)
	other := call(t, env, acc, "POST", "/employees", map[string]any{"name": "Zaya", "branch": "kr"}, http.StatusCreated)["id"].(string)
	call(t, env, acc, "POST", "/employees/"+other+"/pay-rules", map[string]any{"effectiveMonth": "2026-09", "rule": map[string]any{"currency": "KRW", "hourlyWage": 10000}}, http.StatusCreated)
	setHours(t, env, acc, eid, "2026-10", 1, 60000) // 10,000 − 60,000
	setHours(t, env, acc, other, "2026-10", 100, 0)
	oct := call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	if l := firstLine(oct); l["net"].(float64) != 0 || l["carriedOut"].(float64) != 50000 {
		t.Fatalf("October = %v", l)
	}

	// November's draft was worked out before October was approved, so it has to be calculated again.
	setHours(t, env, acc, eid, "2026-11", 2, 0)
	call(t, env, acc, "POST", "/payroll/kr/2026-11/calculate", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusConflict)

	// The colleague's million is paid in full.
	paid := call(t, env, acc, "POST", "/payroll/kr/2026-10/paid", map[string]any{"paidOn": "2026-11-10", "method": "bank"}, http.StatusOK)
	if paid["run"].(map[string]any)["status"] != "paid" {
		t.Fatalf("status = %v", paid["run"])
	}
	cash := call(t, env, acc, "GET", "/payments?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)["rows"].([]any)
	if len(cash) != 1 || cash[0].(map[string]any)["amount"].(float64) != 1_000_000 {
		t.Fatalf("payments = %v", cash)
	}

	call(t, env, acc, "PATCH", "/employees/"+eid, map[string]any{"active": false}, http.StatusOK)
	nov := call(t, env, acc, "POST", "/payroll/kr/2026-11/calculate", nil, http.StatusOK)
	if l := firstLine(nov); l["carriedIn"].(float64) != -50000 || l["carriedOut"].(float64) != 30000 {
		t.Fatalf("November = %v", l)
	}
	call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusOK)
	dec := call(t, env, acc, "POST", "/payroll/kr/2026-12/calculate", nil, http.StatusOK)
	if l := firstLine(dec); l["name"] != "Bat" || l["carriedIn"].(float64) != -30000 || l["carriedOut"].(float64) != 30000 {
		t.Fatalf("December = %v", l)
	}

	// An earlier month can't leave something owing to a month that is already settled.
	call(t, env, admin, "POST", "/payroll/kr/2026-11/reopen", map[string]any{"note": "wrong"}, http.StatusOK)
	call(t, env, acc, "POST", "/payroll/kr/2026-12/calculate", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-12/approve", nil, http.StatusOK)
	if code := errCode(t, call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusConflict)); code != "later_month_approved" {
		t.Fatalf("code = %s", code)
	}
}

// December approved before November has already taken October's debt: November can't take it again.
func TestCarriedPayIsTakenOnceOutOfOrder(t *testing.T) {
	env := testutil.Open(t)
	acc, _, director, admin, eid := payTeam(t, env)
	setHours(t, env, acc, eid, "2026-10", 1, 60000) // owes 50,000
	setHours(t, env, acc, eid, "2026-11", 100, 0)
	setHours(t, env, acc, eid, "2026-12", 100, 0)
	carried := func(month string) float64 {
		return firstLine(call(t, env, acc, "POST", "/payroll/kr/"+month+"/calculate", nil, http.StatusOK))["carriedIn"].(float64)
	}
	carried("2026-10")
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)
	if got := carried("2026-12"); got != -50000 {
		t.Fatalf("December carries %v", got)
	}
	call(t, env, director, "POST", "/payroll/kr/2026-12/approve", nil, http.StatusOK)
	carried("2026-11")
	if code := errCode(t, call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusConflict)); code != "later_month_approved" {
		t.Fatalf("code = %s", code)
	}

	call(t, env, admin, "POST", "/payroll/kr/2026-12/reopen", map[string]any{"note": "November first"}, http.StatusOK)
	if got := carried("2026-11"); got != -50000 {
		t.Fatalf("November carries %v", got)
	}
	call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusOK)
	if got := carried("2026-12"); got != 0 {
		t.Fatalf("December still carries %v", got)
	}
}

// The form sends every field, so only the ones that change are held to the approved month.
func TestCancelAContractFromAnApprovedMonth(t *testing.T) {
	env := testutil.Open(t)
	acc, acc2, director, _, eid := payTeam(t, env)
	c := call(t, env, acc, "POST", "/contracts", map[string]any{"team": "d2kr", "title": "Student", "employeeId": eid, "signedOn": "2026-10-05", "amount": 1, "currency": "KRW"}, http.StatusCreated)
	path := fmt.Sprintf("/contracts/%d", int(c["id"].(float64)))
	call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)

	form := map[string]any{"employeeId": eid, "excluded": false, "note": "", "cancelledOn": "2026-11-12", "cancelReason": "visa refused"}
	if got := call(t, env, acc, "PATCH", path, form, http.StatusOK); got["cancelReason"] != "visa refused" || got["cancelledAt"] == nil {
		t.Fatalf("cancelled = %v", got)
	}
	// Who it is credited to is still settled, and so is a day inside the approved month.
	form["excluded"] = true
	call(t, env, acc, "PATCH", path, form, http.StatusConflict)
	form["excluded"], form["cancelledOn"] = false, "2026-10-20"
	call(t, env, acc, "PATCH", path, form, http.StatusConflict)

	// Once November is approved too, a note can still be written, but the cancellation stays.
	call(t, env, acc2, "POST", "/payroll/kr/2026-11/calculate", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-11/approve", nil, http.StatusOK)
	form["cancelledOn"], form["note"] = "2026-11-12", "called the family"
	if got := call(t, env, acc, "PATCH", path, form, http.StatusOK); got["note"] != "called the family" {
		t.Fatalf("note = %v", got)
	}
	form["cancelledOn"] = ""
	call(t, env, acc, "PATCH", path, form, http.StatusConflict)
}

// Voiding a payroll's payment takes the payroll back to approved, so it can be paid again.
func TestVoidedPayrollCanBePaidAgain(t *testing.T) {
	env := testutil.Open(t)
	acc, acc2, director, admin, eid := payTeam(t, env)
	usd := call(t, env, acc, "POST", "/employees", map[string]any{"name": "Zaya", "branch": "kr"}, http.StatusCreated)["id"].(string)
	call(t, env, acc, "POST", "/employees/"+usd+"/pay-rules", map[string]any{"effectiveMonth": "2026-09", "rule": map[string]any{"currency": "USD", "monthlyBase": 700}}, http.StatusCreated)
	setHours(t, env, acc, eid, "2026-10", 100, 0)
	call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)
	pay := map[string]any{"paidOn": "2026-11-10", "method": "bank"}
	call(t, env, acc, "POST", "/payroll/kr/2026-10/paid", pay, http.StatusOK)
	call(t, env, acc, "POST", "/payroll/kr/2026-10/paid", pay, http.StatusConflict)

	list := func() []any {
		return call(t, env, acc, "GET", "/payments?from=2026-11-01&to=2026-11-30&branch=kr", nil, http.StatusOK)["rows"].([]any)
	}
	var won int
	for _, p := range list() {
		if p.(map[string]any)["currency"] == "KRW" {
			won = int(p.(map[string]any)["id"].(float64))
		}
	}
	call(t, env, acc2, "POST", fmt.Sprintf("/payments/%d/void", won), map[string]any{"reason": "bank sent it back"}, http.StatusOK)
	run := call(t, env, acc, "GET", "/payroll/kr/2026-10", nil, http.StatusOK)
	if r := run["run"].(map[string]any); r["status"] != "approved" || r["paidAt"] != nil || run["can"].(map[string]any)["paid"] != true {
		t.Fatalf("after void = %v %v", r["status"], run["can"])
	}
	// Only the won is left to pay; the dollars already left the bank, so the payroll can't be reopened under them.
	if due := run["toPay"].([]any); len(due) != 1 || due[0].(map[string]any)["currency"] != "KRW" || due[0].(map[string]any)["amount"].(float64) != 1_000_000 {
		t.Fatalf("to pay = %v", due)
	}
	if code := errCode(t, call(t, env, admin, "POST", "/payroll/kr/2026-10/reopen", map[string]any{"note": "x"}, http.StatusConflict)); code != "partly_paid" {
		t.Fatalf("code = %s", code)
	}
	call(t, env, acc, "POST", "/payroll/kr/2026-10/paid", pay, http.StatusOK)
	if rows := list(); len(rows) != 2 {
		t.Fatalf("payments = %v", rows)
	}
}

// Mongolia's D2 bonus counts in the month the visa is approved; Seoul's counts at signing and is taken back when the
// student was accepted and enrols nowhere, unless the accountant keeps it. Income stays with the signing either way.
func TestD2BonusRules(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	feed := &fakeFeed{}
	env.App.Finance.SetFeed(feed)
	acc := seed(t, env, auth.RoleConsultant, "accountant")
	director := seed(t, env, auth.RoleConsultant, "staff", "mgmt")
	person := func(name, branch, team, currency string, bitrix int64) {
		t.Helper()
		e := call(t, env, acc, "POST", "/employees", map[string]any{"name": name, "branch": branch, "teams": []string{team}, "bitrixUserId": bitrix}, http.StatusCreated)
		call(t, env, acc, "POST", "/employees/"+e["id"].(string)+"/pay-rules", map[string]any{"effectiveMonth": "2026-09",
			"rule": map[string]any{"currency": currency, "monthlyBase": 1000000, "deductions": []any{}}}, http.StatusCreated)
		call(t, env, acc, "POST", "/employees/"+e["id"].(string)+"/bonus-plans", map[string]any{"effectiveMonth": "2026-09",
			"plan": map[string]any{"currency": currency, "parts": []map[string]any{{"id": "own", "label": "Own", "basis": "own", "quota": 10, "mode": "flat",
				"tiers": []map[string]any{{"upToPct": nil, "amount": 50000}}}}}}, http.StatusCreated)
	}
	person("Test UB", "mn", "d2mn", "MNT", 501)
	person("Test Seoul", "kr", "d2kr", "KRW", 502)
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.UTC) }
	feed.deals = []finance.DealSignal{
		{DealID: 9101, CategoryID: 7, Team: "d2mn", Title: "Visa student", AssignedTo: 501, Amount: 1000, Currency: "MNT", State: "signed", At: day(10, 5)},
		{DealID: 9102, CategoryID: 9, Team: "d2kr", Title: "Enrols nowhere", AssignedTo: 502, Amount: 2000, Currency: "KRW", State: "signed", At: day(10, 6)},
	}
	pay := func(branch, month string) (bonus, reversal float64) {
		t.Helper()
		run := call(t, env, acc, "POST", "/payroll/"+branch+"/"+month+"/calculate", nil, http.StatusOK)
		l := run["run"].(map[string]any)["lines"].([]any)[0].(map[string]any)
		return l["bonus"].(float64), l["reversal"].(float64)
	}
	check := func(what, branch, month string, bonus, reversal float64) {
		t.Helper()
		if b, r := pay(branch, month); b != bonus || r != reversal {
			t.Fatalf("%s: %s %s bonus %v reversal %v, want %v %v", what, branch, month, b, r, bonus, reversal)
		}
	}
	check("before the visa", "mn", "2026-10", 0, 0)
	check("signed in Seoul", "kr", "2026-10", 50000, 0)
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)

	// The visa comes in November, and the Seoul student turns every offer down on a day of the approved October.
	visa, lost := day(11, 20), day(10, 30)
	feed.bonus = []finance.BonusSignal{{DealID: 9101, VisaAt: &visa}, {DealID: 9102, LostAt: &lost, LostReason: "Gachon"}}
	res := call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
	if res["earned"].(float64) != 1 || res["lost"].(float64) != 1 {
		t.Fatalf("sync: %v", res)
	}
	check("still nothing for October", "mn", "2026-10", 0, 0)
	check("the visa's month", "mn", "2026-11", 50000, 0)
	check("taken back in the first open month", "kr", "2026-11", 0, -50000)
	if res := call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK); res["earned"].(float64) != 0 || res["lost"].(float64) != 0 {
		t.Fatalf("a second sync: %v", res)
	}

	var id int
	for _, c := range call(t, env, acc, "GET", "/contracts?from=2026-10-01&to=2026-12-31", nil, http.StatusOK)["contracts"].([]any) {
		c := c.(map[string]any)
		if c["team"] == "d2kr" {
			id = int(c["id"].(float64))
			if c["bonusBasis"] != "signed" || c["bonusLostReason"] != "Gachon" || c["cancelledAt"] != nil {
				t.Fatalf("contract: %v", c)
			}
		}
	}
	rep := call(t, env, acc, "GET", "/reports/income-expense?from=2026-10-01&to=2026-11-30&branch=kr", nil, http.StatusOK)
	income := 0.0
	for _, r := range rep["rows"].([]any) {
		if r := r.(map[string]any); r["source"] == "contract" {
			income += r["amount"].(float64)
		}
	}
	if income != 2000 {
		t.Fatalf("income moved with the bonus: %v", income)
	}

	// The accountant keeps it; then the student enrols after all, and there is nothing to keep.
	call(t, env, acc, "PATCH", fmt.Sprintf("/contracts/%d", id), map[string]any{"bonusKept": true}, http.StatusOK)
	check("kept", "kr", "2026-11", 0, 0)
	call(t, env, acc, "PATCH", fmt.Sprintf("/contracts/%d", id), map[string]any{"bonusKept": false}, http.StatusOK)
	check("not kept", "kr", "2026-11", 0, -50000)
	feed.bonus = feed.bonus[:1]
	check("enrolled after all", "kr", "2026-11", 0, 0)
	call(t, env, acc, "PATCH", fmt.Sprintf("/contracts/%d", id), map[string]any{"bonusKept": true}, http.StatusBadRequest)

	// Once November is approved, the visa's bonus stays paid even if the answer is taken away.
	pay("mn", "2026-11")
	call(t, env, director, "POST", "/payroll/mn/2026-11/approve", nil, http.StatusOK)
	feed.bonus = nil
	check("already paid", "mn", "2026-12", 0, 0)
}

// Each team's rule says when its bonus is earned and what takes it back: Seoul's stays when a contract is cancelled,
// D4's waits for the visa, and "paid" waits for the mediation fee. A changed rule leaves the contracts there are alone.
func TestBonusRulesPerTeam(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	feed := &fakeFeed{}
	env.App.Finance.SetFeed(feed)
	acc := seed(t, env, auth.RoleConsultant, "accountant")
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.UTC) }
	seoul := finance.DealSignal{DealID: 9201, CategoryID: 9, Team: "d2kr", Title: "Cancelled", Amount: 2000, Currency: "KRW", State: "signed", At: day(10, 6)}
	d4 := finance.DealSignal{DealID: 9202, CategoryID: 5, Team: "d4mn", Title: "Visa", Amount: 330000, Currency: "MNT", State: "signed", At: day(10, 6)}
	feed.deals = []finance.DealSignal{seoul, d4}
	contract := func(deal int64) map[string]any {
		t.Helper()
		call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
		for _, c := range call(t, env, acc, "GET", "/contracts?from=2026-10-01&to=2026-12-31", nil, http.StatusOK)["contracts"].([]any) {
			if c := c.(map[string]any); c["bitrixDealId"].(float64) == float64(deal) {
				return c
			}
		}
		t.Fatalf("deal %d isn't there", deal)
		return nil
	}
	if c := contract(9202); c["bonusBasis"] != "visa" || c["bonusAt"] != nil {
		t.Fatalf("D4 before the visa: %v", c)
	}
	visa, gone := day(11, 3), day(11, 20)
	feed.bonus = []finance.BonusSignal{{DealID: 9202, VisaAt: &visa}}
	if c := contract(9202); c["bonusAt"] == nil {
		t.Fatalf("D4 after the visa: %v", c)
	}
	seoul.State, seoul.At, seoul.StageName = "cancelled", gone, "Lost"
	d4.State, d4.At = "cancelled", gone
	feed.deals = []finance.DealSignal{seoul, d4}
	if c := contract(9201); c["cancelledAt"] == nil || c["bonusOnCancel"] != false {
		t.Fatalf("a cancelled Seoul contract: %v", c)
	}
	if c := contract(9202); c["bonusOnCancel"] != true {
		t.Fatalf("a cancelled D4 contract: %v", c)
	}
	// Cancelled first, and only then they turned every offer down: that one case still takes it back.
	feed.bonus = []finance.BonusSignal{{DealID: 9201, LostAt: &gone, LostReason: "Gachon"}}
	if c := contract(9201); c["bonusLostAt"] == nil {
		t.Fatalf("turned every offer down after the cancellation: %v", c)
	}

	set(t, env, "bonus.rules", `[{"team": "d4mn", "earned": "paid", "cancelled": false, "declined": false}]`)
	later := finance.DealSignal{DealID: 9203, CategoryID: 5, Team: "d4mn", Title: "Pays", Amount: 330000, Currency: "MNT", State: "signed", At: day(11, 6)}
	feed.deals = append(feed.deals, later)
	if c := contract(9203); c["bonusBasis"] != "paid" || c["bonusAt"] != nil {
		t.Fatalf("a new contract after the change: %v", c)
	}
	if c := contract(9202); c["bonusBasis"] != "visa" || c["bonusOnCancel"] != true {
		t.Fatalf("an old contract after the change: %v", c)
	}
	paid := day(12, 2)
	feed.fees = []finance.MediationFee{{DealID: 9203, ItemID: 1, Team: "d4mn", Amount: 1650000, Currency: "MNT", AgreedAt: day(12, 1), PaidAt: &paid}}
	if c := contract(9203); c["bonusAt"] == nil {
		t.Fatalf("after the fee: %v", c)
	}
}

// Mongolia's mediation fees are income on the day they became due, and are listed again, without being added again, on
// the day they were paid; each with and without VAT.
func TestMediationFeesInTheReport(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	feed := &fakeFeed{}
	env.App.Finance.SetFeed(feed)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_mn")
	seoul := seed(t, env, auth.RoleConsultant, "accountant", "acc_kr")
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 4, 0, 0, 0, time.UTC) }
	paid := day(11, 10)
	fee := finance.MediationFee{DealID: 9301, ItemID: 1, Team: "d2mn", Amount: 990000, Currency: "MNT", AgreedAt: day(10, 20), PaidAt: &paid}
	feed.fees = []finance.MediationFee{fee, {DealID: 9302, ItemID: 2, Team: "d4mn", Amount: 850000, Currency: "MNT", AgreedAt: day(10, 21)}}
	report := func(s staff, from, to string) (income float64, lines []any) {
		t.Helper()
		call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
		rep := call(t, env, s, "GET", "/reports/income-expense?from="+from+"&to="+to, nil, http.StatusOK)
		for _, r := range rep["rows"].([]any) {
			if r := r.(map[string]any); r["category"] == "mediation_fee" {
				income += r["amount"].(float64)
			}
		}
		return income, rep["mediation"].([]any)
	}
	if in, lines := report(acc, "2026-10-01", "2026-10-31"); in != 1840000 || len(lines) != 2 || lines[0].(map[string]any)["netOfVat"].(float64) != 900000 {
		t.Fatalf("October: %v %v", in, lines)
	}
	if in, lines := report(acc, "2026-11-01", "2026-11-30"); in != 0 || len(lines) != 1 || lines[0].(map[string]any)["when"] != "received" {
		t.Fatalf("November: %v %v", in, lines)
	}
	if in, lines := report(seoul, "2026-10-01", "2026-10-31"); in != 0 || len(lines) != 0 {
		t.Fatalf("Seoul sees Mongolia's: %v %v", in, lines)
	}
	// Taken back in Bitrix24: off the report while October is open, on the first open day once it is closed.
	feed.fees = feed.fees[:1]
	if in, _ := report(acc, "2026-10-01", "2026-10-31"); in != 990000 {
		t.Fatalf("after one was taken back: %v", in)
	}
	call(t, env, acc, "POST", "/closes/mn/2026-10", nil, http.StatusOK)
	feed.fees = []finance.MediationFee{{DealID: 9301, ItemID: 1, Team: "d2mn", Amount: 495000, Currency: "MNT", AgreedAt: day(10, 20), PaidAt: &paid}}
	if in, _ := report(acc, "2026-10-01", "2026-10-31"); in != 990000 {
		t.Fatalf("a closed month changed: %v", in)
	}
}

// Mongolia's payroll goes out in two parts, on the 5th and the 20th; Seoul's at once, on the 10th.
func TestPayDays(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	acc := seed(t, env, auth.RoleConsultant, "accountant")
	director := seed(t, env, auth.RoleConsultant, "staff", "mgmt")
	person := func(branch, currency string, base int) {
		e := call(t, env, acc, "POST", "/employees", map[string]any{"name": "Test " + branch, "branch": branch}, http.StatusCreated)
		call(t, env, acc, "POST", "/employees/"+e["id"].(string)+"/pay-rules", map[string]any{"effectiveMonth": "2026-10",
			"rule": map[string]any{"currency": currency, "monthlyBase": base, "deductions": []any{}}}, http.StatusCreated)
	}
	person("mn", "MNT", 1000001)
	person("kr", "KRW", 2000000)
	parts := func(r map[string]any) []any { return r["payouts"].([]any) }
	approve := func(branch string) map[string]any {
		t.Helper()
		call(t, env, acc, "POST", "/payroll/"+branch+"/2026-10/calculate", nil, http.StatusOK)
		return call(t, env, director, "POST", "/payroll/"+branch+"/2026-10/approve", nil, http.StatusOK)
	}
	if p := parts(approve("kr")); len(p) != 1 || p[0].(map[string]any)["on"] != "2026-11-10" {
		t.Fatalf("Seoul: %v", p)
	}
	mn := approve("mn")
	p := parts(mn)
	if len(p) != 2 || p[0].(map[string]any)["on"] != "2026-11-05" || p[1].(map[string]any)["on"] != "2026-11-20" {
		t.Fatalf("Mongolia: %v", p)
	}
	amount := func(p any) float64 {
		return p.(map[string]any)["totals"].([]any)[0].(map[string]any)["amount"].(float64)
	}
	if amount(p[0])+amount(p[1]) != 1000001 {
		t.Fatalf("the parts don't add up: %v", p)
	}
	// The setting changes: this payroll keeps the days it was approved with.
	set(t, env, "bonus.pay_days", `{"mn": {"days": [15], "firstPct": 100}, "kr": {"days": [10], "firstPct": 100}}`)
	first := call(t, env, acc, "POST", "/payroll/mn/2026-10/paid", map[string]any{"part": 1, "paidOn": "2026-11-05"}, http.StatusOK)
	if first["run"].(map[string]any)["status"] != "approved" || parts(first)[0].(map[string]any)["paidOn"] != "2026-11-05" ||
		first["toPay"].([]any)[0].(map[string]any)["amount"].(float64) != amount(p[1]) {
		t.Fatalf("after the first: %v", first)
	}
	call(t, env, acc, "POST", "/payroll/mn/2026-10/paid", map[string]any{"part": 1}, http.StatusConflict)
	call(t, env, acc, "POST", "/payroll/mn/2026-10/paid", map[string]any{"part": 3}, http.StatusBadRequest)
	if in := call(t, env, acc, "GET", "/inbox", nil, http.StatusOK); in["payrollToPay"].(float64) < 1 {
		t.Fatalf("inbox: %v", in)
	}
	done := call(t, env, acc, "POST", "/payroll/mn/2026-10/paid", map[string]any{"part": 2, "paidOn": "2026-11-20"}, http.StatusOK)
	if done["run"].(map[string]any)["status"] != "paid" || len(done["toPay"].([]any)) != 0 {
		t.Fatalf("after the second: %v", done)
	}
}

// Nobody named in Finance → Settings: the refund approvers approve that side's budgets, and stand in for each other.
func TestBudgetApproversWithoutSettings(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	env.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id in (47001, 47002)`)
	set(t, env, "refunds.approvers", `{"seoul": [47001], "mongolia": [47002]}`)
	indra := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	nursaule := seed(t, env, auth.RoleConsultant, "manager", "mgmt")
	env.Exec(t, `update app.staff_members set bitrix_user_id = 47001 where account_id = $1`, indra.id)
	env.Exec(t, `update app.staff_members set bitrix_user_id = 47002 where account_id = $1`, nursaule.id)
	manager := seed(t, env, auth.RoleConsultant, "manager", "d2kr")
	ask := func(s staff, branch string) string {
		b := call(t, env, s, "POST", "/budget", map[string]any{"branch": branch, "category": "event", "title": "Hall", "amount": 1000, "currency": "KRW"}, http.StatusCreated)
		return fmt.Sprintf("/budget/%d/approve", int(b["id"].(float64)))
	}
	me := call(t, env, manager, "GET", "/me", nil, http.StatusOK)
	kr := me["budgetApprovers"].(map[string]any)["kr"].(map[string]any)
	if me["approversSet"] != true || kr["from"] != "rules" || len(kr["ids"].([]any)) != 1 || kr["ids"].([]any)[0] != indra.id {
		t.Fatalf("approvers: %v", me["budgetApprovers"])
	}
	one := ask(manager, "kr")
	call(t, env, nursaule, "POST", one, nil, http.StatusConflict) // Seoul's is Индра's
	call(t, env, indra, "POST", one, nil, http.StatusOK)
	// Индра asks: nobody else approves for Seoul, so Нурсауле does.
	own := ask(indra, "kr")
	call(t, env, indra, "POST", own, nil, http.StatusConflict)
	if in := call(t, env, nursaule, "GET", "/inbox", nil, http.StatusOK); in["toApprove"].(float64) != 1 {
		t.Fatalf("inbox: %v", in)
	}
	call(t, env, nursaule, "POST", own, nil, http.StatusOK)
	// Индра is away: Нурсауле approves Seoul's too.
	set(t, env, "refunds.seoul_away", `true`)
	call(t, env, nursaule, "POST", ask(manager, "kr"), nil, http.StatusOK)
}
