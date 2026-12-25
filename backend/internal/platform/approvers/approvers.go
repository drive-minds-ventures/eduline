// Package approvers says who approves money on each side: refunds of Seoul's service fee and Seoul's budgets, and
// every other refund and Mongolia's budgets (Cyberio, 25 Dec 2026). Two settings hold it, because the to-dos, the
// refund lists (modules/crm) and the budgets (modules/finance) all go by the same people.
package approvers

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// People are Bitrix24 user numbers: the to-dos and the students' records know staff by them.
type People struct {
	Seoul    []int64 `json:"seoul"`
	Mongolia []int64 `json:"mongolia"`
}

// Default: Индра (47) for Seoul, Нурсауле (1) for Mongolia, as the Bitrix24 robots had it.
var Default = People{Seoul: []int64{47}, Mongolia: []int64{1}}

var people = orgset.Table(orgset.Def{Key: "refunds.approvers", Group: "refunds",
	Label: orgset.Text{MN: "Буцаалт, төсөв батлах хүмүүс", EN: "Who approves refunds and budgets", KO: "환불·예산 승인자"},
	Hint: orgset.Text{MN: "Буцаалтын хүсэлтийг зөвхөн өөр өөрийн талынхаа хүн харж, батална. Төсвийн батлагчийг Санхүү → Тохиргоонд тусад нь сонгоогүй бол энэ хүмүүс батална.",
		EN: "Each sees and approves only their own side's refunds. They approve that side's budgets too, unless Finance → Settings names someone else."}},
	"approvers", Default, func(p People) error {
		if len(p.Seoul) == 0 || len(p.Mongolia) == 0 {
			return errors.New("Тал бүрд дор хаяж нэг хүн сонгоно уу.") //nolint:staticcheck // shown to the person as it is
		}
		for _, id := range append(slices.Clone(p.Seoul), p.Mongolia...) {
			if id <= 0 {
				return errors.New("Хүнээ жагсаалтаас сонгоно уу.") //nolint:staticcheck // shown to the person as it is
			}
		}
		return nil
	})

var seoulAway = orgset.Switch(orgset.Def{Key: "refunds.seoul_away", Group: "refunds", Managers: true,
	Label: orgset.Text{MN: "Сөүлийн батлагч эзгүй байна", EN: "Seoul's approver is away", KO: "서울 승인자 부재 중"},
	Hint: orgset.Text{MN: "Асаасан үед Монголын батлагч Сөүлийн буцаалт, төсвийг ч харж батална. Буцаж ирэхэд нь унтраана.",
		EN: "While on, Mongolia's approver also sees and approves Seoul's refunds and budgets. Turn it off when they are back."}}, false)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Now is who approves at this moment.
type Now struct {
	People
	SeoulAway bool
}

func Load(ctx context.Context, q querier) (Now, error) {
	var n Now
	var err error
	if n.People, err = people.Get(ctx, q); err != nil {
		return n, err
	}
	n.SeoulAway, err = seoulAway.Get(ctx, q)
	return n, err
}

// For: the Bitrix24 users who approve that branch's money now ("kr" or "mn"). While Seoul's approver is away,
// Mongolia's is there for them too.
func (n Now) For(branch string) []int64 {
	if branch != "kr" {
		return n.Mongolia
	}
	out := slices.Clone(n.Seoul)
	if n.SeoulAway {
		for _, id := range n.Mongolia {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// HidesRefunds: the side whose refunds this person doesn't see, "kr", "mn" or "" (nobody but the approvers is limited).
func (n Now) HidesRefunds(bitrixUser *int64) string {
	if bitrixUser == nil {
		return ""
	}
	seoul, mongolia := slices.Contains(n.For("kr"), *bitrixUser), slices.Contains(n.Mongolia, *bitrixUser)
	switch {
	case seoul && !mongolia:
		return "mn"
	case mongolia && !seoul:
		return "kr"
	}
	return ""
}
