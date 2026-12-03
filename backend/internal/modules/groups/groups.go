// Package groups — Module 3: groups & packages (admin-editable), the student's group choice and home.
// Owner: Bel. Package names arrive 16 Jan: seed placeholders until then.
package groups

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

// PublicRoutes need no token: the group picker shows before sign-up.
func (m *Module) PublicRoutes(r chi.Router) {
	r.Get("/groups", httpx.H(m.list))
}

func (m *Module) Routes(r chi.Router) {
	r.Get("/home", httpx.NotImplemented("Bel")) // group + next step on top + banners + feed preview
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/groups", httpx.H(m.list))
	r.With(auth.RequireStaff(auth.RoleEditor)).Patch("/groups/{groupID}", httpx.NotImplemented("Bel"))
	r.With(auth.RequireStaff(auth.RoleEditor)).Post("/packages", httpx.NotImplemented("Bel"))
	r.With(auth.RequireStaff(auth.RoleEditor)).Patch("/packages/{packageID}", httpx.NotImplemented("Bel"))
}

type pkg struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type group struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Mascot   *string `json:"mascot"`
	Packages []pkg   `json:"packages"`
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `
		select g.id, g.name, g.mascot, p.id::text, p.name, p.description
		from app.groups g left join app.packages p on p.group_id = g.id and p.active
		where g.active order by g.sort, p.sort`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []*group{}
	byID := map[string]*group{}
	for rows.Next() {
		var g group
		var pid, pname, pdesc *string
		if err := rows.Scan(&g.ID, &g.Name, &g.Mascot, &pid, &pname, &pdesc); err != nil {
			return err
		}
		cur, ok := byID[g.ID]
		if !ok {
			g.Packages = []pkg{}
			cur = &g
			byID[g.ID] = cur
			out = append(out, cur)
		}
		if pid != nil {
			cur.Packages = append(cur.Packages, pkg{ID: *pid, Name: *pname, Description: *pdesc})
		}
	}
	return httpx.OK(w, out)
}
