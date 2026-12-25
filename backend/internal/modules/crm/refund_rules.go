package crm

// What a student gets back, case by case, as the contracts say it (contractdoc/templates): managers change the table
// in Settings → Rules → Refunds, and the arithmetic below turns a case and a few answers into an amount and the steps
// that led to it. What a contract leaves open ("by the work already done") is asked, never guessed.

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// RefundRule is one case.
type RefundRule struct {
	ID      string      `json:"id"`
	Program string      `json:"program"` // d2mn | d4mn | d2kr | surgalt
	Name    orgset.Text `json:"name"`
	Clause  string      `json:"clause"` // where the contract says it
	// Way: "share" keeps KeptPct of what was paid, "work" keeps what the work already done cost (asked), "hours" keeps the
	// share of the hours attended (asked).
	Way       string  `json:"way"`
	KeptPct   float64 `json:"keptPct"`
	VAT       bool    `json:"vat"`       // the VAT inside the price isn't returned
	IncomeTax bool    `json:"incomeTax"` // company income tax isn't either
	// Fixed comes off too, when the answer to FixedIf is yes ("" = always).
	Fixed   float64 `json:"fixed"`
	FixedIf string  `json:"fixedIf"`
	// Limit: "" = any time, "days" = asked for within Days of the contract, "month" = in the month it was paid.
	Limit string `json:"limit"`
	Days  int    `json:"days"`
}

var refundPrograms = []string{"d2kr", "d2mn", "d4mn", "surgalt"}

// programOfPipeline: a deal's pipeline → the programme whose contract it is.
var programOfPipeline = map[int]string{3: "surgalt", 5: "d4mn", 7: "d2mn", 9: "d2kr"}

var defaultRefundRules = []RefundRule{
	{ID: "kr_14days", Program: "d2kr", Clause: "2.3", Way: "share", Fixed: 50000, FixedIf: "Орчуулга хийсэн үү?", Limit: "days", Days: 14,
		Name: orgset.Text{MN: "Гэрээнээс хойш 14 хоногт цуцалсан", EN: "Cancelled within 14 days of the contract", KO: "계약 후 14일 이내 취소"}},
	{ID: "kr_late", Program: "d2kr", Clause: "2.3", Way: "share", KeptPct: 100,
		Name: orgset.Text{MN: "14 хоногоос хойш цуцалсан", EN: "Cancelled after 14 days", KO: "14일 이후 취소"}},
	{ID: "kr_applied", Program: "d2kr", Way: "share", KeptPct: 100,
		Name: orgset.Text{MN: "Сургуульд материал илгээсний дараа", EN: "After the application was sent to the school", KO: "지원 서류 제출 후"}},
	{ID: "kr_immigration", Program: "d2kr", Clause: "4.5", Way: "share", KeptPct: 100,
		Name: orgset.Text{MN: "Зөрчлөөс болж виз сунгагдаагүй, солигдоогүй", EN: "Visa not extended or changed because of a violation", KO: "위반으로 비자 연장·변경 불가"}},
	{ID: "kr_free_school", Program: "d2kr", Clause: "4.7", Way: "share", Fixed: 50000, FixedIf: "Орчуулга хийсэн үү?",
		Name: orgset.Text{MN: "Үнэгүй сургууль, цуцалсан", EN: "Free school, cancelled", KO: "무료 학교 등록 취소"}},
	{ID: "mn_visa_refused", Program: "d2mn", Clause: "2.3", Way: "share", VAT: true, Limit: "month",
		Name: orgset.Text{MN: "Виз гараагүй (зуучлалын төлбөр)", EN: "Visa refused (mediation fee)", KO: "비자 거절 (중개 수수료)"}},
	{ID: "mn_quit_after_visa", Program: "d2mn", Clause: "2.4", Way: "share", KeptPct: 75,
		Name: orgset.Text{MN: "Виз гарсны дараа явахаа больсон (зуучлалын төлбөр)", EN: "Quits after the visa (mediation fee)", KO: "비자 발급 후 포기 (중개 수수료)"}},
	{ID: "mn_registration", Program: "d2mn", Clause: "2.5", Way: "work", Limit: "month",
		Name: orgset.Text{MN: "Бүртгэлийн төлбөр", EN: "Registration fee", KO: "등록비"}},
	{ID: "d4_visa_refused", Program: "d4mn", Clause: "9.1", Way: "share", VAT: true, IncomeTax: true,
		Name: orgset.Text{MN: "Виз гараагүй (зуучлалын төлбөр)", EN: "Visa refused (mediation fee)", KO: "비자 거절 (중개 수수료)"}},
	{ID: "d4_quit_after_visa", Program: "d4mn", Clause: "9.4", Way: "share", KeptPct: 100,
		Name: orgset.Text{MN: "Виз гарсны дараа явахаа больсон", EN: "Quits after the visa", KO: "비자 발급 후 포기"}},
	{ID: "d4_registration", Program: "d4mn", Clause: "9.2", Way: "work", Limit: "month",
		Name: orgset.Text{MN: "Бүртгэлийн төлбөр", EN: "Registration fee", KO: "등록비"}},
	{ID: "d4_before_code", Program: "d4mn", Clause: "12.1", Way: "work",
		Name: orgset.Text{MN: "Код, урилга захиалахаас өмнө цуцалсан", EN: "Cancelled before the code or invitation was ordered", KO: "코드·초청장 신청 전 취소"}},
	{ID: "ac_over_6h", Program: "surgalt", Clause: "6.1", Way: "share", KeptPct: 100,
		Name: orgset.Text{MN: "6 цагаас дээш суусан", EN: "Attended more than 6 hours", KO: "6시간 초과 수강"}},
	{ID: "ac_up_to_6h", Program: "surgalt", Clause: "6.2, 6.3", Way: "hours", IncomeTax: true, Limit: "month",
		Name: orgset.Text{MN: "Огт суугаагүй эсвэл 6 цаг хүртэл суусан", EN: "Never attended, or up to 6 hours", KO: "미수강 또는 6시간 이하 수강"}},
}

func checkRefundRules(rules []RefundRule) error {
	if len(rules) == 0 || len(rules) > 60 {
		return errors.New("Дор хаяж нэг тохиолдол үлдээнэ үү.") //nolint:staticcheck // shown to the person as it is
	}
	seen := map[string]bool{}
	for _, r := range rules {
		name := strings.TrimSpace(r.Name.MN)
		switch {
		case r.ID == "" || seen[r.ID] || !slices.Contains(refundPrograms, r.Program) || !slices.Contains([]string{"share", "work", "hours"}, r.Way) ||
			!slices.Contains([]string{"", "days", "month"}, r.Limit):
			return errors.New("Утга буруу байна.") //nolint:staticcheck // shown to the person as it is
		case name == "":
			return errors.New("Тохиолдол бүрд нэр бичнэ үү.") //nolint:staticcheck // shown to the person as it is
		case r.KeptPct < 0 || r.KeptPct > 100:
			return errors.New(name + ": суутгах хувь 0-100 байна.")
		case r.Fixed < 0:
			return errors.New(name + ": суутгах дүн 0-ээс бага байж болохгүй.")
		case r.Limit == "days" && (r.Days < 1 || r.Days > 3650):
			return errors.New(name + ": хэдэн хоногийн дотор гэдгийг бичнэ үү.")
		}
		seen[r.ID] = true
	}
	return nil
}

var refundRules = orgset.Table(orgset.Def{Key: "refunds.rules", Group: "refunds", Managers: true,
	Label: orgset.Text{MN: "Хэдийг буцаах вэ", EN: "How much is given back", KO: "환불 금액 기준"},
	Hint: orgset.Text{MN: "Тохиолдол бүрд гэрээний заалтаар. Өөрчилбөл дараагийн буцаалтаас эхэлнэ, өмнө бодсон дүн хэвээр үлдэнэ.",
		EN: "Case by case, as the contracts say. A change counts from the next refund on; amounts already worked out stay."}},
	"refund_rules", defaultRefundRules, checkRefundRules)

var refundIncomeTax = orgset.Number(orgset.Def{Key: "refunds.income_tax_pct", Group: "refunds", Unit: "%", Max: 50, Managers: true,
	Label: orgset.Text{MN: "ААНОАТ", EN: "Company income tax", KO: "법인세"},
	Hint:  orgset.Text{MN: "Нягтлангаар баталгаажуулаагүй. НӨАТ хассаны дараах дүнгээс бодно.", EN: "Not confirmed by an accountant. Taken from what is left after VAT."}}, 10)

// RefundAnswers is what the person says about one refund. Nil = not answered yet.
type RefundAnswers struct {
	Paid       float64  `json:"paid"`
	StartedOn  string   `json:"startedOn"`  // the contract's day ("days") or the day it was paid ("month")
	AskedOn    string   `json:"askedOn"`    // the day the student asked
	FixedYes   *bool    `json:"fixedYes"`   // the answer to the rule's question
	WorkCost   *float64 `json:"workCost"`   // what the work already done cost
	HoursDone  *float64 `json:"hoursDone"`  // hours attended
	HoursTotal *float64 `json:"hoursTotal"` // hours in the month paid for
}

// RefundStep is one line of the working. The dashboard has the words for each code.
type RefundStep struct {
	Code   string  `json:"code"` // paid | late | vat | income_tax | kept | hours | work | fixed
	Amount float64 `json:"amount"`
	Rate   float64 `json:"rate,omitempty"`
	Text   string  `json:"text,omitempty"`
}

type RefundWorking struct {
	Missing []string     `json:"missing"` // answers still needed; no amount until they are given
	Steps   []RefundStep `json:"steps"`
	Amount  float64      `json:"amount"`
	Owes    float64      `json:"owes"` // the deduction is more than was paid: the student pays this
	Late    bool         `json:"late"` // asked for after the limit
}

// workRefund applies one rule. vat and tax are percentages.
func workRefund(r RefundRule, a RefundAnswers, vat, tax float64) RefundWorking {
	w := RefundWorking{Missing: []string{}, Steps: []RefundStep{}}
	need := func(missing bool, name string) {
		if missing {
			w.Missing = append(w.Missing, name)
		}
	}
	bad := func(v *float64) bool { return v == nil || *v < 0 || math.IsNaN(*v) }
	// A deduction can be owed though nothing was paid (a free school's translation).
	need(a.Paid < 0 || (a.Paid == 0 && r.Fixed == 0), "paid")
	started, err1 := time.Parse(time.DateOnly, a.StartedOn)
	asked, err2 := time.Parse(time.DateOnly, a.AskedOn)
	need(r.Limit != "" && err1 != nil, "startedOn")
	need(r.Limit != "" && err2 != nil, "askedOn")
	need(r.Fixed > 0 && r.FixedIf != "" && a.FixedYes == nil, "fixedYes")
	need(r.Way == "work" && bad(a.WorkCost), "workCost")
	need(r.Way == "hours" && bad(a.HoursDone), "hoursDone")
	need(r.Way == "hours" && (bad(a.HoursTotal) || *a.HoursTotal == 0), "hoursTotal")
	if len(w.Missing) > 0 {
		return w
	}
	left := math.Round(a.Paid)
	take := func(code string, amount, rate float64, text string) {
		amount = math.Round(amount)
		w.Steps = append(w.Steps, RefundStep{Code: code, Amount: -amount, Rate: rate, Text: text})
		left -= amount
	}
	w.Steps = append(w.Steps, RefundStep{Code: "paid", Amount: left})
	switch r.Limit {
	case "days":
		w.Late = asked.After(started.AddDate(0, 0, r.Days))
	case "month":
		w.Late = asked.Year() != started.Year() || asked.Month() != started.Month()
	}
	if w.Late {
		take("late", left, float64(r.Days), "")
		return w
	}
	paid := left
	if r.VAT && vat > 0 {
		take("vat", left*vat/(100+vat), vat, "")
	}
	if r.IncomeTax && tax > 0 {
		take("income_tax", left*tax/100, tax, "")
	}
	switch r.Way {
	case "share":
		if r.KeptPct > 0 {
			take("kept", math.Min(paid*r.KeptPct/100, left), r.KeptPct, "")
		}
	case "work":
		take("work", math.Min(*a.WorkCost, left), 0, "")
	case "hours":
		if *a.HoursDone > 0 {
			take("hours", paid**a.HoursDone / *a.HoursTotal, *a.HoursDone, "")
		}
	}
	if r.Fixed > 0 && (r.FixedIf == "" || *a.FixedYes) {
		take("fixed", r.Fixed, 0, r.FixedIf)
	}
	if left < 0 {
		w.Owes, left = -left, 0
	}
	w.Amount = left
	return w
}
