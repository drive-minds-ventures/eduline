package crm

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// The deal's discount % (Урамшуулал) is for events and promotions. A consultant types any percentage, but only while
// their team's managers have it switched on; it can end by itself on a day. Managers and admins type it any time.

// discountWindow is a team's switch. Until: the last day it is open, "" = until someone switches it off.
type discountWindow struct {
	On    bool   `json:"on"`
	Until string `json:"until"`
}

func (w discountWindow) open(now time.Time) bool {
	return w.On && (w.Until == "" || seoulDay(now) <= w.Until)
}

// discountTeams: whose switch opens the field on a deal of the pipeline.
var discountTeams = map[int]string{3: "surgalt", 5: "d4mn", 7: "d2mn", 9: "d2kr"}

var discountWindows = map[string]orgset.Setting[discountWindow]{
	"d2kr":    discountSetting("d2kr", "D2 Солонгос", "D2 Korea", "D2 한국"),
	"d2mn":    discountSetting("d2mn", "D2 Монгол", "D2 Mongolia", "D2 몽골"),
	"d4mn":    discountSetting("d4mn", "Хэлний бэлтгэл (D4)", "Language course (D4)", "어학연수 (D4)"),
	"surgalt": discountSetting("surgalt", "Сургалт", "Training centre", "교육 센터"),
}

func discountSetting(team, mn, en, ko string) orgset.Setting[discountWindow] {
	return orgset.Table(orgset.Def{Key: "fees.discount." + team, Group: "fees", Managers: true, Team: team,
		Label: orgset.Text{MN: "Хөнгөлөлт бичих эрх: " + mn, EN: "Consultants may give a discount: " + en, KO: "상담사 할인 입력: " + ko},
		Hint: orgset.Text{MN: "Урамшуулал, арга хэмжээний үед нээнэ. Нээлттэй үед багийн зөвлөх бүр гэрээ хийхээс өмнө дурын хувь бичиж чадна.",
			EN: "Open it for an event or a promotion. While it is open, every consultant of the team can type any percentage before the contract.",
			KO: "행사나 프로모션 때 켜세요. 켜져 있는 동안 팀의 모든 상담사가 계약 전에 할인율을 입력할 수 있습니다."}},
		"discount_window", discountWindow{}, func(w discountWindow) error {
			if w.Until != "" && !isDate(w.Until) {
				return errors.New("Дуусах өдрийг сонгоно уу.") //nolint:staticcheck // shown to the person as it is
			}
			return nil
		})
}

var errDiscountValue = httpx.BadRequest("Хөнгөлөлт 0-ээс 100 хувийн хооронд байна.")

// checkDiscount: may this person write that discount on the deal now. It says whether a manager went past the contract
// that is already made.
func (m *Module) checkDiscount(ctx context.Context, p *Portal, persona Persona, it item, v any, o writeOpts) (past bool, err error) {
	if s := discountText(v); s != "" {
		if d, err := strconv.ParseFloat(s, 64); err != nil || !(d >= 0 && d <= 100) {
			return false, errDiscountValue
		}
	}
	cat := int(num(it["categoryId"]))
	if !IsManager(persona) {
		open := false
		if s, ok := discountWindows[discountTeams[cat]]; ok {
			w, err := s.Get(ctx, m.d.DB)
			if err != nil {
				return false, err
			}
			open = w.open(time.Now())
		}
		if !open {
			return false, httpx.NewError(http.StatusForbidden, "discount_closed",
				"Хөнгөлөлтийн талбар одоо хаалттай. Багийн менежер урамшууллын үед нээнэ.")
		}
	}
	// The contract prints the fee, so a later discount would change nothing the student signed.
	contract, err := m.contractStageOf(ctx, p, cat)
	if err != nil {
		return false, err
	}
	if contract == "" || contractAhead(p, cat, contract, str(it["stageId"])) {
		return false, nil
	}
	if o.overrides(persona) {
		return true, nil
	}
	return false, overridable(persona, httpx.NewError(http.StatusConflict, "discount_late",
		"Гэрээ аль хэдийн хийгдсэн тул хөнгөлөлт гэрээний дүнг өөрчлөхгүй."))
}

// discountText is the field as text: Bitrix24 sends a number, a string or nothing.
func discountText(v any) string { return strings.TrimSpace(jsString(first(v))) }

// DealDiscount is the discount % on a deal, 0 without one.
func DealDiscount(deal map[string]any) float64 {
	d, _ := strconv.ParseFloat(discountText(deal[fDiscount]), 64)
	if !(d > 0) {
		return 0
	}
	return min(d, 100)
}
