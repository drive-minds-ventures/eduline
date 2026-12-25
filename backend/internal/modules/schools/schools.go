// Package schools — F11–F13: school list/search/filters and detail; admin editor, photos, stories.
// Owner: Cyber. The universities and the student app's university pages were seeded once by migration 00025 from
// the app's University Finder data; the database is their source now (universities.go serves the pages).
package schools

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct {
	d   *deps.Deps
	crm *crm.Module // Bitrix24's D4 rounds, the Seoul team's saved steps
}

func New(d *deps.Deps, c *crm.Module) *Module { return &Module{d: d, crm: c} }

func (m *Module) Routes(r chi.Router) {
	r.Get("/schools", httpx.H(m.list))
	r.Get("/schools/{slug}", httpx.H(m.detail))
	r.Get("/universities", httpx.H(m.universities))
	r.Get("/universities/{id}", httpx.H(m.university))
	r.Get("/study-fields", httpx.H(m.studyFields))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/schools", httpx.H(m.adminList)) // every school, hidden ones too, for the dashboard's Сургууль tab
	r.Get("/schools/export", httpx.H(m.adminExport))
	r.Get("/schools/{id}", httpx.H(m.adminGet))
	r.Get("/schools/{id}/pages/{pageID}", httpx.H(m.adminGetPage))
	r.Get("/schools/{id}/requirements/{degree}", httpx.H(m.adminGetRequirements))
	r.Get("/schools/{id}/history", httpx.H(m.adminHistory))
	r.Get("/school-info", httpx.H(m.infoList))
	r.Get("/school-info/{id}", httpx.H(m.infoGet))
	r.Group(func(r chi.Router) { // who changes what: infoEdit
		r.Use(auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor))
		r.Post("/school-info", httpx.H(m.infoCreate))
		r.Put("/school-info/{id}/{part}/{section}", httpx.H(m.infoPut))
	})
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleEditor))
		r.Post("/schools", httpx.H(m.adminCreate))
		r.Post("/schools/import/preview", httpx.H(m.importPreview))
		r.Post("/schools/import", httpx.H(m.importApply))
		r.Patch("/schools/{id}", httpx.H(m.adminPatch))
		r.Post("/schools/{id}/pages", httpx.H(m.adminAddPage))
		r.Put("/schools/{id}/pages/{pageID}", httpx.H(m.adminPutPage))
		r.Put("/schools/{id}/requirements/{degree}", httpx.H(m.adminPutRequirements))
		r.Post("/schools/{id}/history/{entry}/undo", httpx.H(m.adminUndo))
		r.Delete("/schools/{id}", httpx.NotImplemented("Cyber"))
		r.Post("/schools/{id}/media", httpx.NotImplemented("Cyber")) // presigned upload → app.school_media
		r.Delete("/schools/{id}/media/{mediaID}", httpx.NotImplemented("Cyber"))
	})
}

type summary struct {
	ID             string   `json:"id"`
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	City           string   `json:"city"`
	Kind           string   `json:"kind"`
	Degrees        []string `json:"degrees"`
	Languages      []string `json:"languages"`
	HasScholarship bool     `json:"hasScholarship"`
	HasDorm        bool     `json:"hasDorm"`
}

// GET /v1/schools?q=&city=&degree=&language=&scholarship=true&kind=
func (m *Module) list(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	where := []string{"published"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+itoa(len(args))))
	}
	if v := q.Get("q"); v != "" {
		// Same placeholder twice: Korean and Latin names.
		add("(lower(name) like ? or name_ko like ?)", "%"+strings.ToLower(v)+"%")
	}
	if v := q.Get("city"); v != "" {
		add("city = ?", v)
	}
	if v := q.Get("degree"); v != "" {
		add("? = any(degrees)", v)
	}
	if v := q.Get("language"); v != "" {
		add("? = any(languages)", v)
	}
	if v := q.Get("kind"); v != "" {
		add("kind = ?", v)
	}
	if q.Get("scholarship") == "true" {
		where = append(where, "has_scholarship")
	}
	page := httpx.PageFrom(r)
	args = append(args, page.Limit)
	sql := `select id, slug, name, city, kind, degrees, languages, has_scholarship, has_dorm from app.schools where ` +
		strings.Join(where, " and ") + ` order by sort, name limit $` + itoa(len(args))
	// TODO(Cyber): cursor pagination (page.Cursor) once the list is large.
	rows, err := m.d.DB.Query(r.Context(), sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []summary{}
	for rows.Next() {
		var s summary
		if err := rows.Scan(&s.ID, &s.Slug, &s.Name, &s.City, &s.Kind, &s.Degrees, &s.Languages, &s.HasScholarship, &s.HasDorm); err != nil {
			return err
		}
		out = append(out, s)
	}
	return httpx.OK(w, map[string]any{"items": out})
}

func (m *Module) detail(w http.ResponseWriter, r *http.Request) error {
	var out map[string]any
	err := m.d.DB.QueryRow(r.Context(), `
		select jsonb_build_object('id', id, 'slug', slug, 'name', name, 'nameKo', name_ko, 'city', city, 'kind', kind,
		  'degrees', degrees, 'languages', languages, 'hasScholarship', has_scholarship, 'hasDorm', has_dorm,
		  'tuition', tuition, 'requirements', requirements, 'scholarships', scholarships, 'majors', majors, 'details', details)
		from app.schools where slug = $1 and published`, chi.URLParam(r, "slug")).Scan(&out)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	// TODO(Cyber): media (presigned GET urls) and the D2 rule (show up to the major choice).
	return httpx.OK(w, out)
}

func itoa(i int) string { return strconv.Itoa(i) }
