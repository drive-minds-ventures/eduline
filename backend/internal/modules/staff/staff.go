// Package staff — Module 0/7: staff login & roles, the admin dashboard's student views ("internal Bitrix
// interface"), audit log, and presigned uploads. Owner: Cyber (admin), Bel + Myangaa (roles).
//
// Staff sign in with the same identity provider as students; what makes them staff is a row in
// app.staff_members (created by an admin, or `eduline grant-staff <email> <role>` for the first one).
package staff

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

// Routes: presigned uploads for any signed-in user (students' documents, chat attachments).
func (m *Module) Routes(r chi.Router) {
	r.Post("/uploads", httpx.H(m.presignUpload))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/me", httpx.H(m.me))
	r.Get("/students", httpx.NotImplemented("Cyber"))                                                           // search by name/phone/email, group, bitrix_status
	r.Get("/students/{id}", httpx.NotImplemented("Cyber"))                                                      // profile + live Bitrix (AudienceStaff filter)
	r.With(auth.RequireStaff(auth.RoleConsultant)).Post("/students/{id}/relink", httpx.NotImplemented("Cyber")) // re-run Bitrix matching, confirm contact
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleAdmin))
		r.Get("/staff", httpx.NotImplemented("Cyber"))
		r.Post("/staff", httpx.NotImplemented("Cyber"))
		r.Patch("/staff/{accountID}", httpx.NotImplemented("Cyber"))
		r.Get("/audit", httpx.NotImplemented("Cyber"))
	})
}

func (m *Module) me(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	return httpx.OK(w, map[string]any{"id": p.AccountID, "email": p.Email, "role": p.StaffRole})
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
