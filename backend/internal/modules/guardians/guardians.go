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

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// StatusReader is journey.Module.Status (interface avoids an import cycle).
type StatusReader interface {
	Status(ctx context.Context, studentID string) (map[string]any, error)
}

// ApplicationsReader is crm.Module.Applications: the child's school applications after the contract.
type ApplicationsReader interface {
	Applications(ctx context.Context, studentID string) (map[string]any, error)
	// KeyDates: the child's interviews, payment deadlines and flight.
	KeyDates(ctx context.Context, studentID string) (map[string]any, error)
	// ReadsAppStudent: may this person on staff open the student (crm/student_access.go)?
	ReadsAppStudent(r *http.Request, studentID string) (bool, error)
}

// Bitrix is Bitrix24 itself for the guardian's company, with the records our app made asked for under Bitrix24's
// numbers for them (crmsync.Sync.LiveReader).
type Bitrix interface {
	Call(ctx context.Context, method string, params, out any) error
}

type Module struct {
	d      *deps.Deps
	bx     Bitrix
	status StatusReader
	apps   ApplicationsReader
}

func New(d *deps.Deps, s StatusReader, a ApplicationsReader, bx Bitrix) *Module {
	if bx == nil {
		bx = d.Bitrix
	}
	return &Module{d: d, bx: bx, status: s, apps: a}
}

func (m *Module) Routes(r chi.Router) {
	// Student manages their guardians.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/me/guardians", httpx.H(m.myGuardians))
		r.Post("/me/guardians", httpx.H(m.inviteGuardian)) // one-time invite code (no SMS sender yet)
		r.Delete("/me/guardians/{id}", httpx.H(m.removeGuardian))
	})
	// Guardian sign-up: sign up as usual, then accept the invite (the account becomes kind = 'guardian').
	r.Post("/guardian/accept", httpx.H(m.acceptInvite))
	// Guardian read-only view.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindGuardian))
		r.Get("/guardian/children", httpx.H(m.myChildren))
		r.Get("/guardian/children/{studentID}/status", httpx.H(m.childRead(m.status.Status)))
		r.Get("/guardian/children/{studentID}/applications", httpx.H(m.childRead(m.apps.Applications)))
		r.Get("/guardian/children/{studentID}/key-dates", httpx.H(m.childRead(m.apps.KeyDates)))
		r.Get("/guardian/children/{studentID}/payments", httpx.H(m.childRead(m.childPayments)))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant))
		r.With(crm.EdulineOnly(m.d.DB)).Get("/students/{id}/guardians", httpx.H(m.studentGuardians))
		r.Patch("/guardians/{id}", httpx.H(m.adminPatchGuardian)) // consultant edits → Bitrix company (admin.go)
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

// childPayments: the child's invoices. What a step after the contract costs is on the applications (payment). Chats are
// not for parents, so there is no route for them.
func (m *Module) childPayments(ctx context.Context, studentID string) (map[string]any, error) {
	list, err := finance.ChildInvoices(ctx, m.d.DB, m.d.Config.QPay.Mode, studentID)
	return map[string]any{"invoices": list}, err
}

// childRead answers with what read gives for the child in the path, to a guardian linked to them.
func (m *Module) childRead(read func(ctx context.Context, studentID string) (map[string]any, error)) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		p := auth.MustFrom(r.Context())
		studentID := chi.URLParam(r, "studentID")
		ok, err := m.CanRead(r.Context(), p.AccountID, studentID)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.ErrNotFound // don't reveal that the student exists
		}
		res, err := read(r.Context(), studentID)
		if err != nil {
			return err
		}
		return httpx.OK(w, res)
	}
}
