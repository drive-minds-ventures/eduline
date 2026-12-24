package staff

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// PATCH /admin/v1/students/{id} {birthDate} → AppStudent: corrects a birth date the student typed wrong. The app lets a
// student correct it too, but not from under 18 to 18 or older, which would take the parent out of the contract
// (accounts.putProfile), so staff do that after seeing a document. Whether a signed contract still
// waits for a parent follows the corrected date.
func (m *Module) setBirthDate(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		BirthDate string `json:"birthDate"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	born, err := time.Parse(time.DateOnly, in.BirthDate)
	if err != nil || born.Year() < 1940 || born.After(time.Now()) {
		return httpx.BadRequest("birthDate must be a real date, YYYY-MM-DD")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	before, err := m.loadStudent(ctx, id)
	if err != nil {
		return err
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `update app.students set birth_date = $2 where account_id = $1`, id, born); err != nil {
		return err
	}
	if err := audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, "student.birth_date", "student:"+id,
		map[string]any{"before": before.BirthDate, "after": in.BirthDate}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s, err := m.loadStudent(ctx, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}
