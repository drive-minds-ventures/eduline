package crm

// What the company changes itself about the journey after the contract (Settings → Rules).

import (
	"context"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// D-4 stays are extended by attendance: below 70% immigration may refuse it (the student then has to leave). The
// schools print the same limit, e.g. https://koreansli.skku.edu/ksli_eng/program/visa.do ("Visa extension may be
// restricted if attendance rate is below 70%"). We warn well before it.
var (
	attendanceLegal = orgset.Number(orgset.Def{Key: "times.d4_attendance_legal", Group: "times", Unit: "%", Min: 1, Max: 100, Managers: true,
		Label: orgset.Text{MN: "D4: ирцийн хуулийн доод хязгаар", EN: "D4: legal attendance limit", KO: "D4: 법정 출석률 기준"},
		Hint:  orgset.Text{MN: "Үүнээс доош бол визний сунгалт татгалзагдаж, буцаагдаж болзошгүй.", EN: "Below it, the stay may not be extended and the student may have to leave."}}, 70)
	attendanceUrgent = orgset.Number(orgset.Def{Key: "times.d4_attendance_urgent", Group: "times", Unit: "%", Min: 1, Max: 100, Managers: true,
		Label: orgset.Text{MN: "D4: ирц яаралтай (улаан)", EN: "D4: attendance, urgent (red)", KO: "D4: 출석률 긴급 (빨강)"},
		Hint:  orgset.Text{MN: "Ирц үүнээс доош бол зөвлөхийн нүүрт улаанаар гарна.", EN: "Below it, the warning on the consultant's home page is red."}}, 75)
	attendanceWarn = orgset.Number(orgset.Def{Key: "times.d4_attendance_warn", Group: "times", Unit: "%", Min: 1, Max: 100, Managers: true,
		Label: orgset.Text{MN: "D4: ирц анхааруулах", EN: "D4: attendance, first warning", KO: "D4: 출석률 1차 경고"},
		Hint:  orgset.Text{MN: "Ирц үүнээс доош бол зөвлөхөд «сурагч, гэр бүлтэй нь холбогдох» гэж сануулна.", EN: "Below it, the consultant is told to contact the student and the family."}}, 80)

	feeValidDays = orgset.Number(orgset.Def{Key: "times.registration_fee_valid", Group: "times", Unit: "days", Min: 30, Max: 1500, Managers: true,
		Label: orgset.Text{MN: "Бүртгэлийн хураамж хүчинтэй хугацаа", EN: "How long the registration fee is valid", KO: "등록비 유효 기간"},
		Hint:  orgset.Text{MN: "Гэрээний өдрөөс тоолно (D2 Монгол, D4 гэрээний 5.2).", EN: "Counted from the contract's date (clause 5.2 of the D2 Mongolia and D4 contracts)."}}, 365)
	feeWarnDays = orgset.Number(orgset.Def{Key: "times.registration_fee_warn", Group: "times", Unit: "days", Min: 1, Max: 365, Managers: true,
		Label: orgset.Text{MN: "Бүртгэлийн хураамж дуусахаас хэд хоногийн өмнө сануулах", EN: "Warn this long before the registration fee runs out", KO: "등록비 만료 전 알림"},
		Hint:  orgset.Text{MN: "Зөвлөхийн нүүр хуудсанд гарна.", EN: "Shown on the consultant's home page."}}, 60)

	pickupHours = orgset.Number(orgset.Def{Key: "times.pickup_together", Group: "times", Unit: "hours", Min: 1, Max: 24, Managers: true,
		Label: orgset.Text{MN: "Тосох: хэдэн цагийн зайтай буусныг нэг машинд бодох", EN: "Pick-up: landings this close go together", KO: "픽업: 함께 태울 도착 간격"},
		Hint:  orgset.Text{MN: "«Нислэг, тосох» хуудас ингэж бүлэглэнэ.", EN: "How the arrivals page groups students."}}, 3)
	pickupMin = orgset.Number(orgset.Def{Key: "times.pickup_students", Group: "times", Min: 1, Max: 50, Managers: true,
		Label: orgset.Text{MN: "Тосох: машин явуулахад хэдэн сурагч хангалттай вэ", EN: "Pick-up: enough students to send a car", KO: "픽업: 차량 배차 최소 인원"},
		Hint:  orgset.Text{MN: "Зөвхөн зөвлөмж. Цөөн байсан ч машин явуулж болно.", EN: "A hint only: a car can be sent for fewer."}}, 3)

	seoulVisaFee = orgset.Number(orgset.Def{Key: "fees.seoul_visa", Group: "fees", Unit: "KRW", Min: 0, Max: 10_000_000, Managers: true,
		Label: orgset.Text{MN: "Сөүл салбараар виз зуучлуулах хураамж", EN: "Visa through the Seoul office", KO: "서울 지사 비자 대행료"},
		Hint:  orgset.Text{MN: "Тусдаа гэрээтэй. Шинээр нэмэхэд энэ дүн бичигдэнэ, хуучин нь хэвээр.", EN: "Has its own contract. New ones start with this amount; existing ones stay as they are."}}, 100_000)
)

type attendanceLimits struct {
	Warn   float64 `json:"warn"`
	Urgent float64 `json:"urgent"`
	Legal  float64 `json:"legal"`
}

func (m *Module) attendanceLimits(ctx context.Context) (l attendanceLimits, err error) {
	if l.Warn, err = attendanceWarn.Get(ctx, m.d.DB); err != nil {
		return l, err
	}
	if l.Urgent, err = attendanceUrgent.Get(ctx, m.d.DB); err != nil {
		return l, err
	}
	l.Legal, err = attendanceLegal.Get(ctx, m.d.DB)
	return l, err
}

// level: "" fine, "warn", "urgent", "legal" (already under the limit).
func (l attendanceLimits) level(attendance *float64) string {
	switch {
	case attendance == nil:
		return ""
	case *attendance < l.Legal:
		return "legal"
	case *attendance < l.Urgent:
		return "urgent"
	case *attendance < l.Warn:
		return "warn"
	}
	return ""
}
