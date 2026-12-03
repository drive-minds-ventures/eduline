// eduline — one binary, several commands:
//
//	eduline serve                      HTTP API (+ job worker when WORKER_INLINE=true)
//	eduline worker                     job worker only (Bitrix events, Bitrix writes, push, deletion)
//	eduline migrate up|down|status     database migrations (migrations/*.sql)
//	eduline routes                     print every route (handy for the API docs)
//	eduline devtoken <uuid> <email>    mint an access token for testing (not in prod)
//	eduline grant-staff <email> <role> make an existing account staff (first admin)
//	eduline seed-demo                  create the 3 demo students (password demo1234; not in prod)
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
	"golang.org/x/crypto/bcrypt"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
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
		if err := seedDemo(ctx, d); err != nil {
			return fmt.Errorf("seed demo: %w", err)
		}
	}

	switch cmd {
	case "grant-staff":
		if len(args) < 3 {
			return errors.New("usage: eduline grant-staff <email> <admin|consultant|editor|viewer>")
		}
		return grantStaff(ctx, d, args[1], args[2])
	case "seed-demo":
		if cfg.IsProd() {
			return errors.New("seed-demo is for dev/staging only")
		}
		return seedDemo(ctx, d)
	case "worker":
		verifier, err := newVerifier(cfg)
		if err != nil {
			return err
		}
		server.New(d, verifier) // registers job handlers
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
		Mail:    mail.New(cfg.MailDriver, cfg.MailFrom),
	}, nil
}

func newVerifier(cfg config.Config) (*auth.Verifier, error) {
	return auth.NewVerifier(auth.Options{Secret: cfg.JWTSecret, Issuer: cfg.JWTIssuer, Audience: cfg.JWTAudience})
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

func grantStaff(ctx context.Context, d *deps.Deps, email, role string) error {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id string
	err = tx.QueryRow(ctx, `update app.accounts set kind = 'staff' where lower(email) = lower($1) and deleted_at is null returning id`, email).Scan(&id)
	if err != nil {
		return fmt.Errorf("no account for %s: sign up first (POST /v1/auth/signup)", email)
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

// seedDemo creates the demo students the login screen offers (apps/student/src/data/mock/users.ts).
// Safe to re-run. Bitrix linking follows the normal job (skipped unless BITRIX_WRITE_ENABLED).
func seedDemo(ctx context.Context, d *deps.Deps) error {
	hash, err := bcrypt.GenerateFromPassword([]byte("demo1234"), 12)
	if err != nil {
		return err
	}
	demo := []struct{ email, first, group string }{
		{"test.academy@example.com", "test Тэмүүлэн", "academy"},
		{"test.language@example.com", "test Номин", "language"},
		{"test.higher@example.com", "test Анужин", "higher"},
	}
	for _, u := range demo {
		var id string
		err := d.DB.QueryRow(ctx, `
			with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
			             on conflict do nothing returning id)
			select id from ins union all select id from app.accounts where lower(email) = $1 and deleted_at is null
			limit 1`, u.email).Scan(&id)
		if err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
			on conflict (account_id) do update set password_hash = excluded.password_hash`, id, string(hash)); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, group_id) values ($1, $2, $3)
			on conflict (account_id) do nothing`, id, u.first, u.group); err != nil {
			return err
		}
		fmt.Printf("%-28s %s (%s)\n", u.email, id, u.group)
	}
	return nil
}
