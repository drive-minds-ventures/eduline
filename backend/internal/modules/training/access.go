package training

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type staffAccess struct {
	Admin      bool
	Manager    bool
	Accountant bool
	InSurgalt  bool
	ReadOnly   bool
}

func (a staffAccess) canView() bool { return a.Admin || a.InSurgalt }
func (a staffAccess) canOperate() bool {
	return !a.ReadOnly && (a.Admin || (a.InSurgalt && !a.Accountant))
}
func (a staffAccess) canManageCatalog() bool {
	return !a.ReadOnly && (a.Admin || (a.Manager && a.InSurgalt))
}
func (a staffAccess) canViewAllStudents() bool {
	return a.Admin || a.Manager || a.Accountant || a.ReadOnly
}

const classHasMarkableStudentsSQL = `exists (
	select 1 from app.enrollments e
	where e.class_id = cc.id and e.status in ('active', 'paused', 'completed', 'failed')
)`

type accessCtxKey struct{}

func staffAccessFrom(ctx context.Context) staffAccess {
	a, _ := ctx.Value(accessCtxKey{}).(staffAccess)
	return a
}

// callerCanOperateClass mirrors RequireStaff(consultant, editor) + canOperate + ensureClassOperatorAccess
// using pre-fetched ownership (t.account_id = caller account ID, deleted_at is null).
func callerCanOperateClass(ctx context.Context, p auth.Principal, classTeacherID *string, ownsClass bool) bool {
	staffOK := p.StaffRole == auth.RoleAdmin || p.StaffRole == auth.RoleConsultant || p.StaffRole == auth.RoleEditor
	a := staffAccessFrom(ctx)
	if !staffOK || !a.canOperate() {
		return false
	}
	if a.Admin || a.Manager || classTeacherID == nil || *classTeacherID == "" {
		return true
	}
	return ownsClass
}

// ensureClassOperatorAccess lets admins and surgalt managers mutate any class,
// while surgalt teachers may only mutate unassigned classes or classes assigned to themselves.
func ensureClassOperatorAccess(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, accountID string, classTeacherID *string) error {
	a := staffAccessFrom(ctx)
	if a.Admin || a.Manager || classTeacherID == nil || *classTeacherID == "" {
		return nil
	}
	var owns bool
	if err := q.QueryRow(ctx, `
		select exists (
			select 1 from app.teachers
			where id = $1 and account_id = $2 and deleted_at is null
		)`, *classTeacherID, accountID).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return httpx.ErrForbidden
	}
	return nil
}

// ensureSessionOperatorAccess allows admins, surgalt managers, unassigned classes,
// and teachers who own either the class OR the specific session (substitute teachers).
func ensureSessionOperatorAccess(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, accountID string, classTeacherID *string, sessionTeacherID *string) error {
	a := staffAccessFrom(ctx)
	if a.Admin || a.Manager || classTeacherID == nil || *classTeacherID == "" {
		return nil
	}
	ids := []string{*classTeacherID}
	if sessionTeacherID != nil && *sessionTeacherID != "" && *sessionTeacherID != *classTeacherID {
		ids = append(ids, *sessionTeacherID)
	}
	var owns bool
	if err := q.QueryRow(ctx, `
		select exists (
			select 1 from app.teachers
			where id = any($1::uuid[]) and account_id = $2 and deleted_at is null
		)`, ids, accountID).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return httpx.ErrForbidden
	}
	return nil
}

func (m *Module) withAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := auth.MustFrom(r.Context())
		a := staffAccess{
			Admin:    p.StaffRole == auth.RoleAdmin,
			ReadOnly: p.StaffRole == auth.RoleViewer,
		}
		var dashRole string
		var teams []string
		err := m.d.DB.QueryRow(r.Context(), `
			select dashboard_role, teams
			from app.staff_members
			where account_id = $1 and active = true`, p.AccountID).Scan(&dashRole, &teams)
		if db.IsNoRows(err) {
			httpx.WriteError(w, r, httpx.ErrForbidden)
			return
		}
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if dashRole == "admin" {
			a.Admin = true
		}
		a.Manager = dashRole == "manager"
		a.Accountant = dashRole == "accountant"
		a.InSurgalt = slices.Contains(teams, "surgalt")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accessCtxKey{}, a)))
	})
}

func requireTrainingAccess(check func(staffAccess) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(staffAccessFrom(r.Context())) {
				httpx.WriteError(w, r, httpx.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
