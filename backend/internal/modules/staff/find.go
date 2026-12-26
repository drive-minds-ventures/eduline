package staff

import (
	"net/http"
	"slices"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/find"
)

// FoundAccount is someone who signed up in the app, found by the dashboard's search (modules/search).
type FoundAccount struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Phone     *string `json:"phone"`
	Email     *string `json:"email"`
	ContactID *int64  `json:"contactId"`
	Score     float64 `json:"score"`
	at        time.Time
}

// FindAccounts finds app users by name, phone or e-mail for those who have the list of them (crm.AppUsersOnly): managers
// everyone, KT's people only who asked for KT (listStudents). Nobody else finds any.
func (m *Module) FindAccounts(r *http.Request, q string, limit int) (found []FoundAccount, more bool, err error) {
	_, p, err := crm.LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return nil, false, err
	}
	all := crm.SeesAppUsers(p)
	if !all && !slices.Contains(p.Teams, "kt") {
		return []FoundAccount{}, false, nil
	}
	where := ""
	if !all {
		where = " and " + crm.KTStudents
	}
	fq := find.ParsePerson(q)
	rows, err := m.d.DB.Query(r.Context(), `select s.account_id::text, trim(s.last_name || ' ' || s.first_name), a.phone, a.email, s.bitrix_contact_id, s.created_at
		from app.students s join app.accounts a on a.id = s.account_id where a.deleted_at is null`+where)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var f FoundAccount
		if err := rows.Scan(&f.ID, &f.Name, &f.Phone, &f.Email, &f.ContactID, &f.at); err != nil {
			return nil, false, err
		}
		if f.Score, _ = fq.Score(find.NewPerson(f.Name, "", listed(f.Phone), listed(f.Email))); f.Score > 0 {
			if crm.KTOutsider(p) {
				f.ContactID = nil
			}
			found = append(found, f)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	found, more = find.Best(found, func(f FoundAccount) (float64, time.Time) { return f.Score, f.at }, limit)
	return found, more, nil
}

func listed(v *string) []string {
	if v == nil || *v == "" {
		return nil
	}
	return []string{*v}
}
