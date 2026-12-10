package schools

// The dashboard's Сургууль tab: every school, hidden ones too, and showing or hiding one in the app.
// Editing the rest of a school (details, photos) is still to come.

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// adminSchool is the AdminSchool schema in api/openapi.yaml.
type adminSchool struct {
	summary
	Published bool `json:"published"`
}

const adminCols = `select id, slug, name, city, kind, degrees, languages, has_scholarship, has_dorm, published from app.schools`

func scanAdmin(row interface{ Scan(...any) error }) (adminSchool, error) {
	var s adminSchool
	err := row.Scan(&s.ID, &s.Slug, &s.Name, &s.City, &s.Kind, &s.Degrees, &s.Languages, &s.HasScholarship, &s.HasDorm, &s.Published)
	return s, err
}

// GET /admin/v1/schools?q= → {items}: every school, in the app's order.
func (m *Module) adminList(w http.ResponseWriter, r *http.Request) error {
	sql, args := adminCols, []any{}
	if v := strings.TrimSpace(r.URL.Query().Get("q")); v != "" {
		sql += ` where lower(name) like $1 or name_ko like $1 or lower(city) like $1`
		args = append(args, "%"+strings.ToLower(v)+"%")
	}
	rows, err := m.d.DB.Query(r.Context(), sql+` order by sort, name limit 1000`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []adminSchool{}
	for rows.Next() {
		s, err := scanAdmin(rows)
		if err != nil {
			return err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": out})
}

func (m *Module) loadAdmin(ctx context.Context, id string) (adminSchool, error) {
	s, err := scanAdmin(m.d.DB.QueryRow(ctx, adminCols+` where id = $1`, id))
	if db.IsNoRows(err) {
		return s, httpx.ErrNotFound
	}
	return s, err
}

// PATCH /admin/v1/schools/{id} {published?, name?, city?, hasScholarship?, hasDorm?} → AdminSchool (editor)
func (m *Module) adminPatch(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	var in struct {
		Published      *bool   `json:"published"`
		Name           *string `json:"name"`
		City           *string `json:"city"`
		HasScholarship *bool   `json:"hasScholarship"`
		HasDorm        *bool   `json:"hasDorm"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 200 {
			return httpx.BadRequest("name must be 1 to 200 characters")
		}
		in.Name = &n
	}
	before, err := m.loadAdmin(ctx, id)
	if err != nil {
		return err
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `update app.schools set published = coalesce($2, published), name = coalesce($3, name),
		city = coalesce($4, city), has_scholarship = coalesce($5, has_scholarship), has_dorm = coalesce($6, has_dorm)
		where id = $1`, id, in.Published, in.Name, in.City, in.HasScholarship, in.HasDorm); err != nil {
		return err
	}
	after, err := scanAdmin(tx.QueryRow(ctx, adminCols+` where id = $1`, id))
	if err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "school.update", "school:"+before.Slug,
		map[string]any{"before": before, "after": after}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, after)
}
