// Package social is Facebook Messenger and Instagram Direct inside the customer centre: what people write to Eduline's
// pages comes here, and staff answer from the dashboard.
//
//	GET, POST /webhooks/meta                    Meta tells us about messages (public: checked by our word and Meta's signature)
//	/admin/v1/social/threads…                   the chats: read, answer, files; delete (admins)
//	/admin/v1/social/pages…                     Settings → Facebook, Instagram: connect a page, whose side it is (admins)
//	POST /admin/v1/social/demo                  a made-up message, only with the local demo portal
//
// Who is in the customer centre's list, who picked them up and handing them over is crm/customers_social.go: a thread is
// a customer whose number is the thread's below zero. This module only says "someone is waiting" (waiting_since).
// Off, and nothing shown, until META_APP_SECRET and META_VERIFY_TOKEN are set (config.SocialOn).
package social

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/social/fakemeta"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/sealbox"
)

const (
	facebook  = "facebook"
	instagram = "instagram"

	kindEvent      = "social.event"       // payload: {"eventId": 1}
	kindMedia      = "social.media"       // payload: {"messageId": 1}
	kindProfile    = "social.profile"     // payload: {"threadId": 1}
	kindFileDelete = "social.file.delete" // payload: {"key": "social/…"}
	kindUpkeep     = "social.upkeep"      // payload: {}; books itself again
)

// CRM is the part of the crm module that knows the students and who may see them.
type CRM interface {
	SocialAccess(ctx context.Context, p crm.Persona, side string, centre bool, contactID int64) (read, write bool, err error)
	SocialReturns(ctx context.Context, contactID int64) (bool, error)
	SocialSources(ctx context.Context) ([]crm.SocialSource, error)
}

type Module struct {
	d      *deps.Deps
	crm    CRM
	graph  *graph
	box    *sealbox.Box
	verify string
	Fake   *fakemeta.Server // the demo's made-up Meta; nil otherwise. Tests read what was sent from it.
}

func New(d *deps.Deps, c CRM) *Module {
	m := &Module{d: d, crm: c, verify: d.Config.MetaVerifyToken,
		graph: &graph{base: d.Config.MetaGraphURL, appID: d.Config.MetaAppID, secret: d.Config.MetaAppSecret, api: &http.Client{}, files: publicOnly()}}
	if d.Config.SocialDemo() { // never the real Meta, whatever is set
		m.Fake, m.verify = fakemeta.New(), "demo"
		m.graph = &graph{base: "https://graph.fake.invalid/v26.0", appID: "demo", secret: "demo", api: m.Fake.Client(), files: m.Fake.Client()}
	}
	box, err := sealbox.New(d.Config.CRMTokenKey, "social-pages")
	if err != nil {
		slog.Error("social: CRM_TOKEN_KEY can't be used, no page can be connected", "err", err)
	}
	m.box = box
	return m
}

func (m *Module) on() bool { return m.box != nil && m.d.Config.SocialOn() }

var errOff = httpx.NewError(http.StatusNotFound, "social_off", "Facebook and Instagram chats aren’t set up on this server.")

// whenOn: everything answers 404 until the settings are there.
func (m *Module) whenOn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.on() {
			httpx.WriteError(w, r, errOff)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Module) Routes(chi.Router) {}

// PublicRoutes: Meta can't sign in. It is checked by the word an admin typed in Meta's form (GET) and by the signature
// only Meta can make with our app secret (POST).
func (m *Module) PublicRoutes(r chi.Router) {
	r.With(m.whenOn).Get("/webhooks/meta", httpx.H(m.webhookVerify))
	r.With(m.whenOn).Post("/webhooks/meta", httpx.H(m.webhookReceive))
}

func (m *Module) AdminRoutes(r chi.Router) {
	writer := auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor) // viewers only read, as everywhere
	r.Route("/social", func(r chi.Router) {
		read, write := r.With(m.whenOn, m.withCaller), r.With(writer, m.whenOn, m.withCaller)
		read.Get("/threads", httpx.H(m.threads))
		read.Get("/threads/{id}", httpx.H(m.thread))
		read.Get("/threads/{id}/files/{fileID}", httpx.H(m.file))
		write.Post("/threads/{id}/messages", httpx.H(m.send))
		write.Post("/demo", httpx.H(m.demoMessage))
		write.With(adminOnly).Delete("/threads/{id}", httpx.H(m.deleteThread))
		read.With(adminOnly).Get("/pages", httpx.H(m.pages))
		write.With(adminOnly).Post("/pages", httpx.H(m.connectPage))
		write.With(adminOnly).Patch("/pages/{id}", httpx.H(m.patchPage))
		write.With(adminOnly).Post("/pages/{id}/check", httpx.H(m.checkPage))
		write.With(adminOnly).Delete("/pages/{id}", httpx.H(m.disconnectPage))
	})
}

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.HandleWithRetry(kindEvent, m.eventJob, jobs.Retry{Attempts: 12, MaxWait: 10 * time.Minute})
	q.HandleWithRetry(kindMedia, m.mediaJob, jobs.Retry{Attempts: 6, MaxWait: 10 * time.Minute, GiveUp: m.mediaGiveUp})
	q.Handle(kindProfile, m.profileJob)
	q.Handle(kindFileDelete, func(ctx context.Context, payload json.RawMessage) error {
		var in struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(payload, &in); err != nil || !strings.HasPrefix(in.Key, "social/") {
			return err
		}
		return m.d.Storage.Delete(ctx, in.Key)
	})
	m.registerUpkeep(q)
}

/* ───────────── who is asking ───────────── */

type callerKey struct{}

type caller struct {
	actual  crm.Actual
	persona crm.Persona
}

func callerFrom(ctx context.Context) caller { c, _ := ctx.Value(callerKey{}).(caller); return c }

func (m *Module) withCaller(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, p, err := crm.LoadPersona(r.Context(), m.d.DB, r)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, caller{a, p})))
	})
}

func adminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !callerFrom(r.Context()).actual.IsAdmin() {
			httpx.WriteError(w, r, httpx.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}
