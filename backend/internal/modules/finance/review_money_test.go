package finance_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Fees from months closed before the first sync aren't put into the first open month's income: those months were
// reported without them. A fee for a month closed since still lands on the first open day.
func TestOldMediationFeesDontLandInTheOpenMonth(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	feed := &fakeFeed{}
	env.App.Finance.SetFeed(feed)
	acc := seed(t, env, auth.RoleConsultant, "accountant", "acc_mn")
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 4, 0, 0, 0, time.UTC) }
	call(t, env, acc, "POST", "/closes/mn/2026-10", nil, http.StatusOK)
	env.Exec(t, `update app.fin_month_closes set before_mediation = true`) // as migration 00117 left them
	paid := day(4, 10)
	old := []finance.MediationFee{
		{DealID: 9401, ItemID: 1, Team: "d2mn", Amount: 990000, Currency: "MNT", AgreedAt: day(4, 1), PaidAt: &paid},
		{DealID: 9402, ItemID: 2, Team: "d4mn", Amount: 1650000, Currency: "MNT", AgreedAt: day(9, 1)}, // still unpaid
	}
	feed.fees = append(old, finance.MediationFee{DealID: 9403, ItemID: 3, Team: "d4mn", Amount: 850000, Currency: "MNT", AgreedAt: day(11, 5)})
	income := func(from, to string) (sum float64, received int) {
		t.Helper()
		call(t, env, acc, "POST", "/contracts/sync", nil, http.StatusOK)
		rep := call(t, env, acc, "GET", "/reports/income-expense?from="+from+"&to="+to, nil, http.StatusOK)
		for _, r := range rep["rows"].([]any) {
			if r := r.(map[string]any); r["category"] == "mediation_fee" {
				sum += r["amount"].(float64)
			}
		}
		for _, l := range rep["mediation"].([]any) {
			if l.(map[string]any)["when"] == "received" {
				received++
			}
		}
		return sum, received
	}
	if in, got := income("2026-11-01", "2026-11-30"); in != 850000 || got != 0 {
		t.Fatalf("November got the old fees: %v, received %d", in, got)
	}
	if in, _ := income("2026-01-01", "2026-10-31"); in != 0 {
		t.Fatalf("the closed months changed: %v", in)
	}
	// The old unpaid one is paid now: the money shows as received.
	now := day(11, 20)
	feed.fees[1].PaidAt = &now
	if in, got := income("2026-11-01", "2026-11-30"); in != 850000 || got != 1 {
		t.Fatalf("November after: %v, received %d", in, got)
	}
	// A month closed since: a fee that only now appears for it counts on the first open day.
	call(t, env, acc, "POST", "/closes/mn/2026-11", nil, http.StatusOK)
	feed.fees = append(feed.fees, finance.MediationFee{DealID: 9404, ItemID: 4, Team: "d2mn", Amount: 100000, Currency: "MNT", AgreedAt: day(11, 30)})
	if in, _ := income("2026-12-01", "2026-12-31"); in != 100000 {
		t.Fatalf("December: %v", in)
	}
}

// A payroll with nothing to pay out (everyone's pay went to what they owe) can still be finished.
func TestPayrollWithNothingToPay(t *testing.T) {
	env := testutil.Open(t)
	clean(t, env)
	acc, _, director, _, eid := payTeam(t, env)
	setHours(t, env, acc, eid, "2026-10", 1, 5000000)
	call(t, env, acc, "POST", "/payroll/kr/2026-10/calculate", nil, http.StatusOK)
	call(t, env, director, "POST", "/payroll/kr/2026-10/approve", nil, http.StatusOK)
	r := call(t, env, acc, "POST", "/payroll/kr/2026-10/paid", map[string]any{"part": 1}, http.StatusOK)
	if s := r["run"].(map[string]any)["status"]; s != "paid" {
		t.Fatalf("status %v", s)
	}
}
