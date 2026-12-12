package training

import (
	"context"
	"net/http"
	"slices"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type staffAccess struct {
	Admin     bool
	Manager   bool
	InSurgalt bool
	ReadOnly  bool
}

func (a staffAccess) canView() bool          { return a.Admin || a.InSurgalt }
func (a staffAccess) canOperate() bool       { return !a.ReadOnly && a.canView() }
func (a staffAccess) canManageCatalog() bool { return !a.ReadOnly && (a.Admin || (a.Manager && a.InSurgalt)) }

type accessCtxKey struct{}

func staffAccessFrom(ctx context.Context) staffAccess {
	a, _ := ctx.Value(accessCtxKey{}).(staffAccess)
	return a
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
