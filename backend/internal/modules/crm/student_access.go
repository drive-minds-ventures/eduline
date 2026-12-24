package crm

import (
	"context"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Who on staff may open a student of the app outside their card (contract, account, parents): the same people who may
// open the card. The card's own routes check the record (CanRead); these start from the app account.

// ReadsStudent: an admin, whoever may open one of the student's deals, and the Сургалт team for a student of the academy.
func (m *Module) ReadsStudent(r *http.Request, studentID string) (bool, error) {
	ctx := r.Context()
	_, p, err := LoadPersona(ctx, m.d.DB, r)
	if err != nil || IsAdmin(p) {
		return err == nil, err
	}
	var contact int64
	var academy bool
	err = m.d.DB.QueryRow(ctx, `select coalesce(bitrix_contact_id, 0),
		coalesce(group_id = 'academy', false) or exists (select 1 from app.student_programs where student_id = account_id and group_id = 'academy')
		from app.students where account_id::text = $1`, studentID).Scan(&contact, &academy)
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if academy && slices.Contains(p.Teams, "surgalt") {
		return true, nil
	}
	return m.opensContact(ctx, p, contact)
}

// ReadsAppStudent: ReadsStudent, and those who work from the list of app users: managers (appAccessFor) and KT agents, and the
// accountants for a student with a KT number.
func (m *Module) ReadsAppStudent(r *http.Request, studentID string) (bool, error) {
	if ok, err := ReadsAppUsers(r, m.d.DB); ok || err != nil {
		return ok, err
	}
	_, p, err := LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return false, err
	}
	if p.Role == RoleAccountant || slices.Contains(p.Teams, "acc_mn") || slices.Contains(p.Teams, "acc_kr") {
		var kt bool
		err := m.d.DB.QueryRow(r.Context(), `select exists (select 1 from app.kt_deals where student_id::text = $1)`, studentID).Scan(&kt)
		if kt || err != nil {
			return kt, err
		}
	}
	return m.ReadsStudent(r, studentID)
}

// ReadsContact: may this person open the card of the CRM contact (or are they a manager, who sees every app user)?
func (m *Module) ReadsContact(r *http.Request, contactID int64) (bool, error) {
	_, p, err := LoadPersona(r.Context(), m.d.DB, r)
	if err != nil || IsManager(p) {
		return err == nil, err
	}
	return m.opensContact(r.Context(), p, contactID)
}

func (m *Module) opensContact(ctx context.Context, p Persona, contactID int64) (bool, error) {
	if contactID == 0 {
		return false, nil
	}
	sel := append([]string{"id", "categoryId", "stageId", "assignedById"}, whereFields[2]...)
	deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, contactID, 0, outsideCC, sel, 50)
	if err != nil {
		return false, bitrixUnavailable(err)
	}
	return slices.ContainsFunc(deals, func(d item) bool { return CanRead(p, refOf(2, d)) }), nil
}

// ReadsAppUsers: may this person look through every app user? Managers (appAccessFor) and KT agents, who pick students
// for a KT number.
func ReadsAppUsers(r *http.Request, pool *pgxpool.Pool) (bool, error) {
	_, p, err := LoadPersona(r.Context(), pool, r)
	return err == nil && (appAccessFor(p).Users || slices.Contains(p.Teams, "kt")), err
}

// AppUsersOnly guards the list of app users.
func AppUsersOnly(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) { return ReadsAppUsers(r, pool) })
}

// AnnouncersOnly guards sending a push to students: managers, as the dashboard shows it.
func AnnouncersOnly(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) {
		_, p, err := LoadPersona(r.Context(), pool, r)
		return err == nil && appAccessFor(p).Announce, err
	})
}

// PostsAccess guards the app's news and posts: the content editors, and managers as the dashboard's menu shows them
// (appAccessFor). Someone whose app role is viewer only reads, a manager too.
func PostsAccess(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) {
		a, p, err := LoadPersona(r.Context(), pool, r)
		if err != nil {
			return false, err
		}
		if a.AppRole == auth.RoleAdmin || a.AppRole == auth.RoleEditor {
			return true, nil
		}
		return appAccessFor(p).Posts && (auth.SafeMethod(r.Method) || canWriteApp(a)), nil
	})
}

// GuardStudent lets a request for /…/{id}/… through when reads says yes for that student, else answers 403.
func GuardStudent(reads func(r *http.Request, studentID string) (bool, error)) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) { return reads(r, chi.URLParam(r, "id")) })
}

func guard(allow func(r *http.Request) (bool, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, err := allow(r)
			if err == nil && !ok {
				err = httpx.ErrForbidden
			}
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
