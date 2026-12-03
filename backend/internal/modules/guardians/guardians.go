// Package guardians — Module 2: guardian accounts, guardian ↔ student links, the under-18 rule. Owner: Murun.
//
// Rules:
//   - A student under 18 must have a birth date and at least one active guardian before the contract stage
//     (CheckContractWall — call it wherever the app would advance past "Choice").
//   - A guardian only ever reads children linked to them with status 'active' (CanRead). Read-only.
//   - Guardian contact details go to the deal's company in Bitrix (contracts print them), editable by consultants.
package guardians

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// StatusReader is journey.Module.Status (interface avoids an import cycle).
type StatusReader interface {
	Status(ctx context.Context, studentID string) (map[string]any, error)
}

type Module struct {
	d      *deps.Deps
	status StatusReader
}

func New(d *deps.Deps, s StatusReader) *Module { return &Module{d: d, status: s} }

func (m *Module) Routes(r chi.Router) {
	// Student manages their guardians.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/me/guardians", httpx.NotImplemented("Murun"))
		r.Post("/me/guardians", httpx.NotImplemented("Murun")) // pick one or both parents; sends an invite (SMS/link)
		r.Delete("/me/guardians/{id}", httpx.NotImplemented("Murun"))
	})
	// Guardian sign-up: accept an invite (creates accounts.kind = 'guardian').
	r.Post("/guardian/accept", httpx.NotImplemented("Murun"))
	// Guardian read-only view.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindGuardian))
		r.Get("/guardian/children", httpx.NotImplemented("Murun"))
		r.Get("/guardian/children/{studentID}/status", httpx.H(m.childStatus))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant))
		r.Get("/students/{id}/guardians", httpx.NotImplemented("Murun"))
		r.Patch("/guardians/{id}", httpx.NotImplemented("Murun")) // consultant edits → Bitrix company
	})
}

// CanRead: the guardian has an active link to the student.
func (m *Module) CanRead(ctx context.Context, guardianID, studentID string) (bool, error) {
	var ok bool
	err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.guardian_links
		where guardian_id = $1 and student_id = $2 and status = 'active')`, guardianID, studentID).Scan(&ok)
	return ok, err
}

// CheckContractWall returns a 409 error when an under-18 student can't move to the contract stage yet.
func (m *Module) CheckContractWall(ctx context.Context, studentID string) error {
	var minor, missingDOB, hasGuardian bool
	err := m.d.DB.QueryRow(ctx, `
		select coalesce(s.birth_date > current_date - interval '18 years', false), s.birth_date is null,
		       exists (select 1 from app.guardian_links g where g.student_id = s.account_id and g.status = 'active')
		from app.students s where s.account_id = $1`, studentID).Scan(&minor, &missingDOB, &hasGuardian)
	if err != nil {
		return err
	}
	if missingDOB {
		return httpx.NewError(http.StatusConflict, "birth_date_required", "")
	}
	if minor && !hasGuardian {
		return httpx.NewError(http.StatusConflict, "guardian_required", "")
	}
	return nil
}

func (m *Module) childStatus(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	studentID := chi.URLParam(r, "studentID")
	ok, err := m.CanRead(r.Context(), p.AccountID, studentID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound // don't reveal that the student exists
	}
	res, err := m.status.Status(r.Context(), studentID)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}
