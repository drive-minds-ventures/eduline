package devseed

import (
	"context"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

// demoStaff: one sign-in per kind of work, so the dashboard can be tried as each of them. The numbers are the demo
// portal's people, whose students they then have.
var demoStaff = []struct {
	email, name, role, team string
	bitrixUser              int64
}{
	{"d2mn@example.com", "Оюука Б.", "staff", "d2mn", 21},
	{"d2mn.manager@example.com", "Мөнх-Эрдэнэ С.", "manager", "d2mn", 22},
	{"d2kr@example.com", "Минжи Ж.", "staff", "d2kr", 31},
	{"d2kr.manager@example.com", "Хонгор Э.", "manager", "d2kr", 32},
	{"d4mn@example.com", "Сарнай Д.", "staff", "d4mn", 11},
	{"d4mn.manager@example.com", "Тэмүүжин Б.", "manager", "d4mn", 12},
	{"customers@example.com", "Мишээл Х.", "staff", "cc", 71},
	{"accounting.mn@example.com", "Болор Н.", "accountant", "acc_mn", 51},
	{"accounting.kr@example.com", "Уянга М.", "accountant", "acc_kr", 61},
	{"documents@example.com", "Солонго Б.", "staff", "docs", 63},
	{"kt@example.com", "Баясгалан Ч.", "staff", "kt", 81},
}

// seedStaff adds the demo portal's people, each once: what was changed on them since stays.
func seedStaff(ctx context.Context, d *deps.Deps, passwordHash string) error {
	for _, s := range demoStaff {
		if _, err := d.DB.Exec(ctx, `
			with a as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'staff', $1) on conflict do nothing returning id),
			     c as (insert into app.credentials (account_id, password_hash) select id, $2 from a)
			insert into app.staff_members (account_id, role, dashboard_role, teams, display_name, bitrix_user_id)
			select id, 'consultant', $3, array[$4], $5, case when exists (select 1 from app.staff_members where bitrix_user_id = $6) then null else $6::bigint end from a`,
			s.email, passwordHash, s.role, s.team, s.name, s.bitrixUser); err != nil {
			return err
		}
	}
	return nil
}
