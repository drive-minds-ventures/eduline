// eduline — one binary, several commands:
//
//	eduline serve                      HTTP API (+ job worker when WORKER_INLINE=true)
//	eduline worker                     job worker only (Bitrix events, Bitrix writes, push, deletion)
//	eduline migrate up|down|status     database migrations (migrations/*.sql)
//	eduline routes                     print every route (handy for the API docs)
//	eduline devtoken <uuid> <email>    mint an access token for testing (not in prod)
//	eduline grant-staff <email> <role> make an existing account staff (first admin)
//	eduline seed-demo                  create the 3 demo students, test accounts at journey steps 2–5 (test.<group>.<step>@example.com), a demo guardian, training data and sample posts (password demo1234; not in prod)
//	eduline seed-training              seed Korean language courses, classes, sessions, progress & attendance (not in prod)
//	eduline seed-test-students         only the test students of seed-demo (password demo1234, never linked to Bitrix24);
//	                                   the one seed allowed in prod: no staff, posts or training data
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/devseed"
	"github.com/drive-minds-ventures/eduline/backend/internal/docxpdf"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
	"github.com/drive-minds-ventures/eduline/backend/internal/server"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Env == "dev" {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	}
	if cmd == "serve" || cmd == "worker" {
		flushErrors, err := telemetry.InitErrors(cfg.SentryDSN, cfg.Env)
		if err != nil {
			slog.Error("Sentry configuration is invalid; error reporting is disabled")
		} else {
			defer flushErrors()
		}
	}

	if cmd == "serve" {
		stopTracing, err := telemetry.InitTracing(cfg.Env)
		if err != nil {
			slog.Warn("Tracing configuration is invalid; trace export is disabled")
		}
		defer stopTracing()
	}

	switch cmd {
	case "migrate":
		sub := "up"
		if len(args) > 1 {
			sub = args[1]
		}
		return db.Migrate(cfg.DatabaseURL, sub)
	case "devtoken":
		if cfg.IsProd() || len(args) < 3 {
			return errors.New("usage: eduline devtoken <uuid> <email> (not in prod)")
		}
		v, err := newVerifier(cfg)
		if err != nil {
			return err
		}
		tok, _, err := v.Issue(args[1], args[2], 24*time.Hour)
		if err != nil {
			return err
		}
		fmt.Println(tok)
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cmd == "serve" && cfg.MigrateOnStart {
		if err := db.Migrate(cfg.DatabaseURL, "up"); err != nil {
			return fmt.Errorf("migrate on start: %w", err)
		}
	}

	d, err := buildDeps(ctx, cfg)
	if err != nil {
		return err
	}
	defer d.DB.Close()

	if cmd == "serve" && cfg.SeedDemo && !cfg.IsProd() {
		if err := devseed.Demo(ctx, d); err != nil {
			return fmt.Errorf("seed demo: %w", err)
		}
	}

	switch cmd {
	case "grant-staff":
		if len(args) < 3 {
			return errors.New("usage: eduline grant-staff <email> <admin|consultant|editor|viewer>")
		}
		return devseed.GrantStaff(ctx, d, args[1], args[2])
	case "contract-seal": // reads a contract with the stamp and signature in it from the standard input
		docx, err := io.ReadAll(io.LimitReader(os.Stdin, 20<<20))
		if err != nil {
			return err
		}
		seal, err := contractdoc.SealFrom(docx)
		if err != nil {
			return err
		}
		if err := contractdoc.StoreSeal(ctx, d.Storage, seal); err != nil {
			return err
		}
		fmt.Println("stored: contracts made from now on have this stamp and signature")
		return nil
	case "seed-demo":
		if cfg.IsProd() {
			return errors.New("seed-demo is for dev/staging only")
		}
		return devseed.Demo(ctx, d)
	case "seed-test-students":
		return devseed.TestStudents(ctx, d)
	case "seed-training":
		if cfg.IsProd() {
			return errors.New("seed-training is for dev/staging only")
		}
		return devseed.Training(ctx, d, "")
	case "worker":
		verifier, err := newVerifier(cfg)
		if err != nil {
			return err
		}
		app := server.New(d, verifier) // registers job handlers
		go app.Chat.RunRetention(ctx)
		go d.Jobs.RunCleanup(ctx)
		slog.Info("worker started")
		d.Jobs.Run(ctx, 4)
		return nil
	case "routes", "serve":
		verifier, err := newVerifier(cfg)
		if err != nil {
			return err
		}
		app := server.New(d, verifier)
		if cmd == "routes" {
			return chi.Walk(app.Router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
				fmt.Printf("%-7s %s\n", method, strings.TrimSuffix(route, "/*"))
				return nil
			})
		}
		return serve(ctx, cfg, d, app)
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func buildDeps(ctx context.Context, cfg config.Config) (*deps.Deps, error) {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	store, err := storage.New(storage.Options{
		Endpoint: cfg.S3Endpoint, Region: cfg.S3Region, Bucket: cfg.S3Bucket,
		AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey, UseSSL: cfg.S3UseSSL,
		PublicEndpoint: cfg.S3PublicEndpoint,
	})
	if err == nil {
		store, err = storage.NewSealed(store, cfg.FileKey, cfg.PublicURL)
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	oauth, err := bitrix.NewOAuth(bitrix.OAuthOptions{
		PortalURL: cfg.BitrixPortalURL, ClientID: cfg.BitrixClientID, ClientSecret: cfg.BitrixClientSecret,
		TokenURL: cfg.BitrixOAuthTokenURL, SealKey: cfg.CRMTokenKey,
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	bx := bitrix.New(bitrix.Options{
		WebhookURL: cfg.BitrixWebhookURL, RatePerSec: cfg.BitrixRatePerSec,
		CacheTTL: cfg.BitrixCacheTTL, WriteEnabled: cfg.BitrixWriteEnable,
	})
	var toPDF contractdoc.Convert
	if cfg.ToPDFURL != "" {
		toPDF = contractdoc.WithSeal(docxpdf.Client(cfg.ToPDFURL), store)
	}
	if cfg.BitrixDemo {
		slog.Warn("BITRIX_DEMO=1: every Bitrix24 call is answered by the made-up demo portal")
		bx = demo.NewClientWith(cfg.BitrixCacheTTL, toPDF)
	}
	mailer, err := mail.New(mail.Options{Driver: cfg.MailDriver, From: cfg.MailFrom, ResendAPIKey: cfg.ResendAPIKey})
	if err != nil {
		return nil, err
	}
	return &deps.Deps{
		Config:      cfg,
		DB:          pool,
		BitrixOAuth: oauth,
		Bitrix:      bx,
		Jobs:        jobs.New(pool),
		Storage:     store,
		Push:        push.New(cfg.PushDriver, cfg.ExpoPushToken),
		Mail:        mailer,
		ToPDF:       toPDF,
	}, nil
}

func newVerifier(cfg config.Config) (*auth.Verifier, error) {
	return auth.NewVerifier(auth.Options{Secret: cfg.JWTSecret, Issuer: cfg.JWTIssuer, Audience: cfg.JWTAudience})
}

func serve(ctx context.Context, cfg config.Config, d *deps.Deps, app *server.App) error {
	if cfg.QPay.Mode == "mock" {
		listener, err := net.Listen("tcp", cfg.QPay.MockListen)
		if err != nil {
			return fmt.Errorf("mock QPay checkout: %w", err)
		}
		mock := &http.Server{Handler: app.Finance.MockCheckout(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
		defer mock.Close() //nolint:errcheck // shutdown on exit
		go func() {
			if err := mock.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
				slog.Error("mock checkout stopped", "err", err)
			}
		}()
	}
	if app.Metrics != nil {
		listener, err := net.Listen("tcp", cfg.MetricsAddr)
		if err != nil {
			return fmt.Errorf("listen for metrics: %w", err)
		}
		metrics := &http.Server{
			Handler:           app.Metrics,
			ReadHeaderTimeout: 5 * time.Second,
			WriteTimeout:      5 * time.Second,
		}
		defer metrics.Close() //nolint:errcheck
		go func() {
			if err := metrics.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
				slog.Error("metrics listener stopped", "err", err)
			}
		}()
	}
	go app.Chat.RunFanout(ctx)
	go app.TeamChat.RunLive(ctx)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if cfg.WorkerInline {
		go app.Chat.RunRetention(ctx)
		go d.Jobs.RunCleanup(ctx)
		go d.Jobs.Run(ctx, 2)
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "bitrix", d.Bitrix.Configured(), "bitrix_writes", d.Bitrix.WriteEnabled())
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
