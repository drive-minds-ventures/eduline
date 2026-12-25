package finance

// When each team's bonus is earned and what takes it back (Settings → Rules → Bonus and pay). A contract keeps the
// basis it was added with (fin_contracts.bonus_basis), and what a cancellation meant when it was recorded
// (bonus_on_cancel), so a change here only touches what happens from then on.

import (
	"context"
	"errors"
	"slices"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

const (
	onSigned = "signed"
	onPaid   = "paid"
	onVisa   = "visa"
)

// BonusRule: Earned is signed | paid | visa. Cancelled: a cancelled contract takes the bonus back. Declined: so does a
// student accepted by at least one university who enrols in none (Seoul only: the other teams have no such answer).
type BonusRule struct {
	Team      string `json:"team"`
	Earned    string `json:"earned"`
	Cancelled bool   `json:"cancelled"`
	Declined  bool   `json:"declined"`
}

// Seoul: "deducted if the student is accepted to at least one school and decides not to apply to any of them. No other
// case." Mongolia (D2 and D4): earned at the visa.
var defaultBonusRules = []BonusRule{
	{Team: "d2mn", Earned: onVisa, Cancelled: true},
	{Team: "d4mn", Earned: onVisa, Cancelled: true},
	{Team: "d2kr", Earned: onSigned, Declined: true},
	{Team: "surgalt", Earned: onSigned, Cancelled: true},
}

var bonusRules = orgset.Table(orgset.Def{Key: "bonus.rules", Group: "bonus",
	Label: orgset.Text{MN: "Бонус хэзээ тооцогдож, хэзээ буцаагдах вэ", EN: "When a bonus is earned and taken back", KO: "보너스 지급 및 회수 시점"},
	Hint: orgset.Text{MN: "Өөрчлөлт зөвхөн шинэ гэрээнд үйлчилнэ. Өмнөх гэрээ хуучин журмаараа үлдэнэ.",
		EN: "A change applies to new contracts only. Contracts you already have keep the old rule.", KO: "변경 사항은 새 계약에만 적용됩니다. 기존 계약은 이전 규칙을 유지합니다."}},
	"bonus_rules", defaultBonusRules, checkBonusRules)

func checkBonusRules(rs []BonusRule) error {
	seen := []string{}
	for _, r := range rs {
		switch {
		case !slices.ContainsFunc(defaultBonusRules, func(d BonusRule) bool { return d.Team == r.Team }), slices.Contains(seen, r.Team):
			return errors.New("Баг буруу байна.") //nolint:staticcheck // shown to the person as it is
		case !slices.Contains([]string{onSigned, onPaid, onVisa}, r.Earned), r.Earned == onVisa && r.Team == "surgalt":
			return errors.New("Бонус хэзээ тооцогдохыг сонгоно уу.") //nolint:staticcheck // shown to the person as it is
		case r.Declined && r.Team != "d2kr":
			return errors.New("Сургуулиас татгалзсаныг зөвхөн Сөүлийн багт тооцно.") //nolint:staticcheck // shown to the person as it is
		}
		seen = append(seen, r.Team)
	}
	return nil
}

// bonusRule: the team's rule now; a team that has none earns at signing and loses it with the contract.
func (m *Module) bonusRule(ctx context.Context, team string) (BonusRule, error) {
	rs, err := bonusRules.Get(ctx, m.d.DB)
	if err != nil {
		return BonusRule{}, err
	}
	for _, list := range [][]BonusRule{rs, defaultBonusRules} {
		for _, r := range list {
			if r.Team == team {
				return r, nil
			}
		}
	}
	return BonusRule{Team: team, Earned: onSigned, Cancelled: true}, nil
}
