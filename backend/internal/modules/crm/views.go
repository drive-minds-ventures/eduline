package crm

// Saved sheet views: personal, or shared with a team (managers and admins share), and optionally
// with other teams (audience).

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const maxViewConfig = 20000

type viewRow struct {
	ID         int64           `json:"id"`
	OwnerEmail string          `json:"owner_email"`
	Team       string          `json:"team"`
	Name       string          `json:"name"`
	Config     json.RawMessage `json:"config"`
	Shared     bool            `json:"shared"`
	Audience   []string        `json:"audience"`
	FromTeam   *string         `json:"fromTeam"`
	Mine       bool            `json:"mine"`
	CanEdit    bool            `json:"canEdit"`
	ownerID    string
}

// mayEdit: the owner, a manager of the team a shared view belongs to, or an admin.
func mayEditView(a Actual, p Persona, v viewRow) bool {
	return v.ownerID == a.AccountID || (v.Shared && IsManager(p) && slices.Contains(p.Teams, v.Team)) || p.Role == RoleAdmin
}

const viewCols = `v.id, coalesce(a.email, ''), v.team, v.name, v.config, v.shared, v.audience, v.owner_id::text`

func scanView(row interface{ Scan(...any) error }) (viewRow, error) {
	var v viewRow
	err := row.Scan(&v.ID, &v.OwnerEmail, &v.Team, &v.Name, &v.Config, &v.Shared, &v.Audience, &v.ownerID)
	if v.Audience == nil {
		v.Audience = []string{}
	}
	return v, err
}

// GET /admin/v1/crm/views?team=: my views (in this team, or all of mine with no team), the team's shared
// views, and views other teams shared with it.
func (m *Module) listViews(w http.ResponseWriter, r *http.Request) error {
	a, p := actualFrom(r.Context()), personaFrom(r.Context())
	team := r.URL.Query().Get("team")
	rows, err := m.d.DB.Query(r.Context(), `select `+viewCols+`
		from app.crm_views v join app.accounts a on a.id = v.owner_id
		where (v.owner_id = $1 and (v.team = $2 or $2 = ''))
		   or (v.shared and v.team = $2)
		   or (v.shared and $2 <> '' and $2 = any(v.audience))
		order by v.shared desc, v.name`, a.AccountID, team)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []viewRow{}
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return err
		}
		if v.Team != team {
			t := v.Team
			v.FromTeam = &t
		}
		v.Mine = v.ownerID == a.AccountID
		v.CanEdit = mayEditView(a, p, v)
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

type viewIn struct {
	Team     string           `json:"team"`
	Name     *string          `json:"name"`
	Config   *json.RawMessage `json:"config"`
	Shared   *bool            `json:"shared"`
	Audience *[]string        `json:"audience"`
}

func viewConfig(raw *json.RawMessage) (json.RawMessage, error) {
	c := json.RawMessage("{}")
	if raw != nil && len(*raw) > 0 && string(*raw) != "null" {
		c = *raw
	}
	if len(c) > maxViewConfig {
		return nil, httpx.NewError(http.StatusBadRequest, "too_big", "The view is too big to save.")
	}
	return c, nil
}

// POST /admin/v1/crm/views {team, name, config, shared, audience}
func (m *Module) createView(w http.ResponseWriter, r *http.Request) error {
	a, p := actualFrom(r.Context()), personaFrom(r.Context())
	var in viewIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	name := ""
	if in.Name != nil {
		name = cut(strings.TrimSpace(*in.Name), 80)
	}
	if name == "" {
		return httpx.NewError(http.StatusBadRequest, "name", "Give the view a name.")
	}
	config, err := viewConfig(in.Config)
	if err != nil {
		return err
	}
	shared := in.Shared != nil && *in.Shared && IsManager(p)
	audience := []string{}
	if shared && in.Audience != nil {
		audience = cleanTeams(*in.Audience, in.Team)
	}
	var id int64
	if err := m.d.DB.QueryRow(r.Context(), `insert into app.crm_views (owner_id, team, name, config, shared, audience)
		values ($1, $2, $3, $4, $5, $6) returning id`, a.AccountID, in.Team, name, config, shared, audience).Scan(&id); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "id": id})
}

// editableView loads a view the caller may change, or answers 403 (also for a view that doesn't exist).
func (m *Module) editableView(r *http.Request) (viewRow, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return viewRow{}, httpx.ErrForbidden
	}
	v, err := scanView(m.d.DB.QueryRow(r.Context(), `select `+viewCols+`
		from app.crm_views v join app.accounts a on a.id = v.owner_id where v.id = $1`, id))
	if db.IsNoRows(err) {
		return v, httpx.ErrForbidden
	}
	if err != nil {
		return v, err
	}
	if !mayEditView(actualFrom(r.Context()), personaFrom(r.Context()), v) {
		return v, httpx.ErrForbidden
	}
	return v, nil
}

// PATCH /admin/v1/crm/views/{id} {name?, config?, shared?, audience?}
func (m *Module) patchView(w http.ResponseWriter, r *http.Request) error {
	v, err := m.editableView(r)
	if err != nil {
		return err
	}
	var in viewIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	name := v.Name
	if in.Name != nil {
		name = cut(*in.Name, 80)
	}
	config := v.Config
	if in.Config != nil {
		if config, err = viewConfig(in.Config); err != nil {
			return err
		}
	}
	shared := v.Shared
	if in.Shared != nil {
		shared = *in.Shared && IsManager(personaFrom(r.Context()))
	}
	audience := v.Audience
	switch {
	case !shared:
		audience = []string{}
	case in.Audience != nil:
		audience = cleanTeams(*in.Audience, v.Team)
	}
	if _, err := m.d.DB.Exec(r.Context(), `update app.crm_views set name = $2, config = $3, shared = $4, audience = $5 where id = $1`,
		v.ID, name, config, shared, audience); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// DELETE /admin/v1/crm/views/{id}
func (m *Module) deleteView(w http.ResponseWriter, r *http.Request) error {
	v, err := m.editableView(r)
	if err != nil {
		return err
	}
	if _, err := m.d.DB.Exec(r.Context(), `delete from app.crm_views where id = $1`, v.ID); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}
