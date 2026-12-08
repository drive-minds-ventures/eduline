package crm

// Module serves the staff dashboard's Bitrix24 side under /admin/v1/crm (it used to be the Cloudflare
// Worker in apps/admin/worker). Student information stays in Bitrix24: these routes read it live, show each
// person only what their teams and role allow (perms.go), and keep the dashboard's own data (saved views,
// the change log) in Postgres. The JSON shapes are the Worker's, so the web app moves over unchanged.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct {
	d      *deps.Deps
	portal *portalCache
	cache  *ttlCache
	lists  *listCache
}

func New(d *deps.Deps) *Module {
	return &Module{d: d, portal: &portalCache{}, cache: newTTLCache(), lists: newListCache()}
}

// Routes: none for students; the dashboard is staff only.
func (m *Module) Routes(chi.Router) {}

// AdminRoutes: every change needs a staff role that may write (viewers only read, as everywhere under /admin/v1).
func (m *Module) AdminRoutes(r chi.Router) {
	write := auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor)
	r.Route("/crm", func(r chi.Router) {
		r.Use(m.withPersona)
		r.Get("/me", httpx.H(m.me))
		r.Get("/portal", httpx.H(m.getPortal))
		r.Get("/users", httpx.H(m.users))
		r.Get("/list-options/{iblockID}", httpx.H(m.listOptionsRoute))
		r.Get("/records", httpx.H(m.records))
		r.Get("/record/{et}/{id}", httpx.H(m.record))
		r.Get("/search", httpx.H(m.search))
		r.Get("/mywork", httpx.H(m.mywork))
		r.Get("/cheer", httpx.H(m.cheer))
		r.Get("/flow/extras/{et}/{id}", httpx.H(m.extras))
		r.Get("/flow/school/{key}", httpx.H(m.schoolPrefs))
		r.Get("/flow/kr/followups", httpx.H(m.krFollowups))
		r.Get("/views", httpx.H(m.listViews))
		r.With(write).Post("/views", httpx.H(m.createView))
		r.With(write).Patch("/views/{id}", httpx.H(m.patchView))
		r.With(write).Delete("/views/{id}", httpx.H(m.deleteView))
		r.Get("/log", httpx.H(m.log))

		// Dashboard admins only (the person's own role, not who they are viewing as).
		r.Route("/admin", func(r chi.Router) {
			r.Use(requireActualAdmin)
			r.With(write).Post("/view-as", httpx.H(m.setViewAs))
			r.With(write).Delete("/view-as", httpx.H(m.clearViewAs))
			r.With(write).Post("/refresh-portal", httpx.H(m.refreshPortal))
			r.Get("/health", httpx.H(m.health))
		})
	})
}

func requireActualAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !actualFrom(r.Context()).IsAdmin() {
			httpx.WriteError(w, r, httpx.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
