// Package server wires modules into one router:
//
//	/healthz, /readyz          liveness / DB readiness
//	/openapi.yaml, /docs        API contract + viewer
//	/dev/bitrix                 stage tool for test deals (only with DEV_TOOLS_ENABLED, never in prod)
//	/webhooks/bitrix            Bitrix24 outbound events (application_token)
//	/webhooks/meta              Facebook and Instagram messages (signed by Meta)
//	/v1/...                     app API (students, guardians); bearer token; X-App-Version (platform/appversion)
//	/admin/v1/...               admin dashboard API; bearer token + staff role
package server

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/drive-minds-ventures/eduline/backend/api"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/authn"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/calendar"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/chat"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/consent"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/content"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/devtools"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/documents"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/files"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/forms"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/groups"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/guardians"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/journey"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/notifications"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/schools"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/search"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/settings"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/social"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/staff"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/tasks"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/teamchat"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/appversion"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/changereq"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

// module is what every package in internal/modules exposes.
type module interface {
	Routes(r chi.Router)      // under /v1, signed in
	AdminRoutes(r chi.Router) // under /admin/v1, staff
}

type App struct {
	Router   http.Handler
	Metrics  http.Handler
	Chat     *chat.Module
	TeamChat *teamchat.Module
	Finance  *finance.Module  // tests swap its Bitrix24 contract feed (SetFeed)
	Journey  *journey.Module  // tests hand it Bitrix24 events directly (OnBitrixEvent)
	Training *training.Module // tests run its payment sweep on a chosen day (SetClock, SweepPeriods)
	KT       *kt.Module       // tests swap its Bitrix24 feed and clock (SetFeed, SetClock)
	CRM      *crm.Module      // tests run its sweeps by hand (SendReminders)
	Social   *social.Module   // tests read what the made-up Meta was sent (Fake) and run its clean-up (RunRetention)
}

// New builds every module, registers their job handlers on d.Jobs, and returns the router.
func New(d *deps.Deps, verifier *auth.Verifier) *App {
	notif := notifications.New(d)
	mirror := crmsync.New(d) // student-facing reads go through our copy of the CRM too
	activity := crm.NewActivity(d, mirror)
	jour := journey.New(d, notif, mirror, activity)
	acc := accounts.New(d, mirror, activity)
	grp := groups.New(d)
	authMod := authn.New(d, verifier, d.Mail)
	dev := devtools.New(d)
	chatMod := chat.New(d, notif, mirror)
	parents := consent.NewGate(d, notif, activity)
	docs := documents.New(d, mirror, activity, parents)
	crmMod := crm.New(d, mirror, chatMod, notif, documentBoxes{docs})
	guard := guardians.New(d, jour, crmMod, mirror.LiveReader())
	trainingMod := training.New(d, guard, activity, notif)
	fin := finance.New(d, crmMod, trainingMod)
	contractsMod := contracts.New(d, mirror, trainingMod, notif, chatMod, crmMod)
	contentMod := content.New(d, notif)
	ktMod := kt.New(d, notif, crmMod, chatMod)
	filesMod := files.New(d)
	teamChat := teamchat.New(d)
	socialMod := social.New(d, crmMod)

	schoolsMod := schools.New(d, crmMod)
	staffMod := staff.New(d, crmMod)
	tasksMod := tasks.New(d, crmMod)

	mods := []module{
		authMod,
		accountsAdapter{acc},
		guard,
		grp,
		jour,
		schoolsMod,
		contentMod,
		notif,
		chatMod,
		trainingMod,
		docs,
		forms.New(d, documentBoxes{docs}),
		contractsMod,
		staffMod,
		consent.New(parents, crmMod), // who under 18 waits for a parent, under /admin/v1/parent-consents
		calendar.New(d, notif, activity, crmMod),
		crmMod,    // the staff dashboard's Bitrix24 side, under /admin/v1/crm
		fin,       // the staff dashboard's accounting, under /admin/v1/finance
		ktMod,     // KT numbers and monthly bills: /v1/kt for students, /admin/v1/kt for the KT agent
		filesMod,  // the staff dashboard's file system, under /admin/v1/files
		teamChat,  // the staff's own chat, under /admin/v1/team-chat
		socialMod, // Facebook and Instagram chats, under /admin/v1/social
		tasksMod,  // the staff's own task board, under /admin/v1/tasks
		search.New(d, crmMod, trainingMod, staffMod, tasksMod, filesMod), // the dashboard's search box, under /admin/v1/search
		settings.New(d, changeKinds(schoolsMod.InfoChanges())),           // what the company changes itself and approves, under /admin/v1/settings and /admin/v1/change-requests
		dev, // registers nothing unless DEV_TOOLS_ENABLED
	}

	chatMod.RegisterJobs(d.Jobs)
	docs.RegisterJobs(d.Jobs)
	acc.RegisterJobs(d.Jobs)
	jour.RegisterJobs(d.Jobs)
	notif.RegisterJobs(d.Jobs)
	crmMod.RegisterJobs(d.Jobs)
	contractsMod.RegisterJobs(d.Jobs)
	contentMod.RegisterJobs(d.Jobs)
	trainingMod.RegisterJobs(d.Jobs)
	guard.RegisterJobs(d.Jobs)
	mirror.RegisterJobs(d.Jobs)
	ktMod.RegisterJobs(d.Jobs)
	filesMod.RegisterJobs(d.Jobs)
	teamChat.RegisterJobs(d.Jobs)
	socialMod.RegisterJobs(d.Jobs)

	r := chi.NewRouter()
	var metrics *telemetry.Metrics
	var metricsHandler http.Handler
	if d.Config.MetricsAddr != "" {
		metrics = telemetry.New(d.DB, chatMod.FanoutReady)
		d.Jobs.ObserveAttempts(metrics.ObserveJob)
		acc.ObserveClientFailures(metrics.ObserveClientFailure)
		metricsHandler = metrics.Handler()
	}
	r.Use(middleware.RequestID, httpx.ClientIP, requestLogger(metrics), middleware.Recoverer)
	if d.Config.SentryDSN != "" {
		r.Use(telemetry.ErrorMiddleware())
	}
	r.Use(securityHeaders)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: d.Config.CORSOrigins,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Authorization", "Content-Type", appversion.HeaderVersion, appversion.HeaderPlatform, appversion.HeaderUpdate},
		MaxAge:         300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) }) //nolint:errcheck
	r.Get("/readyz", httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		if err := d.DB.Ping(r.Context()); err != nil {
			return httpx.NewError(http.StatusServiceUnavailable, "db_unavailable", "")
		}
		if d.Config.IsProd() && !chatMod.FanoutReady() {
			return httpx.NewError(http.StatusServiceUnavailable, "chat_fanout_unavailable", "")
		}
		return httpx.OK(w, map[string]any{"ok": true, "bitrix": d.Bitrix.Configured()})
	}))
	// A student's encrypted file (storage/sealed.go): the token is a short-lived link the server made after checking who asks.
	r.Get(storage.LinkPath+"{token}", httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		err := storage.ServeLink(w, r, d.Storage, chi.URLParam(r, "token"))
		if errors.Is(err, storage.ErrNotFound) {
			return httpx.NewError(http.StatusNotFound, "not_found", "This link has expired. Open the file again.")
		}
		return err
	}))
	r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(api.OpenAPI) //nolint:errcheck
	})
	r.Get("/docs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(docsHTML)) //nolint:errcheck
	})

	r.Post("/webhooks/qpay/{key}", httpx.H(fin.QPayCallback))
	r.Post("/webhooks/bitrix", bitrix.WebhookHandler(d.Config.BitrixAppToken, d.Jobs, crmMod.OnBitrixEvent, mirror.OnEvent))

	socialMod.PublicRoutes(r) // GET and POST /webhooks/meta: Meta's own word and signature are its key

	if dev.Enabled() {
		r.Get("/dev/bitrix", dev.Page) // stage tool for test deals; its API calls need an admin token
	}

	// Which app build is calling, and "update the app" for one that is too old (AGENTS.md, "Old app versions").
	appPolicy := appversion.Policy{
		"ios":     {Min: d.Config.AppMinIOS, Latest: d.Config.AppLatestIOS, StoreURL: d.Config.AppStoreURLIOS},
		"android": {Min: d.Config.AppMinAndroid, Latest: d.Config.AppLatestAndroid, StoreURL: d.Config.AppStoreURLAndroid},
	}
	var observeApp func(platform, version string)
	if metrics != nil {
		labels := appversion.NewLabels(40)
		observeApp = func(platform, version string) { metrics.ObserveAppRequest(labels.For(platform, version)) }
	}

	r.Route("/v1", func(r chi.Router) {
		r.Use(appversion.Middleware(appPolicy, "/v1/app/version", observeApp))
		r.Get("/app/version", appversion.Handler(appPolicy)) // public: an app that is refused asks here why
		authMod.PublicRoutes(r)
		grp.PublicRoutes(r)
		contractsMod.PublicRoutes(r) // the contract PDF link is its own key (contracts/doclink.go)
		crmMod.PublicRoutes(r)       // so is the Seoul contract's confirmation link (crm/confirm.go)
		r.Group(func(r chi.Router) {
			r.Use(auth.Middleware(verifier, d.DB))
			for _, m := range mods {
				m.Routes(r)
			}
		})
	})

	if d.Config.AdminWebDir != "" {
		mountAdminWeb(r, d.Config.AdminPath, d.Config.AdminWebDir, d.Config.AdminSentryDSN)
	}

	r.Route("/admin/v1", func(r chi.Router) {
		r.Use(auth.Middleware(verifier, d.DB), auth.RequireStaff(), crm.OutsiderGate(d.DB))
		for _, m := range mods {
			m.AdminRoutes(r)
		}
	})

	return &App{Router: r, Metrics: metricsHandler, Chat: chatMod, Finance: fin, Journey: jour, KT: ktMod, CRM: crmMod, TeamChat: teamChat, Social: socialMod, Training: trainingMod}
}

// accounts has no admin routes of its own (staff read students through modules/staff).
type accountsAdapter struct{ *accounts.Module }

func (accountsAdapter) AdminRoutes(chi.Router) {}

func requestLogger(metrics *telemetry.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			r, span := telemetry.StartRequest(r)
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			elapsed := time.Since(start)
			status := ww.Status()
			// A hijacked WebSocket has no status in chi's wrapper. Its lifetime is not HTTP latency.
			upgraded := status == http.StatusSwitchingProtocols ||
				(status == 0 && strings.EqualFold(r.Header.Get("Upgrade"), "websocket"))
			if status == 0 {
				status = http.StatusOK
				if upgraded {
					status = http.StatusSwitchingProtocols
				}
			}
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			method := r.Method
			switch method {
			case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
			default:
				method = "OTHER"
			}
			telemetry.EndRequest(span, method, route, status)
			if metrics != nil && !upgraded {
				metrics.ObserveHTTP(method, route, strconv.Itoa(status), elapsed)
			}
			slog.Info("http", "method", method, "route", route, "status", status,
				"ms", elapsed.Milliseconds(), "req", middleware.GetReqID(r.Context()))
		})
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

const docsHTML = `<!doctype html><html><head><meta charset="utf-8"><title>Eduline API</title></head>
<body><script id="api-reference" data-url="/openapi.yaml"></script>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script></body></html>`

// documentBoxes gives the dashboard (crm) the student's document box; documents imports crm, so crm can't name it.
type documentBoxes struct{ m *documents.Module }

func (b documentBoxes) Box(ctx context.Context, studentID string, cumulative bool) (any, error) {
	return b.m.StaffBox(ctx, studentID, cumulative)
}

func (b documentBoxes) Checklist(ctx context.Context, studentID string) (crm.Checklist, error) {
	box, err := b.m.Box(ctx, studentID)
	return box.Checklist, err
}

// OpenLine: the label of a line staff can ask for and haven't accepted yet ("" when there is none), one from an earlier
// stage too.
func (b documentBoxes) OpenLine(ctx context.Context, studentID, requirement string) (string, error) {
	box, err := b.m.StaffBox(ctx, studentID, false)
	for _, g := range box.Groups {
		for _, l := range g.Items {
			if l.ID == requirement && !l.Received {
				return l.Label, err
			}
		}
	}
	return "", err
}

// Outstanding: the required documents the student hasn't sent yet, for forms' submit check.
func (b documentBoxes) Outstanding(ctx context.Context, studentID string) (int, error) {
	box, err := b.m.Box(ctx, studentID)
	return box.PapersMissing(), err
}

// changeKinds joins the kinds of suggested change of the modules that have some.
func changeKinds(owners ...map[string]changereq.Kind) map[string]changereq.Kind {
	out := map[string]changereq.Kind{}
	for _, o := range owners {
		maps.Copy(out, o)
	}
	return out
}
