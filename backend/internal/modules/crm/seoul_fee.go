package crm

// The registration fee of a Seoul (C9) student's chosen schools, as the owner decided it on 25 Dec 2026. The dashboard's
// sheet works the same amounts out (apps/admin/shared/sheetMoney.ts, seoulFees); testdata/seoul_fees.json checks both.

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

func krwSetting(key, mn, en, ko, hintMN, hintEN, hintKO string, fallback float64) orgset.Setting[float64] {
	return orgset.Number(orgset.Def{Key: key, Group: "fees", Unit: "KRW", Max: 1e8, Managers: true, Team: "d2kr",
		Label: orgset.Text{MN: mn, EN: en, KO: ko}, Hint: orgset.Text{MN: hintMN, EN: hintEN, KO: hintKO}}, fallback)
}

var (
	seoulMissing = krwSetting("fees.kr.missing_price", "D2 Солонгос: үнэ нь жагсаалтад байхгүй сургууль", "D2 Korea: a school with no price in the list", "D2 한국: 목록에 가격이 없는 학교",
		"Сургууль, хөтөлбөрийн үнэ «Үнэ» хэсэгт байхгүй бол гэрээнд энэ дүн орно. Үнэгүй сургуулийг жагсаалтад 0 гэж бичнэ.",
		"The contract takes this when Prices has no row for the school and programme. A free school is written there as 0.",
		"가격 목록에 학교·과정이 없으면 계약서에 이 금액이 들어갑니다. 무료 학교는 목록에 0으로 적습니다.", 300000)
	seoulFreeStep = krwSetting("fees.kr.free_step", "D2 Солонгос: 2 дахь үнэгүй сургуулиас эхлэн тус бүр", "D2 Korea: each free school after the first", "D2 한국: 두 번째 무료 학교부터 학교당",
		"Эхний үнэгүй сургууль 0. Дараагийн үнэгүй сургууль бүр энэ дүнг нэмнэ: 2 бол нэг, 3 бол хоёр удаа.",
		"The first free school costs nothing. Every further one adds this much: once for 2 schools, twice for 3.",
		"첫 무료 학교는 0원이고, 이후 무료 학교마다 이 금액이 더해집니다.", 50000)
	seoulFull = krwSetting("fees.kr.full_price", "D2 Солонгос: бүтэн үнэ", "D2 Korea: the full fee", "D2 한국: 전액",
		"Энэ үнэтэй (эсвэл түүнээс үнэтэй) сургуулийн хоёр дахиас нь хөнгөлөлттэй үнэ мөрдөнө. Үүнээс хямд сургууль хөнгөлөлтгүй.",
		"Schools at this price or above cost less from the second one on. Cheaper schools get no such discount.",
		"이 금액 이상의 학교는 두 번째부터 할인됩니다. 더 저렴한 학교는 할인되지 않습니다.", 300000)
	seoulFullAgain = krwSetting("fees.kr.full_again", "D2 Солонгос: бүтэн үнэтэй 2 дахь сургуулиас эхлэн тус бүр", "D2 Korea: each full-fee school after the first", "D2 한국: 두 번째 전액 학교부터 학교당",
		"Бүтэн үнэтэй хоёр дахь сургуулиас эхлэн нэг сургуулийн үнэ.", "What the second and every later full-fee school costs.", "두 번째 이후 전액 학교의 금액입니다.", 150000)
	seoulCancelled = krwSetting("fees.kr.cancelled", "D2 Солонгос: гэрээ бүхэлдээ цуцлахад суутгах", "D2 Korea: kept when a whole contract is cancelled", "D2 한국: 계약 전체 취소 시 공제",
		"Багийн хүснэгтийн төлбөрийн хуудсанд цуцалсан гэрээнд бичигдэнэ.", "Shown on a cancelled contract in the team's payment sheet.", "팀 결제 시트의 취소된 계약에 표시됩니다.", 50000)
)

// seoulRules are the settings behind the Seoul fee.
type seoulRules struct {
	Missing   float64 `json:"missing"`
	Step      float64 `json:"step"`
	Full      float64 `json:"full"`
	FullAgain float64 `json:"fullAgain"`
	Cancelled float64 `json:"cancelled"`
}

func loadSeoulRules(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (seoulRules, error) {
	var out seoulRules
	for _, x := range []struct {
		to *float64
		s  orgset.Setting[float64]
	}{{&out.Missing, seoulMissing}, {&out.Step, seoulFreeStep}, {&out.Full, seoulFull}, {&out.FullAgain, seoulFullAgain}, {&out.Cancelled, seoulCancelled}} {
		v, err := x.s.Get(ctx, q)
		if err != nil {
			return out, err
		}
		*x.to = v
	}
	return out, nil
}

// ruleFor is the price row a contract takes for a school (its option in any of the five lists) and a programme: the
// programme's own row, else the "any programme" one, else none (the "missing price" setting then decides). school is the
// lowest option of all its rows, 0 when it has none: the lists give one school another id in each slot, and its rows
// hold them all. Settings → Prices shows prices by this same lookup (school_prices.go).
func ruleFor(rules []priceRule, option int32, program string) (rule *priceRule, school int32) {
	var general *priceRule
	for i := range rules {
		r := &rules[i]
		if !slices.Contains(r.SchoolIDs, option) {
			continue
		}
		if low := slices.Min(r.SchoolIDs); school == 0 || low < school {
			school = low
		}
		if r.Program == program && rule == nil {
			rule = r
		}
		if r.Program == "*" && general == nil {
			general = r
		}
	}
	if rule == nil {
		rule = general
	}
	return rule, school
}

// seoulFees is a row per chosen school, in slot order:
//   - its price for the deal's programme, else its price for any programme, else the "missing price" setting. Only a
//     price of 0 in the list makes a school free;
//   - free schools are counted among themselves: the first costs nothing, each further one the step;
//   - so are full-fee schools: the first costs its price, each further one "full again";
//   - any other price (₩100,000) is charged in full, however many there are;
//   - a school chosen twice pays once.
func seoulFees(deal item, rules []priceRule, set seoulRules) []feeRow {
	program := jsString(first(deal[fProgram]))
	discount := DealDiscount(deal)
	seen := map[string]bool{}
	free, full := 0, 0
	var out []feeRow
	for n, s := range wonSlots {
		school := jsString(first(deal[s.school]))
		id, err := strconv.ParseInt(school, 10, 32)
		if bxEmpty(school) || err != nil || (n == 1 && school == noSecondSchool) {
			continue
		}
		price, product, key := set.Missing, 0, "option:"+school
		rule, first := ruleFor(rules, int32(id), program)
		if first != 0 {
			key = "school:" + strconv.Itoa(int(first))
		}
		if rule != nil {
			price, product = rule.Price, rule.ProductID
		}
		if school == otherSchool[n] {
			if key = "other:" + strings.ToLower(strings.TrimSpace(jsString(deal[s.other]))); key == "other:" {
				key += strconv.Itoa(n)
			}
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		listed := price
		switch {
		case price == 0:
			if free > 0 {
				price = set.Step
			}
			free++
		case price >= set.Full:
			if full > 0 {
				price = min(price, set.FullAgain)
			}
			full++
		}
		if price != listed || product == 0 {
			product = productFor(price)
		}
		out = append(out, feeRow{ProductID: product, Price: price, Discount: discount, School: school})
	}
	return out
}
