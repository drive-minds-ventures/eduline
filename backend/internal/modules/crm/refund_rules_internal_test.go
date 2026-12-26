package crm

import (
	"slices"
	"testing"
)

func TestWorkRefund(t *testing.T) {
	rule := func(id string) RefundRule {
		i := slices.IndexFunc(defaultRefundRules, func(r RefundRule) bool { return r.ID == id })
		if i < 0 {
			t.Fatal("no rule " + id)
		}
		return defaultRefundRules[i]
	}
	yes, no := true, false
	n := func(v float64) *float64 { return &v }
	for name, c := range map[string]struct {
		rule    string
		a       RefundAnswers
		want    float64
		owes    float64
		late    bool
		missing []string
	}{
		"Seoul on the 14th day, translated":      {rule: "kr_14days", a: RefundAnswers{Paid: 300000, StartedOn: "2026-12-01", AskedOn: "2026-12-15", FixedYes: &yes}, want: 250000},
		"Seoul, not translated":                  {rule: "kr_14days", a: RefundAnswers{Paid: 300000, StartedOn: "2026-12-01", AskedOn: "2026-12-02", FixedYes: &no}, want: 300000},
		"Seoul on the 15th day":                  {rule: "kr_14days", a: RefundAnswers{Paid: 300000, StartedOn: "2026-12-01", AskedOn: "2026-12-16", FixedYes: &no}, late: true},
		"Seoul, application sent":                {rule: "kr_applied", a: RefundAnswers{Paid: 300000}},
		"a free school's translation is owed":    {rule: "kr_free_school", a: RefundAnswers{FixedYes: &yes}, owes: 50000},
		"D2 Mongolia, visa refused: less VAT":    {rule: "mn_visa_refused", a: RefundAnswers{Paid: 990000, StartedOn: "2026-12-02", AskedOn: "2026-12-30"}, want: 900000},
		"D2 Mongolia, asked the month after":     {rule: "mn_visa_refused", a: RefundAnswers{Paid: 990000, StartedOn: "2026-12-02", AskedOn: "2027-01-01"}, late: true},
		"D2 Mongolia, quits after the visa":      {rule: "mn_quit_after_visa", a: RefundAnswers{Paid: 990000}, want: 247500},
		"D4, visa refused: less VAT and tax":     {rule: "d4_visa_refused", a: RefundAnswers{Paid: 1650000}, want: 1350000},
		"D4, quits after the visa":               {rule: "d4_quit_after_visa", a: RefundAnswers{Paid: 1650000}},
		"D4 registration asks for the work":      {rule: "d4_registration", a: RefundAnswers{Paid: 330000, StartedOn: "2026-12-02", AskedOn: "2026-12-03"}, missing: []string{"workCost"}},
		"D4 registration, work done":             {rule: "d4_registration", a: RefundAnswers{Paid: 330000, StartedOn: "2026-12-02", AskedOn: "2026-12-03", WorkCost: n(130000)}, want: 200000},
		"D4 registration, work costs more":       {rule: "d4_registration", a: RefundAnswers{Paid: 330000, StartedOn: "2026-12-02", AskedOn: "2026-12-03", WorkCost: n(500000)}},
		"academy, over 6 hours":                  {rule: "ac_over_6h", a: RefundAnswers{Paid: 440000}},
		"academy, 4 of 40 hours, less tax":       {rule: "ac_up_to_6h", a: RefundAnswers{Paid: 440000, StartedOn: "2026-12-02", AskedOn: "2026-12-05", HoursDone: n(4), HoursTotal: n(40)}, want: 352000},
		"nothing paid and nothing to take":       {rule: "mn_quit_after_visa", missing: []string{"paid"}},
		"days are asked for where there's a day": {rule: "kr_14days", a: RefundAnswers{Paid: 1}, missing: []string{"startedOn", "askedOn", "fixedYes"}},
	} {
		w := workRefund(rule(c.rule), c.a, 10, 10)
		if w.Amount != c.want || w.Owes != c.owes || w.Late != c.late || !slices.Equal(w.Missing, append([]string{}, c.missing...)) {
			t.Errorf("%s: %+v", name, w)
		}
		if len(c.missing) == 0 {
			sum := 0.0
			for _, s := range w.Steps {
				sum += s.Amount
			}
			if sum != w.Amount-w.Owes {
				t.Errorf("%s: the steps add up to %v, not %v", name, sum, w.Amount-w.Owes)
			}
		}
	}
}

func TestRefundRulesAreChecked(t *testing.T) {
	for name, change := range map[string]func(*RefundRule){
		"no name":           func(r *RefundRule) { r.Name.MN = " " },
		"over 100%":         func(r *RefundRule) { r.KeptPct = 101 },
		"no days":           func(r *RefundRule) { r.Days = 0 },
		"unknown programme": func(r *RefundRule) { r.Program = "x" },
		"twice":             func(r *RefundRule) { r.ID = defaultRefundRules[1].ID },
	} {
		rules := slices.Clone(defaultRefundRules)
		change(&rules[0])
		if checkRefundRules(rules) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Asked at 01:00 on 1 November in Seoul is November, though Bitrix24 writes 31 October, 19:00.
func TestRefundAskedOnTheLocalDay(t *testing.T) {
	for _, c := range [][3]string{
		{"2026-10-31T19:00:00+03:00", "d2kr", "2026-11-01"}, {"2026-10-31T18:30:00+03:00", "d2mn", "2026-10-31"},
		{"2026-10-31T19:30:00+03:00", "d2mn", "2026-11-01"}, {"", "d2mn", ""},
	} {
		if got := refundAsked(c[0], c[1]); got != c[2] {
			t.Errorf("%s in %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
