package finance

import (
	"testing"
	"time"
)

func pct(v float64) *float64 { return &v }

// Seoul example: 50k up to 80% of quota, 70k from 80 to 100%, 100k above.
var seoulTiers = []Tier{{UpToPct: pct(80), Amount: 50_000}, {UpToPct: pct(100), Amount: 70_000}, {Amount: 100_000}}

func TestTierBonusMarginal(t *testing.T) {
	cases := []struct {
		count, quota int
		want         int64
	}{
		{0, 10, 0},
		{8, 10, 8 * 50_000},                       // exactly 80%: all in the first tier
		{9, 10, 8*50_000 + 70_000},                // the 9th student is at 90%
		{10, 10, 8*50_000 + 2*70_000},             // exactly 100%
		{12, 10, 8*50_000 + 2*70_000 + 2*100_000}, // two over quota
		{3, 0, 3 * 50_000},                        // no quota: first tier
		{5, 4, 3*50_000 + 1*70_000 + 1*100_000},   // 25% steps: 25,50,75 | 100 | 125
	}
	for _, c := range cases {
		got, _ := TierBonus(c.count, c.quota, "marginal", seoulTiers)
		if got != c.want {
			t.Errorf("TierBonus(%d, %d) = %d, want %d", c.count, c.quota, got, c.want)
		}
	}
}

func TestTierBonusFlat(t *testing.T) {
	// "50k each until 100%, 100k each after": flat pays everyone at the top tier reached.
	tiers := []Tier{{UpToPct: pct(100), Amount: 50_000}, {Amount: 100_000}}
	if got, _ := TierBonus(10, 10, "flat", tiers); got != 500_000 {
		t.Errorf("flat at quota = %d", got)
	}
	if got, _ := TierBonus(11, 10, "flat", tiers); got != 1_100_000 {
		t.Errorf("flat over quota = %d", got)
	}
}

func TestValidate(t *testing.T) {
	ok := BonusPlan{Currency: "KRW", Parts: []BonusPart{{ID: "own", Label: "Own", Basis: "own", Quota: 10, Mode: "marginal", Tiers: seoulTiers}}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := ok
	bad.Parts = []BonusPart{{ID: "x", Basis: "own", Mode: "marginal", Tiers: []Tier{{Amount: 1}, {UpToPct: pct(50), Amount: 2}}}}
	if bad.Validate() == nil {
		t.Error("an open tier before the last one should be refused")
	}
	bad.Parts = []BonusPart{{ID: "x", Basis: "teams", Mode: "marginal", Tiers: seoulTiers}}
	if bad.Validate() == nil {
		t.Error("a teams part without teams should be refused")
	}
	r := PayRule{Currency: "MNT", HourlyWage: 10_000, Deductions: []Deduction{{Name: "НДШ", Pct: 11.5, Base: "gross"}}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Deductions[0].Base = "net"
	if r.Validate() == nil {
		t.Error("unknown deduction base should be refused")
	}
}

var seoul, _ = time.LoadLocation("Asia/Seoul")

func at(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, seoul) }

func TestComputeWagesAndDeductions(t *testing.T) {
	rule := &PayRule{Currency: "MNT", HourlyWage: 10_000, OvertimeMultiplier: 1.5, LatePerMinute: 500, LatePerTime: 2_000,
		Deductions: []Deduction{{Name: "НДШ", Pct: 11.5, Base: "gross"}, {Name: "ХХОАТ", Pct: 10, Base: "remaining"}}}
	l := Compute(Input{EmployeeID: "e", Rule: rule, Period: MonthPeriod(at(2026, 11, 1), seoul),
		Timesheet: Timesheet{RegularHours: 160, OvertimeHours: 4, LateMinutes: 30, LateCount: 2, OtherAdditions: 50_000}})
	// 1,600,000 + 60,000 overtime + 50,000. No fine for lateness, and an hourly wage already leaves the minutes out.
	if l.Gross != 1_710_000 || l.LatePenalty != 0 || l.MissedPay != 0 {
		t.Fatalf("gross = %d late %d missed %d", l.Gross, l.LatePenalty, l.MissedPay)
	}
	ndsh := round(1_710_000 * 0.115)
	hhoat := round(float64(1_710_000-ndsh) * 0.1)
	if l.Deductions[0].Amount != ndsh || l.Deductions[1].Amount != hhoat || l.Net != 1_710_000-ndsh-hhoat {
		t.Fatalf("deductions = %+v net = %d", l.Deductions, l.Net)
	}
}

// On a monthly salary, the time missed comes off at the salary's hourly rate, and overtime is paid at it.
func TestMissedTimeOnASalary(t *testing.T) {
	rule := &PayRule{Currency: "MNT", MonthlyBase: 1_680_000, LatePerMinute: 500, AbsencePerDay: 100_000}
	in := Input{Rule: rule, Period: MonthPeriod(at(2026, 11, 1), seoul), Policy: PayPolicy{OvertimeRate: 1.5, DayHours: 8}, // 21 weekdays: 168 hours, 10,000 an hour
		Timesheet: Timesheet{LateMinutes: 90, LateCount: 3, AbsentDays: 1, OvertimeHours: 2}}
	l := Compute(in)
	if l.HourlyRate != 10_000 || l.MissedHours != 9.5 || l.MissedPay != 95_000 || l.Overtime != 30_000 || l.LatePenalty != 0 || l.AbsencePenalty != 0 || l.Gross != 1_615_000 {
		t.Fatalf("%+v", l)
	}
	in.Policy.DayHours, in.Policy.OvertimeRate = 7, 2
	if l = Compute(in); l.MissedHours != 8.5 || l.Overtime != round(1_680_000.0/147*2*2) {
		t.Fatalf("other hours: %+v", l)
	}
	rule.OvertimeMultiplier = 1 // this person's own rate
	if l = Compute(in); l.OvertimeRate != 1 {
		t.Fatalf("own rate: %+v", l)
	}
	in.Timesheet = Timesheet{AbsentDays: 40}
	if l = Compute(in); l.Gross != 0 || l.CarriedOut != 0 {
		t.Fatalf("more missed than the month has: %+v", l)
	}
}

func TestPartsAddUp(t *testing.T) {
	p := []Payout{{Pct: 33}, {Pct: 67}}
	for _, net := range []int64{0, 1, 2, 999_999, -5} {
		if partOf(net, p, 0)+partOf(net, p, 1) != max(net, 0) {
			t.Fatalf("%d: %d + %d", net, partOf(net, p, 0), partOf(net, p, 1))
		}
	}
}

func TestBonusCountsOwnAndTeams(t *testing.T) {
	nov := MonthPeriod(at(2026, 11, 1), seoul)
	cs := []Contract{
		{ID: 1, Team: "d2kr", EmployeeID: "bat", SignedAt: at(2026, 11, 3)},
		{ID: 2, Team: "d2kr", EmployeeID: "bat", SignedAt: at(2026, 11, 4)},
		{ID: 3, Team: "d2kr", EmployeeID: "sara", SignedAt: at(2026, 11, 5)},
		{ID: 4, Team: "d4mn", EmployeeID: "dulmaa", SignedAt: at(2026, 11, 6)},
		{ID: 5, Team: "d2kr", EmployeeID: "bat", SignedAt: at(2026, 10, 30)},                                    // last month
		{ID: 6, Team: "d2kr", EmployeeID: "bat", SignedAt: at(2026, 11, 7), CancelledAt: ptr(at(2026, 11, 20))}, // cancelled the same month
		{ID: 7, Team: "d2kr", EmployeeID: "bat", SignedAt: at(2026, 11, 8), Excluded: true},
	}
	own := BonusPart{ID: "own", Basis: "own", Mode: "marginal", Quota: 10, Tiers: seoulTiers}
	if got := own.Paid(cs, "bat", nov); len(got) != 2 {
		t.Errorf("own contracts = %v, want 1 and 2", got)
	}
	mkt := BonusPart{ID: "kr", Basis: "teams", Teams: []string{"d2kr"}, Mode: "marginal", Quota: 10, Tiers: seoulTiers}
	if got := mkt.Paid(cs, "marketer", nov); len(got) != 3 {
		t.Errorf("team contracts = %v, want 1, 2 and 3", got)
	}
}

func ptr(t time.Time) *time.Time { return &t }

// A contract signed in October and paid for, then cancelled in November: November takes back exactly what
// October's tiers paid for that student.
func TestCancellationReversesTieredBonus(t *testing.T) {
	plan := &BonusPlan{Currency: "KRW", Parts: []BonusPart{{ID: "own", Label: "Own", Basis: "own", Mode: "marginal", Quota: 10, Tiers: seoulTiers}}}
	oct := MonthPeriod(at(2026, 10, 1), seoul)
	nov := MonthPeriod(at(2026, 11, 1), seoul)
	dec := MonthPeriod(at(2026, 12, 1), seoul)

	var cs []Contract
	for i := 1; i <= 12; i++ { // 12 students in October: 8×50k + 2×70k + 2×100k = 740k
		cs = append(cs, Contract{ID: int64(i), Team: "d2kr", EmployeeID: "bat", SignedAt: at(2026, 10, i)})
	}
	octLine := Compute(Input{EmployeeID: "bat", Plan: plan, Contracts: cs, Period: oct})
	if octLine.Bonus != 740_000 {
		t.Fatalf("October bonus = %d", octLine.Bonus)
	}
	prior := PriorMonth{Month: "2026-10", Plan: plan, Paid: map[string][]int64{"own": octLine.BonusParts[0].ContractIDs}, Quotas: map[string]int{"own": 10}}

	// Two cancel in November: 12 → 10 students, the two lost come off the top tier (2 × 100k).
	cancelled := map[int64]time.Time{3: at(2026, 11, 10), 7: at(2026, 11, 15)}
	novLine := Compute(Input{EmployeeID: "bat", Plan: plan, Contracts: cs, Period: nov, Prior: []PriorMonth{prior}, Cancelled: cancelled})
	if novLine.Reversal != -200_000 || len(novLine.Reversals) != 1 || novLine.Bonus != 0 {
		t.Fatalf("November reversal = %d %+v", novLine.Reversal, novLine.Reversals)
	}
	// One more cancels in December: 10 → 9, the lost one comes off the 70k tier.
	cancelled[9] = at(2026, 12, 2)
	decLine := Compute(Input{EmployeeID: "bat", Plan: plan, Contracts: cs, Period: dec, Prior: []PriorMonth{prior}, Cancelled: cancelled})
	if decLine.Reversal != -70_000 {
		t.Fatalf("December reversal = %d", decLine.Reversal)
	}
	// Reconciled: 740k − 200k − 70k equals what 9 students earn.
	nine, _ := TierBonus(9, 10, "marginal", seoulTiers)
	if nine != 740_000-200_000-70_000 {
		t.Fatalf("not reconciled: paid %d, nine students earn %d", 740_000-270_000, nine)
	}
	// Recalculating November later gives the same answer (December's cancellation isn't counted in it).
	again := Compute(Input{EmployeeID: "bat", Plan: plan, Contracts: cs, Period: nov, Prior: []PriorMonth{prior}, Cancelled: cancelled})
	if again.Reversal != -200_000 {
		t.Fatalf("November recalculated = %d", again.Reversal)
	}
}

func TestTotals(t *testing.T) {
	ts := Totals([]PayLine{{Currency: "MNT", Gross: 100, Net: 80, Deductions: []DeductionLine{{Amount: 20}}}, {Currency: "KRW", Gross: 5, Net: 5}, {Currency: "MNT", Gross: 50, Net: 50}})
	if len(ts) != 2 || ts[0].Currency != "KRW" || ts[1].Gross != 150 || ts[1].Deducted != 20 || ts[1].People != 2 {
		t.Fatalf("%+v", ts)
	}
}

// When more comes off than was earned, nothing is paid and the rest comes off the next month, before tax.
func TestNegativePayIsCarriedOver(t *testing.T) {
	rule := &PayRule{Currency: "MNT", HourlyWage: 10_000, Deductions: []Deduction{{Name: "НДШ", Pct: 10, Base: "gross"}}}
	first := Compute(Input{Rule: rule, Timesheet: Timesheet{RegularHours: 1, OtherDeductions: 60_000}})
	if first.Gross != 0 || first.Net != 0 || first.CarriedOut != 50_000 || len(first.Deductions) != 0 {
		t.Fatalf("first month = gross %d net %d carried %d deductions %v", first.Gross, first.Net, first.CarriedOut, first.Deductions)
	}
	next := Compute(Input{Rule: rule, Timesheet: Timesheet{RegularHours: 10}, Owed: first.owes()})
	if next.CarriedIn != -50_000 || next.Gross != 50_000 || next.Net != 45_000 || next.CarriedOut != 0 {
		t.Fatalf("next month = in %d gross %d net %d out %d", next.CarriedIn, next.Gross, next.Net, next.CarriedOut)
	}
	// Still not enough: what is left goes on.
	if again := Compute(Input{Rule: rule, Timesheet: Timesheet{RegularHours: 2}, Owed: first.owes()}); again.CarriedOut != 30_000 || again.Net != 0 {
		t.Fatalf("again = %d net %d", again.CarriedOut, again.Net)
	}
	// Nobody's negative pay makes the total smaller for the others.
	if tot := Totals([]PayLine{first, next}); tot[0].Net != 45_000 {
		t.Fatalf("totals = %+v", tot)
	}
	// A payroll approved before this rule holds the negative amount as its net.
	if o := (PayLine{Currency: "MNT", Gross: -7, Net: -7}).owes(); o.Amount != 7 {
		t.Fatalf("old line owes %+v", o)
	}
	// Owed in another currency can't be taken off; the line says so.
	if other := Compute(Input{Rule: rule, Timesheet: Timesheet{RegularHours: 1}, Owed: Owed{5, "KRW"}}); other.CarriedIn != 0 || other.Warnings[0] != "carry_currency_differs" {
		t.Fatalf("other currency = %+v", other)
	}
}

// Mongolia from January 2027: НДШ is capped, and the first 792,000₮ isn't charged ХХОАТ.
func TestCapAndTaxFreeAmount(t *testing.T) {
	rule := &PayRule{Currency: "MNT", HourlyWage: 1, Deductions: []Deduction{
		{Name: "НДШ", Pct: 11.5, Base: "gross", Cap: 1_150_000}, {Name: "ХХОАТ", Pct: 10, Base: "remaining", Free: 792_000}}}
	for _, c := range []struct{ gross, ndsh, tax int64 }{{12_000_000, 1_150_000, 1_005_800}, {2_000_000, 230_000, 97_800}, {800_000, 92_000, 0}} {
		l := Compute(Input{Rule: rule, Timesheet: Timesheet{RegularHours: float64(c.gross)}})
		if l.Deductions[0].Amount != c.ndsh || l.Deductions[1].Amount != c.tax || l.Net != c.gross-c.ndsh-c.tax {
			t.Fatalf("gross %d: %+v net %d", c.gross, l.Deductions, l.Net)
		}
	}
}
