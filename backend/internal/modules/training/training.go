// Package training — Module 9: Сургалтын төв (training centre: courses, classes, enrollments, levels 1–6).
// Owner: Tushig. Bitrix: pipeline C3, SPA 1038 (students per level), SPA 1062 (classes and seats).
// Routes are placeholders: scope this module first, then fill them in.
package training

import (
	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct{ d *deps.Deps }

func New(d *deps.Deps) *Module { return &Module{d: d} }

func (m *Module) Routes(r chi.Router) {
	r.Get("/training/courses", httpx.NotImplemented("Tushig"))
	r.Get("/training/courses/{id}", httpx.NotImplemented("Tushig"))
	r.Get("/training/me", httpx.NotImplemented("Tushig")) // my classes, level, schedule
	r.Post("/training/classes/{id}/enroll", httpx.NotImplemented("Tushig"))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleEditor, auth.RoleConsultant))
		r.Get("/training/courses", httpx.NotImplemented("Tushig"))
		r.Post("/training/courses", httpx.NotImplemented("Tushig"))
		r.Patch("/training/courses/{id}", httpx.NotImplemented("Tushig"))
		r.Post("/training/courses/{id}/classes", httpx.NotImplemented("Tushig"))
		r.Get("/training/classes/{id}/enrollments", httpx.NotImplemented("Tushig"))
	})
}
