// Package staff — Module 0/7: staff login & roles, the admin dashboard's student views ("internal Bitrix
// interface"), audit log, and presigned uploads. Owner: Cyber (admin), Bel + Myangaa (roles).
//
// Staff sign in with the same identity provider as students; what makes them staff is a row in
// app.staff_members (created by an admin, or `eduline grant-staff <email> <role>` for the first one).
// The dashboard signs in with cookies (authn/staffweb.go).
//
// Each staff member has two roles: role (app admin: admin | consultant | editor | viewer) and
// dashboard_role with teams (Bitrix24 records: staff | accountant | manager | admin, see apps/admin/shared/teams.ts).
package staff

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type Module struct {
	d      *deps.Deps
	access StudentAccess
}

// StudentAccess says which app students a person on staff may open (crm/student_access.go).
type StudentAccess interface {
	ReadsAppStudent(r *http.Request, studentID string) (bool, error)
	ReadsContact(r *http.Request, contactID int64) (bool, error)
}

func New(d *deps.Deps, access StudentAccess) *Module { return &Module{d: d, access: access} }

// Routes: presigned uploads for any signed-in user (students' documents, chat attachments).
func (m *Module) Routes(r chi.Router) {
	r.Post("/uploads", httpx.H(m.presignUpload))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/me", httpx.H(m.me))
	r.With(crm.AppUsersOnly(m.d.DB)).Get("/students", httpx.H(m.listStudents)) // app accounts: search, group, Bitrix24 link status
	one, eduline := crm.GuardStudent(m.access.ReadsAppStudent), crm.EdulineOnly(m.d.DB)
	r.With(auth.RequireStaff(auth.RoleConsultant), eduline, one).Patch("/students/{id}", httpx.H(m.setBirthDate))
	r.With(one).Get("/students/{id}", httpx.H(m.getStudent))                                                        // one app account (student information itself is in Bitrix24)
	r.With(auth.RequireStaff(auth.RoleConsultant), eduline).Post("/students/{id}/relink", httpx.H(m.relinkStudent)) // match to Bitrix24 again
	r.With(auth.RequireStaff(auth.RoleConsultant)).Post("/students/{id}/programs", httpx.H(m.addStudentProgram))
	r.With(auth.RequireStaff(auth.RoleConsultant)).Delete("/students/{id}/programs/{group}", httpx.H(m.removeStudentProgram))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleAdmin))
		r.Get("/staff", httpx.H(m.listStaff))
		r.Post("/staff", httpx.H(m.saveStaff))
		r.Patch("/staff/{accountID}", httpx.H(m.patchStaff))
		r.Get("/audit", httpx.H(m.listAudit))
	})
}

func (m *Module) me(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	member, err := m.load(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, member)
}

// POST /v1/uploads {"scope":"students|chat","filename":"passport.pdf"} → {key, url}
// Keys are always under the caller's own id; school/post media go through admin routes.
func (m *Module) presignUpload(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Scope    string `json:"scope"`
		Filename string `json:"filename"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Scope != "students" && in.Scope != "chat" {
		return httpx.BadRequest("scope must be students or chat")
	}
	key := storage.Key(in.Scope, p.AccountID, in.Filename)
	url, err := m.d.Storage.PresignPut(r.Context(), key, 15*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", err.Error())
	}
	return httpx.OK(w, map[string]string{"key": key, "url": url})
}
