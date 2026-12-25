package schools

// The dashboard's Сургууль tab: every school, hidden ones too, and showing or hiding one in the app.
// Adding a school and editing its app pages: edit.go. Photos are still to come.

import (
	"context"
	"encoding/json"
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
	// What a language centre still lacks: the app says "ask your consultant" in its place. Never null.
	Missing []string `json:"missing"`
}

const adminCols = `select id, slug, name, city, kind, degrees, languages, has_scholarship, has_dorm, published, details from app.schools`

func scanAdmin(row interface{ Scan(...any) error }) (adminSchool, error) {
	var s adminSchool
	var details []byte
	err := row.Scan(&s.ID, &s.Slug, &s.Name, &s.City, &s.Kind, &s.Degrees, &s.Languages, &s.HasScholarship, &s.HasDorm, &s.Published, &details)
	if err != nil {
		return s, err
	}
	s.Missing, err = missingDetails(s.Kind, s.HasDorm, details)
	return s, err
}

// missingDetails: the details students compare language centres by that staff haven't filled in, in the editor's
// order. None for other schools: their pages have their own content.
func missingDetails(kind string, hasDorm bool, details []byte) ([]string, error) {
	out := []string{}
	if kind != "language_school" {
		return out, nil
	}
	var d struct {
		OpenTerm    string            `json:"openTerm"`
		Fees        map[string]string `json:"fees"`
		PaymentNote string            `json:"paymentNote"`
		NoDorm      bool              `json:"noDorm"`
	}
	if len(details) > 0 {
		if err := json.Unmarshal(details, &d); err != nil {
			return nil, err
		}
	}
	for _, x := range []struct {
		key     string
		missing bool
	}{
		{"openTerm", d.OpenTerm == ""},
		{"registration", d.Fees["registration"] == ""},
		{"tuition", d.Fees["tuition"] == ""},
		{"hasDorm", !hasDorm && !d.NoDorm},
		{"dormFee", hasDorm && d.Fees["dorm"] == ""},
		{"paymentNote", d.PaymentNote == ""},
	} {
		if x.missing {
			out = append(out, x.key)
		}
	}
	return out, nil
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

// PATCH /admin/v1/schools/{id} {published?, name?, nameKo?, city?, hasScholarship?, hasDorm?, details?} → AdminSchool
// (editor). The app's university pages have their own name, city and fees: PATCH …/pages/{pageID} (edit.go).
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
		NameKo         *string `json:"nameKo"`
		// Details: a language centre's app details (shortName, fullName, district, terms, openTerm, installments,
		// dormNote, noDorm, fees, paymentNote), merged into app.schools.details; a key set to null is removed.
		Details map[string]json.RawMessage `json:"details"`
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
	details, drop, err := languageDetails(before.Kind, in.Details)
	if err != nil {
		return err
	}
	if in.NameKo != nil {
		n := strings.TrimSpace(*in.NameKo)
		in.NameKo = &n
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `update app.schools set published = coalesce($2, published), name = coalesce($3, name),
		city = coalesce($4, city), has_scholarship = coalesce($5, has_scholarship), has_dorm = coalesce($6, has_dorm),
		name_ko = case when $7::text is null then name_ko else nullif($7, '') end,
		details = (details || $8::jsonb) - $9::text[]
		where id = $1`, id, in.Published, in.Name, in.City, in.HasScholarship, in.HasDorm, in.NameKo, details, drop); err != nil {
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
