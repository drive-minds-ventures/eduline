package finance

// The payroll and bonus arithmetic, with no database: the handlers gather the rules, hours and contracts,
// and these functions turn them into pay lines. Everything is whole currency units (₮, ₩), rounded half up.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

/* ───────────── Rules ───────────── */

// PayRule: how one person's month is paid. A new version applies from its effective month on.
type PayRule struct {
	Currency string `json:"currency"` // MNT | KRW
	// HourlyWage × regular hours, plus MonthlyBase (either may be 0).
	HourlyWage  int64 `json:"hourlyWage"`
	MonthlyBase int64 `json:"monthlyBase"`
	// Overtime hours are paid at the hourly rate × OvertimeMultiplier; 0 = the company's rate (policy.go).
	OvertimeMultiplier float64 `json:"overtimeMultiplier"`
	// Fines, no longer used (Cyberio, 25 Dec 2026: no fine, only the missed time comes off). Kept so that payrolls
	// approved with them still read back.
	LatePerMinute int64 `json:"latePerMinute"`
	LatePerTime   int64 `json:"latePerTime"`
	AbsencePerDay int64 `json:"absencePerDay"`
	// Deductions from gross pay in order, e.g. НДШ 11.5% of gross, then ХХОАТ 10% of what is left.
	Deductions []Deduction `json:"deductions"`
}

type Deduction struct {
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
	// Base: "gross" (gross pay) or "remaining" (gross minus the deductions above this one).
	Base string `json:"base"`
	// Cap: the most this deduction can be in a month (0 = no cap).
	Cap int64 `json:"cap"`
	// Free: the part of the base that isn't charged each month, e.g. the first 792,000₮ for ХХОАТ from 2027.
	Free int64 `json:"free"`
}

// Tier: the amount paid for each student while the count is at or under UpToPct of the quota.
// The last tier has no UpToPct: it covers everything above.
type Tier struct {
	UpToPct *float64 `json:"upToPct"`
	Amount  int64    `json:"amount"`
}

// BonusPart is one way a person earns a bonus. A consultant usually has one ("own"); marketing has one per
// team they work for ("teams"), each with its own quota and tiers.
type BonusPart struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Basis: "own" counts the contracts the person signed (only in Teams, when set); "teams" counts every
	// contract the listed teams signed.
	Basis string   `json:"basis"`
	Teams []string `json:"teams"`
	// Quota: students a month. A month's own quota (Admin → quotas) wins over this one.
	Quota int `json:"quota"`
	// Mode: "marginal" pays each student at the rate of the tier it falls in (like tax brackets);
	// "flat" pays every student at the rate of the highest tier reached.
	Mode  string `json:"mode"`
	Tiers []Tier `json:"tiers"`
}

type BonusPlan struct {
	Currency string      `json:"currency"`
	Parts    []BonusPart `json:"parts"`
}

var currencies = []string{"MNT", "KRW", "USD"}

func (r PayRule) Validate() error {
	if !slices.Contains(currencies, r.Currency) {
		return errors.New("currency must be MNT, KRW or USD")
	}
	if r.HourlyWage < 0 || r.MonthlyBase < 0 || r.LatePerMinute < 0 || r.LatePerTime < 0 || r.AbsencePerDay < 0 {
		return errors.New("amounts can't be negative")
	}
	if r.OvertimeMultiplier < 0 || r.OvertimeMultiplier > 5 {
		return errors.New("overtime multiplier must be between 0 and 5")
	}
	if len(r.Deductions) > 10 {
		return errors.New("at most 10 deductions")
	}
	for _, d := range r.Deductions {
		if strings.TrimSpace(d.Name) == "" || d.Pct < 0 || d.Pct > 100 || d.Cap < 0 || d.Free < 0 {
			return errors.New("each deduction needs a name and a percentage from 0 to 100")
		}
		if d.Base != "gross" && d.Base != "remaining" {
			return errors.New(`deduction base must be "gross" or "remaining"`)
		}
	}
	return nil
}

func (p BonusPlan) Validate() error {
	if !slices.Contains(currencies, p.Currency) {
		return errors.New("currency must be MNT, KRW or USD")
	}
	if len(p.Parts) > 12 {
		return errors.New("at most 12 bonus parts")
	}
	ids := map[string]bool{}
	for _, part := range p.Parts {
		if part.ID == "" || ids[part.ID] {
			return errors.New("each bonus part needs its own id")
		}
		ids[part.ID] = true
		if part.Basis != "own" && part.Basis != "teams" {
			return errors.New(`bonus basis must be "own" or "teams"`)
		}
		if part.Basis == "teams" && len(part.Teams) == 0 {
			return fmt.Errorf("%q counts teams' contracts, so it needs at least one team", part.Label)
		}
		if part.Mode != "marginal" && part.Mode != "flat" {
			return errors.New(`bonus mode must be "marginal" or "flat"`)
		}
		if part.Quota < 0 {
			return errors.New("quota can't be negative")
		}
		if len(part.Tiers) == 0 || len(part.Tiers) > 10 {
			return fmt.Errorf("%q needs 1 to 10 tiers", part.Label)
		}
		prev := -1.0
		for i, t := range part.Tiers {
			if t.Amount < 0 {
				return errors.New("tier amounts can't be negative")
			}
			last := i == len(part.Tiers)-1
			if t.UpToPct == nil {
				if !last {
					return errors.New("only the last tier may be open-ended")
				}
				continue
			}
			if *t.UpToPct <= prev {
				return errors.New("tier limits must go up")
			}
			prev = *t.UpToPct
		}
	}
	return nil
}

/* ───────────── Tiers ───────────── */

// TierLine: how many students one tier paid for.
type TierLine struct {
	UpToPct  *float64 `json:"upToPct"`
	Amount   int64    `json:"amount"`
	Students int      `json:"students"`
	Subtotal int64    `json:"subtotal"`
}

// tierOf: which tier student number n (1-based) falls in. With no quota every student is in the first tier.
func tierOf(n, quota int, tiers []Tier) int {
	if quota <= 0 {
		return 0
	}
	pct := float64(n) * 100 / float64(quota)
	for i, t := range tiers {
		if t.UpToPct == nil || pct <= *t.UpToPct+1e-9 {
			return i
		}
	}
	return len(tiers) - 1
}

// TierBonus pays count students against the quota.
func TierBonus(count, quota int, mode string, tiers []Tier) (int64, []TierLine) {
	lines := make([]TierLine, len(tiers))
	for i, t := range tiers {
		lines[i] = TierLine{UpToPct: t.UpToPct, Amount: t.Amount}
	}
	if count <= 0 || len(tiers) == 0 {
		return 0, lines
	}
	if mode == "flat" {
		i := tierOf(count, quota, tiers)
		lines[i].Students = count
	} else {
		for n := 1; n <= count; n++ {
			lines[tierOf(n, quota, tiers)].Students++
		}
	}
	var total int64
	for i := range lines {
		lines[i].Subtotal = int64(lines[i].Students) * lines[i].Amount
		total += lines[i].Subtotal
	}
	return total, lines
}

/* ───────────── Contracts ───────────── */

// Contract is one signed contract as the engine needs it.
type Contract struct {
	ID          int64      `json:"id"`
	Team        string     `json:"team"`
	EmployeeID  string     `json:"employeeId"` // who it is credited to ("" = nobody we pay)
	SignedAt    time.Time  `json:"signedAt"`
	CancelledAt *time.Time `json:"cancelledAt"`
	Excluded    bool       `json:"excluded"`
}

// Counts reports whether part counts c for employee emp.
func (part BonusPart) Counts(c Contract, emp string) bool {
	if c.Excluded {
		return false
	}
	switch part.Basis {
	case "own":
		return c.EmployeeID == emp && (len(part.Teams) == 0 || slices.Contains(part.Teams, c.Team))
	case "teams":
		return slices.Contains(part.Teams, c.Team)
	}
	return false
}

// Period is a month in a branch's time zone: [Start, End).
type Period struct{ Start, End time.Time }

func MonthPeriod(month time.Time, loc *time.Location) Period {
	s := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, loc)
	return Period{s, s.AddDate(0, 1, 0)}
}

// Paid lists the contracts part pays for in the period: signed in it and not cancelled before it ended.
// A contract cancelled in a later month is paid here and reversed in that month (Reversal).
func (part BonusPart) Paid(cs []Contract, emp string, p Period) []int64 {
	ids := []int64{}
	for _, c := range cs {
		if c.SignedAt.Before(p.Start) || !c.SignedAt.Before(p.End) || !part.Counts(c, emp) {
			continue
		}
		if c.CancelledAt != nil && c.CancelledAt.Before(p.End) {
			continue
		}
		ids = append(ids, c.ID)
	}
	return ids
}

/* ───────────── One month's pay ───────────── */

type Timesheet struct {
	RegularHours    float64 `json:"regularHours"`
	OvertimeHours   float64 `json:"overtimeHours"`
	LateMinutes     int     `json:"lateMinutes"`
	LateCount       int     `json:"lateCount"`
	AbsentDays      float64 `json:"absentDays"`
	OtherAdditions  int64   `json:"otherAdditions"`
	OtherDeductions int64   `json:"otherDeductions"`
	Note            string  `json:"note"`
}

type PartResult struct {
	PartID      string     `json:"partId"`
	Label       string     `json:"label"`
	Basis       string     `json:"basis"`
	Teams       []string   `json:"teams"`
	Quota       int        `json:"quota"`
	Students    int        `json:"students"`
	ContractIDs []int64    `json:"contractIds"`
	Amount      int64      `json:"amount"`
	Tiers       []TierLine `json:"tiers"`
}

// ReversalLine: bonus taken back this month for contracts of an earlier month that were cancelled this month.
type ReversalLine struct {
	Month       string  `json:"month"` // YYYY-MM the bonus was paid for
	PartID      string  `json:"partId"`
	Label       string  `json:"label"`
	Cancelled   []int64 `json:"cancelled"`  // contracts cancelled this month
	PaidFor     int     `json:"paidFor"`    // students paid for that month
	StillValid  int     `json:"stillValid"` // students left after this month's cancellations
	Amount      int64   `json:"amount"`     // negative: what comes off
	Explanation string  `json:"explanation"`
}

type DeductionLine struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

// PayLine: one person's month, with everything it was worked out from, so it can be shown and re-checked.
type PayLine struct {
	EmployeeID string `json:"employeeId"`
	Name       string `json:"name"`
	Position   string `json:"position"`
	Currency   string `json:"currency"`

	Timesheet Timesheet `json:"timesheet"`

	Base     int64 `json:"base"`
	Overtime int64 `json:"overtime"`
	// HourlyRate: the person's wage, or the monthly salary ÷ the month's working hours. OvertimeRate: the multiplier used.
	HourlyRate   float64 `json:"hourlyRate"`
	OvertimeRate float64 `json:"overtimeRate"`
	// Time missed (late minutes, absent days) and what it takes off a monthly salary. Someone paid by the hour already
	// isn't paid for it.
	MissedHours     float64 `json:"missedHours"`
	MissedPay       int64   `json:"missedPay"`
	Bonus           int64   `json:"bonus"`
	Reversal        int64   `json:"reversal"` // ≤ 0
	Additions       int64   `json:"additions"`
	LatePenalty     int64   `json:"latePenalty"` // fines in payrolls approved before Dec 2026; 0 since
	AbsencePenalty  int64   `json:"absencePenalty"`
	OtherDeductions int64   `json:"otherDeductions"`
	CarriedIn       int64   `json:"carriedIn"` // ≤ 0: what an earlier month left owing, taken off this one
	Gross           int64   `json:"gross"`
	// CarriedOut (≥ 0): when more comes off than was earned, gross and net are 0 and this is taken off the next payroll.
	CarriedOut int64 `json:"carriedOut"`

	Deductions []DeductionLine `json:"deductions"`
	Net        int64           `json:"net"`

	BonusParts []PartResult   `json:"bonusParts"`
	Reversals  []ReversalLine `json:"reversals"`

	PayRuleID   int64      `json:"payRuleId"`
	BonusPlanID int64      `json:"bonusPlanId"`
	Rule        *PayRule   `json:"rule"`
	Plan        *BonusPlan `json:"plan"`
	Warnings    []string   `json:"warnings"`
}

func round(x float64) int64 { return int64(math.Floor(x + 0.5)) }

// PriorMonth is an earlier month whose bonus a cancellation this month may reverse.
type PriorMonth struct {
	Month string // YYYY-MM
	Plan  *BonusPlan
	// Paid: per part id, the contracts that month paid for (from its approved payroll, else worked out again).
	Paid map[string][]int64
	// Quotas: per part id, the quota that month used.
	Quotas map[string]int
}

// Reversal: the bonus to take back in period p for prior month m, because some of the contracts m paid for were
// cancelled in p. It re-runs m's tiers without them: what m would pay with the students left at the end of p,
// against what it would pay with those left at the start of p. Summed over the months, the bonus paid always
// ends up equal to the bonus the students who stayed would have earned.
func Reversal(m PriorMonth, cancelled map[int64]time.Time, p Period) []ReversalLine {
	var out []ReversalLine
	if m.Plan == nil {
		return out
	}
	for _, part := range m.Plan.Parts {
		ids := m.Paid[part.ID]
		before, through := 0, 0
		var now []int64
		for _, id := range ids {
			at, ok := cancelled[id]
			if !ok {
				continue
			}
			if at.Before(p.Start) {
				before++
				through++
			} else if at.Before(p.End) {
				through++
				now = append(now, id)
			}
		}
		if len(now) == 0 {
			continue
		}
		quota := m.Quotas[part.ID]
		was, _ := TierBonus(len(ids)-before, quota, part.Mode, part.Tiers)
		is, _ := TierBonus(len(ids)-through, quota, part.Mode, part.Tiers)
		out = append(out, ReversalLine{
			Month: m.Month, PartID: part.ID, Label: part.Label, Cancelled: now,
			PaidFor: len(ids) - before, StillValid: len(ids) - through, Amount: is - was,
			Explanation: fmt.Sprintf("%s: %d → %d students, bonus %d → %d", m.Month, len(ids)-before, len(ids)-through, was, is),
		})
	}
	return out
}

// Owed is what a person's last approved payroll couldn't take off because they earned too little.
type Owed struct {
	Amount   int64
	Currency string
}

// owes: what this line leaves for the next payroll. Lines approved before carrying existed kept a negative net instead.
func (l PayLine) owes() Owed {
	if l.CarriedOut > 0 {
		return Owed{l.CarriedOut, l.Currency}
	}
	if l.Net < 0 {
		return Owed{-l.Net, l.Currency}
	}
	return Owed{}
}

// Input is everything one person's month is worked out from.
type Input struct {
	EmployeeID, Name, Position string
	Rule                       *PayRule
	RuleID                     int64
	Plan                       *BonusPlan
	PlanID                     int64
	Quotas                     map[string]int // this month's quota overrides
	Timesheet                  Timesheet
	Contracts                  []Contract
	Period                     Period
	Prior                      []PriorMonth
	Cancelled                  map[int64]time.Time // every cancelled contract → when
	Owed                       Owed                // left over from the person's last settled payroll
	Policy                     PayPolicy
}

// weekdays: Monday to Friday in the period. Public holidays count as working days, so they don't make an hour dearer.
func weekdays(p Period) int {
	n := 0
	for d := p.Start; d.Before(p.End); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n++
		}
	}
	return n
}

// Compute works out one person's month.
func Compute(in Input) PayLine {
	l := PayLine{EmployeeID: in.EmployeeID, Name: in.Name, Position: in.Position, Timesheet: in.Timesheet,
		Rule: in.Rule, Plan: in.Plan, PayRuleID: in.RuleID, BonusPlanID: in.PlanID,
		Deductions: []DeductionLine{}, BonusParts: []PartResult{}, Reversals: []ReversalLine{}, Warnings: []string{}}
	ts := in.Timesheet
	if in.Rule == nil {
		l.Warnings = append(l.Warnings, "no_pay_rule")
	} else {
		r := in.Rule
		l.Currency = r.Currency
		l.Base = round(float64(r.HourlyWage)*ts.RegularHours) + r.MonthlyBase
		l.OvertimeRate = r.OvertimeMultiplier
		if l.OvertimeRate == 0 {
			l.OvertimeRate = max(in.Policy.OvertimeRate, 1)
		}
		dayHours := in.Policy.DayHours
		if dayHours <= 0 {
			dayHours = 8
		}
		l.HourlyRate = float64(r.HourlyWage)
		if r.HourlyWage == 0 {
			if days := weekdays(in.Period); days > 0 {
				l.HourlyRate = float64(r.MonthlyBase) / (float64(days) * dayHours)
			}
			l.MissedHours = float64(ts.LateMinutes)/60 + ts.AbsentDays*dayHours
			l.MissedPay = min(round(l.HourlyRate*l.MissedHours), l.Base)
		}
		l.Overtime = round(l.HourlyRate * ts.OvertimeHours * l.OvertimeRate)
		if r.HourlyWage > 0 && ts.RegularHours == 0 {
			l.Warnings = append(l.Warnings, "no_hours")
		}
	}
	l.Additions = ts.OtherAdditions
	l.OtherDeductions = ts.OtherDeductions

	if in.Plan != nil {
		if l.Currency == "" {
			l.Currency = in.Plan.Currency
		}
		if in.Plan.Currency != l.Currency {
			l.Warnings = append(l.Warnings, "bonus_currency_differs")
		} else {
			for _, part := range in.Plan.Parts {
				quota := part.Quota
				if q, ok := in.Quotas[part.ID]; ok {
					quota = q
				}
				ids := part.Paid(in.Contracts, in.EmployeeID, in.Period)
				amount, tiers := TierBonus(len(ids), quota, part.Mode, part.Tiers)
				l.BonusParts = append(l.BonusParts, PartResult{PartID: part.ID, Label: part.Label, Basis: part.Basis, Teams: part.Teams,
					Quota: quota, Students: len(ids), ContractIDs: ids, Amount: amount, Tiers: tiers})
				l.Bonus += amount
			}
		}
	}
	for _, m := range in.Prior {
		if m.Plan != nil && m.Plan.Currency != l.Currency {
			continue
		}
		for _, rv := range Reversal(m, in.Cancelled, in.Period) {
			l.Reversals = append(l.Reversals, rv)
			l.Reversal += rv.Amount
		}
	}

	if in.Owed.Amount > 0 {
		if l.Currency == "" {
			l.Currency = in.Owed.Currency
		}
		if in.Owed.Currency == l.Currency {
			l.CarriedIn = -in.Owed.Amount
		} else {
			l.Warnings = append(l.Warnings, "carry_currency_differs")
		}
	}

	l.Gross = l.Base + l.Overtime + l.Bonus + l.Reversal + l.Additions + l.CarriedIn - l.MissedPay - l.OtherDeductions
	if l.Gross < 0 {
		// It comes off before tax, as it would have this month, so tax over the two months comes out right.
		l.Warnings = append(l.Warnings, "negative_gross")
		l.CarriedOut, l.Gross = -l.Gross, 0
	}
	if in.Rule != nil && l.Gross > 0 {
		var taken int64
		for _, d := range in.Rule.Deductions {
			base := l.Gross
			if d.Base == "remaining" {
				base = l.Gross - taken
			}
			amt := round(float64(max(base-d.Free, 0)) * d.Pct / 100)
			if d.Cap > 0 && amt > d.Cap {
				amt = d.Cap
			}
			if amt < 0 {
				amt = 0
			}
			taken += amt
			l.Deductions = append(l.Deductions, DeductionLine{Name: d.Name, Amount: amt})
		}
		l.Net = l.Gross - taken
	} else {
		l.Net = l.Gross
	}
	return l
}

// Totals per currency.
type Total struct {
	Currency string `json:"currency"`
	People   int    `json:"people"`
	Gross    int64  `json:"gross"`
	Bonus    int64  `json:"bonus"`
	Reversal int64  `json:"reversal"`
	Deducted int64  `json:"deducted"`
	Net      int64  `json:"net"`
}

func Totals(lines []PayLine) []Total {
	by := map[string]*Total{}
	var order []string
	for _, l := range lines {
		t := by[l.Currency]
		if t == nil {
			t = &Total{Currency: l.Currency}
			by[l.Currency] = t
			order = append(order, l.Currency)
		}
		t.People++
		t.Gross += l.Gross
		t.Bonus += l.Bonus
		t.Reversal += l.Reversal
		t.Net += l.Net
		for _, d := range l.Deductions {
			t.Deducted += d.Amount
		}
	}
	slices.Sort(order)
	out := make([]Total, 0, len(order))
	for _, c := range order {
		out = append(out, *by[c])
	}
	return out
}
