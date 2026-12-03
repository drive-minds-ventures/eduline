// eduline — one binary, several commands:
//
//	eduline serve                      HTTP API (+ job worker when WORKER_INLINE=true)
//	eduline worker                     job worker only (Bitrix events, Bitrix writes, push, deletion)
//	eduline migrate up|down|status     database migrations (migrations/*.sql)
//	eduline routes                     print every route (handy for the API docs)
//	eduline devtoken <uuid> <email>    mint a local HS256 token (AUTH_JWT_SECRET only)
//	eduline grant-staff <uuid> <email> <role>   make an account staff (first admin)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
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

	switch cmd {
	case "migrate":
		sub := "up"
		if len(args) > 1 {
			sub = args[1]
		}
		return db.Migrate(cfg.DatabaseURL, sub)
	case "devtoken":
		if cfg.JWTSecret == "" || cfg.IsProd() || len(args) < 3 {
			return errors.New("usage: eduline devtoken <uuid> <email> (needs AUTH_JWT_SECRET, not in prod)")
		}
		tok, err := auth.DevToken(cfg.JWTSecret, args[1], args[2], cfg.JWTAudience, 24*time.Hour)
		if err != nil {
			return err
		}
		fmt.Println(tok)
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d, err := buildDeps(ctx, cfg)
	if err != nil {
		return err
	}
	defer d.DB.Close()

	switch cmd {
	case "grant-staff":
		if len(args) < 4 {
			return errors.New("usage: eduline grant-staff <uuid> <email> <admin|consultant|editor|viewer>")
		}
		return grantStaff(ctx, d, args[1], args[2], args[3])
	case "worker":
		verifier, err := newVerifier(ctx, cfg)
		if err != nil {
			return err
		}
		server.New(d, verifier) // registers job handlers
		slog.Info("worker started")
		d.Jobs.Run(ctx, 4)
		return nil
	case "routes", "serve":
		verifier, err := newVerifier(ctx, cfg)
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
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &deps.Deps{
		Config: cfg,
		DB:     pool,
		Bitrix: bitrix.New(bitrix.Options{
			WebhookURL: cfg.BitrixWebhookURL, RatePerSec: cfg.BitrixRatePerSec,
			CacheTTL: cfg.BitrixCacheTTL, WriteEnabled: cfg.BitrixWriteEnable,
		}),
		Jobs:    jobs.New(pool),
		Storage: store,
		Push:    push.New(cfg.PushDriver, cfg.ExpoPushToken),
	}, nil
}

func newVerifier(ctx context.Context, cfg config.Config) (*auth.Verifier, error) {
	return auth.NewVerifier(ctx, auth.Options{
		JWKSURL: cfg.JWKSURL, Secret: cfg.JWTSecret, Issuer: cfg.JWTIssuer, Audience: cfg.JWTAudience,
	})
}

func serve(ctx context.Context, cfg config.Config, d *deps.Deps, app *server.App) error {
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if cfg.WorkerInline {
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

func grantStaff(ctx context.Context, d *deps.Deps, id, email, role string) error {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `insert into app.accounts (id, kind, email) values ($1, 'staff', $2)
		on conflict (id) do update set kind = 'staff'`, id, email); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into app.staff_members (account_id, role) values ($1, $2)
		on conflict (account_id) do update set role = excluded.role, active = true`, id, role); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("%s is now %s\n", email, role)
	return nil
}
