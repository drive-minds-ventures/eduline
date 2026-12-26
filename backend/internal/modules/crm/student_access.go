package crm

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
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

// KTOutsider: KT's own person (team KT and no other, not an admin). They are not Eduline's staff: of the app's students
// they find only those who asked for a KT number or agreed to one (KTStudents), whatever their role in the team.
func KTOutsider(p Persona) bool {
	return p.Role != RoleAdmin && len(p.Teams) > 0 && !slices.ContainsFunc(p.Teams, func(t string) bool { return t != "kt" })
}

// KTStudents is an SQL condition on app.students s: the student asked for a KT number in the app or has one, wrote to
// the KT agent, or has "wants a Korean number" on their record or an item in Bitrix24's Korean number pipelines.
var KTStudents = fmt.Sprintf(`(exists (select 1 from app.kt_deals k where k.student_id = s.account_id)
	or exists (select 1 from app.conversations c join app.messages x on x.conversation_id = c.id and x.sender_id = s.account_id
		where c.student_id = s.account_id and c.program = 'kt')
	or (s.bitrix_contact_id is not null and exists (select 1 from app.crm_records r
		where r.entity_type_id in (%d, %d) and r.deleted_at is null and r.fields->>'contactId' = s.bitrix_contact_id::text
			and ((r.entity_type_id = %[1]d and (r.fields->>'categoryId' = '47' or r.fields->>'%[3]s' = '%[4]d'))
				or (r.entity_type_id = %[2]d and (r.fields->>'categoryId' = '%[5]d' or r.fields->>'%[6]s' in ('Y', '1', 'true')))))))`,
	spD4, spD2MN, ktSimField, ktSimYes, ktD2KTCategory, ktWantField)

// AskedForKT: KTStudents, for one student.
func AskedForKT(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, studentID string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from app.students s where s.account_id::text = $1 and `+KTStudents+`)`, studentID).Scan(&ok)
	return ok, err
}

// ReadsAppStudent: ReadsStudent, and those who work from the list of app users: managers (appAccessFor), KT agents for
// a student who asked for KT, and the accountants for a student with a KT number.
func (m *Module) ReadsAppStudent(r *http.Request, studentID string) (bool, error) {
	_, p, err := LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return false, err
	}
	if appAccessFor(p).Users {
		return true, nil
	}
	if slices.Contains(p.Teams, "kt") {
		if ok, err := AskedForKT(r.Context(), m.d.DB, studentID); ok || err != nil {
			return ok, err
		}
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
	if err != nil || (IsManager(p) && !KTOutsider(p)) {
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

// AppUsersOnly guards the list of app users: managers (appAccessFor), and KT agents, who see KTStudents only
// (OnlyKTStudents).
func AppUsersOnly(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) {
		_, p, err := LoadPersona(r.Context(), pool, r)
		return err == nil && (appAccessFor(p).Users || slices.Contains(p.Teams, "kt")), err
	})
}

// OnlyKTStudents: this person's list of app users is limited to KTStudents.
func OnlyKTStudents(r *http.Request, pool *pgxpool.Pool) (bool, error) {
	_, p, err := LoadPersona(r.Context(), pool, r)
	return err == nil && !appAccessFor(p).Users, err
}

// OnlyKTPerson: KT's own person is asking (KTOutsider).
func OnlyKTPerson(r *http.Request, pool *pgxpool.Pool) (bool, error) {
	_, p, err := LoadPersona(r.Context(), pool, r)
	return err == nil && KTOutsider(p), err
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

// EdulineOnly refuses KT's own people (KTOutsider): correcting a student's account and reading their parents is
// Eduline's work.
func EdulineOnly(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) {
		kt, err := OnlyKTPerson(r, pool)
		return err == nil && !kt, err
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

// SeesAppUsers: this person has the whole list of app users (AppUsersOnly); KT's people have KTStudents of it.
func SeesAppUsers(p Persona) bool { return appAccessFor(p).Users }
