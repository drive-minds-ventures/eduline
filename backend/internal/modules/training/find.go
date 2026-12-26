package training

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/find"
)

// Found is a student of the academy the dashboard's search found (modules/search).
type Found struct {
	AccountID string  `json:"accountId"`
	Name      string  `json:"name"`
	Phone     *string `json:"phone"`
	Level     *string `json:"level"`
	ClassID   *string `json:"classId"`
	ClassName *string `json:"className"`
	Score     float64 `json:"score"`
}

// Find finds the academy's students by name, phone or e-mail: for a teacher their own classes' and the ones without a
// level yet, as in their list (adminListTrainingStudents). An admin viewing as someone finds what that person would.
func (m *Module) Find(r *http.Request, q string, limit int) (found []Found, more bool, err error) {
	ctx := r.Context()
	actual, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return nil, false, err
	}
	a := staffAccess{Admin: crm.IsAdmin(p), Manager: p.Role == crm.RoleManager, Accountant: p.Role == crm.RoleAccountant,
		InSurgalt: slices.Contains(p.Teams, "surgalt"), ReadOnly: actual.AppRole == auth.RoleViewer}
	fq := find.ParsePerson(q)
	if !a.canView() {
		return []Found{}, false, nil
	}
	me := &actual.AccountID
	if p.ViewAs != nil {
		me = nil
		if p.BitrixUserID != nil {
			var id string
			if err := m.d.DB.QueryRow(ctx, `select coalesce((select account_id::text from app.staff_members where active and bitrix_user_id = $1 limit 1), '')`, *p.BitrixUserID).Scan(&id); err != nil {
				return nil, false, err
			}
			if id != "" {
				me = &id
			}
		}
	}
	rows, err := m.d.DB.Query(ctx, `select s.account_id::text, trim(s.last_name || ' ' || s.first_name), a.phone, coalesce(a.email, ''), ec.level_code, cl.id, cl.name
		from app.students s join app.accounts a on a.id = s.account_id and a.deleted_at is null and a.kind = 'student'
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		left join lateral (select cc.id::text, cc.name from app.enrollments e join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
			where e.student_id = s.account_id and e.status in ('active', 'pending', 'paused')
			order by case e.status when 'active' then 0 when 'pending' then 1 else 2 end, e.created_at desc limit 1) cl on true
		where `+listedStudentSQL+` and ($1 or ec.id is null or `+strings.ReplaceAll(isMyStudentExpr, "$3", "$2")+`)`, a.canViewAllStudents(), me)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var f Found
		var email string
		if err := rows.Scan(&f.AccountID, &f.Name, &f.Phone, &email, &f.Level, &f.ClassID, &f.ClassName); err != nil {
			return nil, false, err
		}
		var phones []string
		if f.Phone != nil {
			phones = []string{*f.Phone}
		}
		if f.Score, _ = fq.Score(find.NewPerson(f.Name, "", phones, []string{email})); f.Score > 0 {
			found = append(found, f)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	found, more = find.Best(found, func(f Found) (float64, time.Time) { return f.Score, time.Time{} }, limit)
	return found, more, nil
}
