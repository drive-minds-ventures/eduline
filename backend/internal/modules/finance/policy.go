package finance

// What the company decides about pay as a whole (Settings → Rules → Bonus and pay): the overtime rate, the working day
// missed time is worked out from, the days pay goes out on, and the tax rates a new pay rule starts with.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

var overtimeRate = orgset.Number(orgset.Def{Key: "bonus.overtime_rate", Group: "bonus", Min: 1, Max: 5,
	Label: orgset.Text{MN: "Илүү цагийн үржүүлэгч", EN: "Overtime rate", KO: "연장근무 배율"},
	Hint: orgset.Text{MN: "1.5 бол илүү цагийг цагийн хөлсийг 1.5 дахин нэмж бодно. Хүн дээр тусад нь тоо бичсэн бол тэр нь үйлчилнэ.",
		EN: "At 1.5 an overtime hour pays one and a half hours. A person with their own rate keeps it.", KO: "1.5이면 연장근무 1시간을 1.5시간으로 계산합니다. 개인별 배율이 있으면 그것이 우선합니다."}}, 1.5)

var dayHours = orgset.Number(orgset.Def{Key: "bonus.day_hours", Group: "bonus", Unit: "hours", Min: 1, Max: 24,
	Label: orgset.Text{MN: "Нэг ажлын өдрийн цаг", EN: "Hours in a working day", KO: "하루 근무 시간"},
	Hint: orgset.Text{MN: "Сарын цалинтай хүний хоцорсон, тасалсан цагийг хасахад хэрэглэнэ: сарын цалин ÷ ажлын өдөр ÷ энэ цаг.",
		EN: "For taking off time missed by someone on a monthly salary: salary ÷ working days ÷ these hours.", KO: "월급제 직원의 결근·지각 시간을 공제할 때 사용합니다: 월급 ÷ 근무일 ÷ 이 시간."}}, 8)

// PayPolicy is what a payroll is calculated with, besides each person's own rule.
type PayPolicy struct {
	OvertimeRate float64
	DayHours     float64
}

func (m *Module) payPolicy(ctx context.Context) (PayPolicy, error) {
	var p PayPolicy
	var err error
	if p.OvertimeRate, err = overtimeRate.Get(ctx, m.d.DB); err != nil {
		return p, err
	}
	p.DayHours, err = dayHours.Get(ctx, m.d.DB)
	return p, err
}

/* ───────────── Pay days ───────────── */

// PayDays: a finished month's pay goes out on these days of the next month. With two days, FirstPct of each person's
// take-home pay goes on the first and the rest on the second.
type PayDays struct {
	Days     []int   `json:"days"`
	FirstPct float64 `json:"firstPct"`
}

type payDaysByBranch struct {
	MN PayDays `json:"mn"`
	KR PayDays `json:"kr"`
}

var payDays = orgset.Table(orgset.Def{Key: "bonus.pay_days", Group: "bonus",
	Label: orgset.Text{MN: "Цалин олгох өдрүүд", EN: "Pay days", KO: "급여 지급일"},
	Hint: orgset.Text{MN: "Дууссан сарын цалинг дараагийн сарын эдгээр өдөр олгоно. Батлагдсан цалин хуучин өдрөөрөө үлдэнэ.",
		EN: "A finished month is paid on these days of the next month. Payrolls already approved keep their days.", KO: "완료된 달의 급여를 다음 달 이 날짜에 지급합니다. 이미 승인된 급여는 기존 날짜를 유지합니다."}},
	"pay_days", payDaysByBranch{MN: PayDays{Days: []int{5, 20}, FirstPct: 50}, KR: PayDays{Days: []int{10}, FirstPct: 100}}, func(v payDaysByBranch) error {
		for _, p := range []PayDays{v.MN, v.KR} {
			switch {
			case len(p.Days) < 1 || len(p.Days) > 2 || p.Days[0] < 1 || p.Days[len(p.Days)-1] > 28 || (len(p.Days) == 2 && p.Days[0] >= p.Days[1]):
				return errors.New("1–28 хооронд нэг эсвэл хоёр өдөр, өсөх дарааллаар оруулна уу.") //nolint:staticcheck // shown to the person as it is
			case len(p.Days) == 2 && (p.FirstPct < 1 || p.FirstPct > 99):
				return errors.New("Эхний өдөр олгох хувь 1–99 байна.") //nolint:staticcheck // shown to the person as it is
			}
		}
		return nil
	})

// Payout is one of a payroll's payments: the day it is due and its share of everyone's take-home pay.
type Payout struct {
	On  string  `json:"on"` // YYYY-MM-DD
	Pct float64 `json:"pct"`
}

// payoutsFor: the days a month's payroll goes out on, by the setting now.
func (m *Module) payoutsFor(ctx context.Context, branch string, month time.Time) ([]Payout, error) {
	all, err := payDays.Get(ctx, m.d.DB)
	if err != nil {
		return nil, err
	}
	p := all.MN
	if branch == "kr" {
		p = all.KR
	}
	next := month.AddDate(0, 1, 0)
	on := func(d int) string { return next.AddDate(0, 0, d-1).Format("2006-01-02") }
	if len(p.Days) == 1 {
		return []Payout{{On: on(p.Days[0]), Pct: 100}}, nil
	}
	return []Payout{{On: on(p.Days[0]), Pct: p.FirstPct}, {On: on(p.Days[1]), Pct: 100 - p.FirstPct}}, nil
}

// partOf: how much of a person's take-home pay goes out in part i (0 is the first). The second gets the rest, so the
// two always add up.
func partOf(net int64, payouts []Payout, i int) int64 {
	net = max(net, 0)
	if len(payouts) < 2 {
		return net
	}
	first := round(float64(net) * payouts[0].Pct / 100)
	if i == 0 {
		return first
	}
	return net - first
}

/* ───────────── Tax and social insurance rates ───────────── */

// TaxRates: what comes off gross pay from a month on. Confirmed: an accountant has checked them.
type TaxRates struct {
	Confirmed bool         `json:"confirmed"`
	Versions  []TaxVersion `json:"versions"`
}

type TaxVersion struct {
	From       string      `json:"from"` // YYYY-MM
	Deductions []Deduction `json:"deductions"`
}

type taxRatesByBranch struct {
	MN TaxRates `json:"mn"`
	KR TaxRates `json:"kr"`
}

// Mongolia's rates come from a public summary; Seoul starts with none. Neither was checked by an accountant.
var defaultTaxRates = taxRatesByBranch{
	MN: TaxRates{Versions: []TaxVersion{
		{From: "2026-01", Deductions: []Deduction{{Name: "НДШ", Pct: 11.5, Base: "gross", Cap: 910_800}, {Name: "ХХОАТ", Pct: 10, Base: "remaining"}}},
		{From: "2027-01", Deductions: []Deduction{{Name: "НДШ", Pct: 11.5, Base: "gross", Cap: 1_150_000}, {Name: "ХХОАТ", Pct: 10, Base: "remaining", Free: 792_000}}},
	}},
	KR: TaxRates{Versions: []TaxVersion{{From: "2026-01", Deductions: []Deduction{}}}},
}

// The dashboard reads it to fill in a new pay rule; each person's rule holds its own deductions from then on.
var _ = orgset.Table(orgset.Def{Key: "bonus.tax_rates", Group: "bonus",
	Label: orgset.Text{MN: "Татвар, нийгмийн даатгалын хувь", EN: "Tax and social insurance rates", KO: "세금 및 사회보험 요율"},
	Hint: orgset.Text{MN: "Шинээр цалингийн дүрэм оруулахад энэ хувиар бөглөгдөнө. Байгаа хүмүүсийн дүрэм өөрчлөгдөхгүй.",
		EN: "A new pay rule starts with these. People who already have a pay rule keep theirs.", KO: "새 급여 규칙은 이 요율로 시작합니다. 기존 직원의 규칙은 바뀌지 않습니다."}},
	"tax_rates", defaultTaxRates, func(v taxRatesByBranch) error {
		for _, t := range []TaxRates{v.MN, v.KR} {
			if len(t.Versions) == 0 || len(t.Versions) > 20 {
				return errors.New("Дор хаяж нэг хугацааны хувь байх ёстой.") //nolint:staticcheck // shown to the person as it is
			}
			last := ""
			for _, x := range t.Versions {
				if _, err := time.Parse("2006-01", x.From); err != nil || x.From <= last {
					return errors.New("Эхлэх саруудыг дарааллаар нь оруулна уу.") //nolint:staticcheck // shown to the person as it is
				}
				last = x.From
				if (PayRule{Currency: "MNT", Deductions: x.Deductions}).Validate() != nil {
					return errors.New("Суутгал бүр нэр, 0–100 хооронд хувьтай байна.") //nolint:staticcheck // shown to the person as it is
				}
			}
		}
		return nil
	})

func payoutsJSON(p []Payout) []byte { raw, _ := json.Marshal(p); return raw }
