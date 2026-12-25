package finance

// Who approves a branch's budgets. Finance → Settings names them; until it does, the people who approve that side's
// refunds do (Нурсауле for Mongolia, Индра for Seoul; Settings → Rules), then the directors. So a request always has
// someone who can answer it, and the dashboard says who.

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/approvers"
)

// BudgetApprovers: From is "settings" (chosen for budgets), "rules" (the refund approvers), "directors", or "" when
// nobody but the admins can approve.
type BudgetApprovers struct {
	IDs   []string `json:"ids"`
	Names []string `json:"names"`
	From  string   `json:"from"`
}

func (m *Module) budgetApprovers(ctx context.Context, s Settings) (map[string]BudgetApprovers, error) {
	now, err := approvers.Load(ctx, m.d.DB)
	if err != nil {
		return nil, err
	}
	rows, err := m.d.DB.Query(ctx, `
		select a.id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), s.teams,
		       coalesce(s.bitrix_user_id, (select t.bitrix_user_id from app.crm_bitrix_tokens t where t.account_id = s.account_id), 0)
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.active and s.role <> 'viewer' and a.deleted_at is null order by 2, 1`)
	if err != nil {
		return nil, err
	}
	type person struct {
		id, name string
		teams    []string
		bitrix   int64
	}
	staff, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (person, error) {
		var p person
		err := r.Scan(&p.id, &p.name, &p.teams, &p.bitrix)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	pick := func(from string, is func(person) bool) BudgetApprovers {
		out := BudgetApprovers{IDs: []string{}, Names: []string{}, From: from}
		for _, p := range staff {
			if is(p) {
				out.IDs, out.Names = append(out.IDs, p.id), append(out.Names, p.name)
			}
		}
		return out
	}
	named := func(branch string) BudgetApprovers {
		if b := pick("settings", func(p person) bool { return s.Approvers.Budget.has(branch, p.id) }); len(b.IDs) > 0 {
			return b
		}
		return pick("rules", func(p person) bool { return p.bitrix != 0 && slices.Contains(now.For(branch), p.bitrix) })
	}
	out := map[string]BudgetApprovers{}
	for _, b := range branches {
		x := named(b)
		if b == "kr" && now.SeoulAway {
			for i, id := range out["mn"].IDs { // branches: mn comes first
				if !slices.Contains(x.IDs, id) {
					x.IDs, x.Names = append(x.IDs, id), append(x.Names, out["mn"].Names[i])
				}
			}
		}
		if len(x.IDs) == 0 {
			x = pick("directors", func(p person) bool { return slices.Contains(p.teams, "mgmt") })
		}
		if len(x.IDs) == 0 {
			x.From = ""
		}
		out[b] = x
	}
	return out, nil
}

func otherBranch(b string) string {
	if b == "kr" {
		return "mn"
	}
	return "kr"
}

// approvesBudget: the person may answer this request. Nobody answers their own, so when a side's only approver is the
// one who asks, the other side's approver answers.
func (a access) approvesBudget(b BudgetRequest) bool {
	if b.RequestedBy == a.AccountID {
		return false
	}
	if a.Admin || slices.Contains(a.BudgetApprover, b.Branch) {
		return true
	}
	return slices.Contains(a.BudgetApprover, otherBranch(b.Branch)) &&
		!slices.ContainsFunc(a.budgetBy[b.Branch].IDs, func(id string) bool { return id != b.RequestedBy })
}
