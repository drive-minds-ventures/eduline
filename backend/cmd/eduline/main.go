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
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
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
	case "seed-test-students":
		return seedTestStudents(ctx, d)
	case "seed-training":
		if cfg.IsProd() {
			return errors.New("seed-training is for dev/staging only")
		}
		return seedTraining(ctx, d, "")
	case "worker":
		verifier, err := newVerifier(cfg)
		if err != nil {
			return err
		}
		app := server.New(d, verifier) // registers job handlers
		go app.Chat.RunRetention(ctx)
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
	if cfg.BitrixDemo {
		slog.Warn("BITRIX_DEMO=1: every Bitrix24 call is answered by the made-up demo portal")
		bx = demo.NewClient(cfg.BitrixCacheTTL)
	}
	return &deps.Deps{
		Config:      cfg,
		DB:          pool,
		BitrixOAuth: oauth,
		Bitrix:      bx,
		Jobs:        jobs.New(pool),
		Storage:     store,
		Push:        push.New(cfg.PushDriver, cfg.ExpoPushToken),
		Mail:        mail.New(cfg.MailDriver, cfg.MailFrom),
	}, nil
}

func newVerifier(cfg config.Config) (*auth.Verifier, error) {
	return auth.NewVerifier(auth.Options{Secret: cfg.JWTSecret, Issuer: cfg.JWTIssuer, Audience: cfg.JWTAudience})
}

func serve(ctx context.Context, cfg config.Config, d *deps.Deps, app *server.App) error {
	go app.Chat.RunFanout(ctx)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if cfg.WorkerInline {
		go app.Chat.RunRetention(ctx)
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
	// An app admin is also a dashboard admin (manages staff, sees every team).
	dash := "staff"
	if role == "admin" {
		dash = "admin"
	}
	if _, err := tx.Exec(ctx, `insert into app.staff_members (account_id, role, dashboard_role) values ($1, $2, $3)
		on conflict (account_id) do update set role = excluded.role, dashboard_role = case when excluded.role = 'admin'
		then 'admin' else app.staff_members.dashboard_role end, active = true`, id, role, dash); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("%s is now %s\n", email, role)
	return nil
}

// seedDemo creates the demo students the login screen offers (apps/student/src/data/mock/users.ts) and the
// dashboard@example.com staff account the dashboard signs in with in docker compose (all with password demo1234).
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
	// The staff dashboard's service account in docker compose (apps/admin signs in as it, see compose.yaml).
	var dash string
	if err := d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'staff', 'dashboard@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'dashboard@example.com' and deleted_at is null
		limit 1`).Scan(&dash); err != nil {
		return err
	}
	// Keeps a password someone already set (README's older signup steps used another one).
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do nothing`, dash, string(hash)); err != nil {
		return err
	}
	if err := grantStaff(ctx, d, "dashboard@example.com", "admin"); err != nil {
		return err
	}
	if err := seedStageAccounts(ctx, d, string(hash)); err != nil {
		return err
	}
	if err := seedTraining(ctx, d, string(hash)); err != nil {
		return err
	}
	if d.Config.BitrixDemo {
		if err := linkDemoStudents(ctx, d); err != nil {
			return err
		}
	}
	return seedContent(ctx, d, string(hash))
}

// linkDemoStudents: on the made-up demo portal (BITRIX_DEMO=1), ties each demo app student to an open deal
// of their programme so the dashboard shows them in a student card's App tab, and starts their chat with one
// message from the student. Each student keeps the deal they got the first time.
func linkDemoStudents(ctx context.Context, d *deps.Deps) error {
	byGroup := []struct {
		email, hello string
		category     int
	}{
		{"test.academy@example.com", "Сайн байна уу! Хичээлийн хуваарь хэзээ гарах вэ?", 3},                     // Сургалт
		{"test.language@example.com", "Сайн байна уу, визний бичиг баримтаа илгээчихлээ. Шалгаад хэлээрэй.", 5}, // D4
		{"test.higher@example.com", "Сайн байна уу! Сургуулийн хариу хэзээ ирэх вэ?", 7},                        // D2 Mongolia
	}
	for _, u := range byGroup {
		var id string
		var linked *int64
		if err := d.DB.QueryRow(ctx, `select s.account_id::text, s.bitrix_contact_id from app.students s
			join app.accounts a on a.id = s.account_id where lower(a.email) = $1 and a.deleted_at is null`, u.email).
			Scan(&id, &linked); err != nil {
			return err
		}
		if linked == nil {
			var page struct {
				Items []struct {
					ID        int64  `json:"id"`
					ContactID *int64 `json:"contactId"`
					StageID   string `json:"stageId"`
				} `json:"items"`
			}
			if err := d.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 2,
				"filter": map[string]any{"categoryId": u.category}, "order": map[string]any{"id": "asc"}}, &page); err != nil {
				return fmt.Errorf("demo portal deals: %w", err)
			}
			for _, it := range page.Items {
				if it.ContactID == nil || strings.HasSuffix(it.StageID, ":WON") || strings.HasSuffix(it.StageID, ":LOSE") {
					continue
				}
				tag, err := d.DB.Exec(ctx, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3,
					bitrix_status = 'matched', bitrix_linked_at = now(), bitrix_error = null
					where account_id = $1 and bitrix_contact_id is null
					  and not exists (select 1 from app.students where bitrix_contact_id = $2)`, id, *it.ContactID, it.ID)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					fmt.Printf("%-28s linked to demo deal %d (contact %d)\n", u.email, it.ID, *it.ContactID)
					break
				}
			}
		}
		if _, err := d.DB.Exec(ctx, `
			with c as (insert into app.conversations (student_id) values ($1)
			           on conflict (student_id) do update set student_id = excluded.student_id returning id)
			insert into app.messages (conversation_id, sender_id, body)
			select c.id, $1, $2 from c where not exists (select 1 from app.messages m where m.conversation_id = c.id)`,
			id, u.hello); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `update app.conversations set last_message_at = coalesce(last_message_at, now())
			where student_id = $1`, id); err != nil {
			return err
		}
	}
	return nil
}

// seedTestStudents creates the test students seed-demo does (the 3 demo students and the step accounts), and
// nothing else: no staff (a staff account with a known password would get an admin token from /v1/auth/login),
// no posts, no training data. They are never linked to Bitrix24 (bitrix_status 'skipped'), so production's
// Bitrix24 writes don't create contacts or deals for them. Allowed in prod, by hand:
// `docker compose exec backend /eduline seed-test-students`. Safe to re-run.
func seedTestStudents(ctx context.Context, d *deps.Deps) error {
	// An e-mail of ours that belongs to someone else's kind of account (staff, guardian) is left alone.
	emails := []string{"test.academy@example.com", "test.language@example.com", "test.higher@example.com"}
	for _, p := range stageProfiles {
		for step := 2; step <= 5; step++ {
			emails = append(emails, fmt.Sprintf("test.%s.%d@example.com", p.slug, step))
		}
	}
	var clash string
	err := d.DB.QueryRow(ctx, `select coalesce(string_agg(email, ', '), '') from app.accounts
		where lower(email) = any($1) and kind <> 'student' and deleted_at is null`, emails).Scan(&clash)
	if err != nil {
		return err
	}
	if clash != "" {
		return fmt.Errorf("not a student account, refusing to touch: %s", clash)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("demo1234"), 12)
	if err != nil {
		return err
	}
	for _, u := range []struct{ email, first, group string }{
		{"test.academy@example.com", "test Тэмүүлэн", "academy"},
		{"test.language@example.com", "test Номин", "language"},
		{"test.higher@example.com", "test Анужин", "higher"},
	} {
		var id string
		if err := d.DB.QueryRow(ctx, `
			with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
			             on conflict do nothing returning id)
			select id from ins union all select id from app.accounts where lower(email) = $1 and deleted_at is null
			limit 1`, u.email).Scan(&id); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
			on conflict (account_id) do update set password_hash = excluded.password_hash`, id, string(hash)); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, group_id, bitrix_status) values ($1, $2, $3, 'skipped')
			on conflict (account_id) do nothing`, id, u.first, u.group); err != nil {
			return err
		}
		fmt.Printf("%-36s %s (%s)\n", u.email, id, u.group)
	}
	return seedStageAccounts(ctx, d, string(hash))
}

// stageProfiles: one test account per group and journey step, so each step can be tried without walking
// through the ones before it. Emails test.<slug>.<step>@example.com, password demo1234. The app's login screen
// lists them (apps/student/src/data/mock/users.ts, stageAccounts) and must match these slugs.
var stageProfiles = []struct{ slug, first, group, applyFrom string }{
	{"academy", "test Тэмүүлэн", "academy", "mn"},
	{"language", "test Номин", "language", "mn"},
	{"university-mn", "test Анужин", "higher", "mn"},
	{"university-kr", "test Билгүүн", "higher", "kr"},
}

// seedStageAccounts creates the stage test accounts (steps 2–5) with app.students.demo_journey_step set. They
// get no Bitrix24 link: screens that read Bitrix24 show their "not linked yet" state, except the contract,
// which opens for a step-5 account without a deal (modules/contracts). Safe to re-run (`serve` runs it on
// every start when SEED_DEMO=true): it resets the step but keeps what was done, a signed contract included.
func seedStageAccounts(ctx context.Context, d *deps.Deps, passwordHash string) error {
	for _, p := range stageProfiles {
		for step := 2; step <= 5; step++ {
			email := fmt.Sprintf("test.%s.%d@example.com", p.slug, step)
			var id string
			err := d.DB.QueryRow(ctx, `
				with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
				             on conflict do nothing returning id)
				select id from ins union all select id from app.accounts where lower(email) = $1 and deleted_at is null
				limit 1`, email).Scan(&id)
			if err != nil {
				return err
			}
			if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
				on conflict (account_id) do update set password_hash = excluded.password_hash`, id, passwordHash); err != nil {
				return err
			}
			// Adults, so the contract doesn't ask for a guardian.
			if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, last_name, birth_date, group_id, apply_from, bitrix_status, demo_journey_step)
				values ($1, $2, $3, '2004-05-17', $4, $5, 'skipped', $6)
				on conflict (account_id) do update set group_id = excluded.group_id, apply_from = excluded.apply_from,
					demo_journey_step = excluded.demo_journey_step`,
				id, p.first, fmt.Sprintf("Алхам%d", step), p.group, p.applyFrom, step); err != nil {
				return err
			}
			fmt.Printf("%-36s step %d (%s/%s)\n", email, step, p.group, p.applyFrom)
		}
	}
	return nil
}

// seedTraining seeds dynamic schedule types, the 1A–6B Korean textbook level chain, textbook chapter steps,
// classes across schedules, and 3 demo student states (active 1B after passing 1A, unplaced new student,
// and failed 2A requiring repeat). Safe to re-run (deterministic IDs + idempotent upserts).
func seedTraining(ctx context.Context, d *deps.Deps, passwordHash string) error {
	if passwordHash == "" {
		hash, err := bcrypt.GenerateFromPassword([]byte("demo1234"), 12)
		if err != nil {
			return err
		}
		passwordHash = string(hash)
	}

	var teacherAccountID string
	err := d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'staff', 'test.teacher@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'test.teacher@example.com' and deleted_at is null
		limit 1`).Scan(&teacherAccountID)
	if err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash`, teacherAccountID, passwordHash); err != nil {
		return err
	}
	if err := grantStaff(ctx, d, "test.teacher@example.com", "consultant"); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		update app.staff_members
		set teams = array['surgalt'], dashboard_role = 'staff', display_name = 'Ким Сүжин багш'
		where account_id = $1`, teacherAccountID); err != nil {
		return err
	}

	const (
		defaultTeacherID = "10000000-0000-4000-8000-000000000001"
		sched3Day    = "60000000-0000-4000-8000-000000000001"
		sched5Day    = "60000000-0000-4000-8000-000000000002"
		schedEvening = "60000000-0000-4000-8000-000000000003"
		schedOnline  = "60000000-0000-4000-8000-000000000004"

		course1A = "21000000-0000-4000-8000-000000000001"
		course1B = "21000000-0000-4000-8000-000000000002"
		course2A = "21000000-0000-4000-8000-000000000003"
		course2B = "21000000-0000-4000-8000-000000000004"
		course3A = "21000000-0000-4000-8000-000000000005"
		course3B = "21000000-0000-4000-8000-000000000006"
		course4A = "21000000-0000-4000-8000-000000000007"
		course4B = "21000000-0000-4000-8000-000000000008"
		course5A = "21000000-0000-4000-8000-000000000009"
		course5B = "21000000-0000-4000-8000-000000000010"
		course6A = "21000000-0000-4000-8000-000000000011"
		course6B = "21000000-0000-4000-8000-000000000012"

		class1A3Day   = "31000000-0000-4000-8000-000000000001"
		class1A5Day   = "31000000-0000-4000-8000-000000000002"
		class1APast   = "31000000-0000-4000-8000-000000000003"
		class1BEve    = "31000000-0000-4000-8000-000000000004"
		class1B5Day   = "31000000-0000-4000-8000-000000000005"
		class2APast   = "31000000-0000-4000-8000-000000000006"
		class2A3Day   = "31000000-0000-4000-8000-000000000007"
		class2AEve    = "31000000-0000-4000-8000-000000000008"
		class2B5Day   = "31000000-0000-4000-8000-000000000009"
		class3A3Day   = "31000000-0000-4000-8000-000000000010"
		assessHigher  = "71000000-0000-4000-8000-000000000001"
	)

	// Retire the earlier Milestone 1 placeholder catalog if present on an existing local dev volume.
	if _, err := d.DB.Exec(ctx, `
		update app.course_classes set deleted_at = now()
		where id in ('30000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000002',
		             '30000000-0000-4000-8000-000000000003','30000000-0000-4000-8000-000000000004',
		             '30000000-0000-4000-8000-000000000005')
		  and deleted_at is null`); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		update app.courses set deleted_at = now(), active = false
		where id in ('20000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000002',
		             '20000000-0000-4000-8000-000000000003')
		  and deleted_at is null`); err != nil {
		return err
	}

	var teacherID string
	if err := d.DB.QueryRow(ctx, `
		insert into app.teachers (id, account_id, full_name, bio, status)
		values ($1, $2, 'Ким Сүжин багш', 'Солонгос хэлний 1A–6B хөтөлбөрийн ахлах багш', 'active')
		on conflict (account_id) do update set deleted_at = null, status = 'active'
		returning id`, defaultTeacherID, teacherAccountID).Scan(&teacherID); err != nil {
		return err
	}

	optID := func(v int64) *int64 { return &v }
	scheduleTypes := []struct {
		id, code, label, desc string
		sortOrder             int
		comingSoon            bool
		bitrixOptionID        *int64
	}{
		{sched3Day, "3day", "7 хоногт 3 удаа", "Даваа, Лхагва, Баасан гарагийн танхимын хуваарь", 10, false, optID(2203)},
		{sched5Day, "5day", "7 хоногт 5 удаа", "Даваа–Баасан гарагийн эрчимжүүлсэн танхимын хуваарь", 20, false, optID(2201)},
		{schedEvening, "evening", "Оройн анги", "Ажил болон сургуулийн дараах 18:30 оройн хуваарь", 30, false, nil},
		{schedOnline, "online", "Онлайн анги", "Удахгүй нээгдэх зайн сургалтын хуваарь", 40, true, optID(2267)},
	}
	for _, st := range scheduleTypes {
		if _, err := d.DB.Exec(ctx, `
			insert into app.training_schedule_types (id, code, label, description, sort_order, active, coming_soon, bitrix_option_id)
			values ($1, $2, $3, $4, $5, true, $6, $7)
			on conflict (id) do nothing`, st.id, st.code, st.label, st.desc, st.sortOrder, st.comingSoon, st.bitrixOptionID); err != nil {
			return err
		}
	}

	type levelSeed struct {
		id, nextID, code, title, desc string
		sortOrder                     int
		bitrixOptionID                int64
		chapters                      [4]string
	}
	levels := []levelSeed{
		{course1A, course1B, "1A", "Солонгос хэл 1A · Анхан I", "Хангыл үсэг, үндсэн авиа, мэндчилгээ ба өдөр тутмын энгийн өгүүлбэр.", 100, 2211, [4]string{"1-р бүлэг · Хангыл үсэг ба авиа", "2-р бүлэг · Мэндчилгээ ба танилцуулга", "3-р бүлэг · Тоо ба цаг хугацаа", "4-р бүлэг · Худалдаа ба хоол захиалах"}},
		{course1B, course2A, "1B", "Солонгос хэл 1B · Анхан II", "Өнгөрсөн ба ирээдүй цаг, уулзалт товлох, зам асуух ба өдөр тутмын яриа.", 200, 2213, [4]string{"5-р бүлэг · Өдөр тутмын төлөвлөгөө", "6-р бүлэг · Зам асуух ба тээвэр", "7-р бүлэг · Уулзалт ба урилга", "8-р бүлэг · Хобби ба амралтын өдөр"}},
		{course2A, course2B, "2A", "Солонгос хэл 2A · Суурь I", "Шалтгаан ба нөхцөл, туршлага ярих, эмнэлэг болон үйлчилгээний харилцаа.", 300, 2215, [4]string{"9-р бүлэг · Цаг агаар ба улирал", "10-р бүлэг · Эрүүл мэнд ба эмнэлэг", "11-р бүлэг · Аялал ба туршлага", "12-р бүлэг · Зөвлөгөө ба хүсэлт"}},
		{course2B, course3A, "2B", "Солонгос хэл 2B · Суурь II", "Шууд бус яриа, харьцуулалт, ахуйн асуудал шийдвэрлэх ба богино эх бичих.", 400, 2217, [4]string{"13-р бүлэг · Орон сууц ба орчин", "14-р бүлэг · Мэдээлэл дамжуулах", "15-р бүлэг · Соёлын ялгаа ба ёс заншил", "16-р бүлэг · Богино эсээ ба тайлбар"}},
		{course3A, course3B, "3A", "Солонгос хэл 3A · Дунд I", "Академик үгийн сан, албан бус ба албан харилцаа, санал бодлоо үндэслэх.", 500, 2219, [4]string{"17-р бүлэг · Нийгмийн харилцаа", "18-р бүлэг · Суралцах арга барил", "19-р бүлэг · Албан захидал ба и-мэйл", "20-р бүлэг · Санал бодлоо илэрхийлэх"}},
		{course3B, course4A, "3B", "Солонгос хэл 3B · Дунд II", "Мэдээ нийтлэл унших, шалтгаан үр дагавар шинжлэх, TOPIK II суурь бичиг.", 600, 2221, [4]string{"21-р бүлэг · Хэвлэл мэдээлэл ба мэдээ", "22-р бүлэг · Технологи ба амьдрал", "23-р бүлэг · Өгөгдөл ба график тайлбар", "24-р бүлэг · Дунд шатны эсээ бичих"}},
		{course4A, course4B, "4A", "Солонгос хэл 4A · Ахисан дунд I", "Солонгосын их сургуулийн лекц ойлгох, хэлэлцүүлэг ба тайлан бичих.", 700, 2223, [4]string{"25-р бүлэг · Их сургуулийн хичээл ба илтгэл", "26-р бүлэг · Эдийн засаг ба хэрэглээ", "27-р бүлэг · Байгаль орчин ба нийгэм", "28-р бүлэг · Шүүмжлэлт уншлага"}},
		{course4B, course5A, "4B", "Солонгос хэл 4B · Ахисан дунд II", "Нарийн холбоос дүрэм, албан ярилцлага ба судалгааны эх бэлтгэх.", 800, 2225, [4]string{"29-р бүлэг · Ажлын ярилцлага ба CV", "30-р бүлэг · Солонгосын түүх ба соёл", "31-р бүлэг · Мэтгэлцээн ба нотолгоо", "32-р бүлэг · Тайлан ба дүгнэлт бичих"}},
		{course5A, course5B, "5A", "Солонгос хэл 5A · Ахисан I", "Мэргэжлийн эх унших, хэлц үг ба соёлын далд утга, гүнзгий яриа.", 900, 2227, [4]string{"33-р бүлэг · Хэлц үг ба зүйр цэцэн үг", "34-р бүлэг · Нийгмийн бодлого ба хандлага", "35-р бүлэг · Академик өгүүлэл унших", "36-р бүлэг · Илтгэл тавих ур чадвар"}},
		{course5B, course6A, "5B", "Солонгос хэл 5B · Ахисан II", "Шинжлэх ухаан, урлаг, олон улсын сэдвээр чөлөөтэй ярих ба бичих.", 1000, 2229, [4]string{"37-р бүлэг · Шинжлэх ухаан ба инноваци", "38-р бүлэг · Урлаг ба утга зохиол", "39-р бүлэг · Олон улсын харилцаа", "40-р бүлэг · Ахисан шатны эсээ"}},
		{course6A, course6B, "6A", "Солонгос хэл 6A · Мэргэжлийн I", "TOPIK 6-р зэргийн түвшний сонсгол, задлан шинжилгээ ба бичгийн найруулга.", 1100, 2231, [4]string{"41-р бүлэг · Уран зохиол ба найруулга", "42-р бүлэг · Хууль ба нийгмийн хэм хэмжээ", "43-р бүлэг · Философи ба сэтгэлгээ", "44-р бүлэг · Академик бичвэрийн бүтэц"}},
		{course6B, "", "6B", "Солонгос хэл 6B · Мэргэжлийн II", "Төгсөлтийн ахисан шат: бүрэн академик илтгэл, судалгаа ба төгсөлтийн шалгалт.", 1200, 2233, [4]string{"45-р бүлэг · Судалгааны эх бичих", "46-р бүлэг · Мэргэжлийн орчуулга", "47-р бүлэг · Төгсөлтийн илтгэл хамгаалах", "48-р бүлэг · Нийт хөтөлбөрийн нэгтгэл"}},
	}

	// Pass 1: insert all levels without next_course_id so FK targets exist before linking.
	for _, lv := range levels {
		if _, err := d.DB.Exec(ctx, `
			insert into app.courses (id, level_code, title, sort_order, description, mode, active, bitrix_option_id)
			values ($1, $2, $3, $4, $5, 'offline', true, $6)
			on conflict (id) do update
			  set sort_order = excluded.sort_order,
			      bitrix_option_id = coalesce(app.courses.bitrix_option_id, excluded.bitrix_option_id)`,
			lv.id, lv.code, lv.title, lv.sortOrder, lv.desc, lv.bitrixOptionID); err != nil {
			return err
		}
	}
	// Pass 2: wire next_course_id chain + curriculum steps (4 textbook chapters + 1 final exam).
	for idx, lv := range levels {
		var nextID *string
		if lv.nextID != "" {
			n := lv.nextID
			nextID = &n
		}
		if _, err := d.DB.Exec(ctx, `
			update app.courses set next_course_id = $2 where id = $1 and next_course_id is null`,
			lv.id, nextID); err != nil {
			return err
		}
		steps := []struct{ title, desc string }{
			{lv.chapters[0], "Нэгдсэн сурах бичгийн үндсэн хичээл ба дасгал"},
			{lv.chapters[1], "Үгийн сан, дүрмийн дадлага ба харилцан яриа"},
			{lv.chapters[2], "Сонсгол, уншлагын бататгал дасгал"},
			{lv.chapters[3], "Бичиг ба ярианы нэгтгэсэн дадлага"},
			{fmt.Sprintf("%s түвшний төгсөлтийн шалгалт", lv.code), "Тэнцвэл дараагийн түвшин автоматаар нээгдэнэ"},
		}
		for sIdx, st := range steps {
			stepUUID := fmt.Sprintf("41000000-0000-4000-8000-%012d", (idx+1)*100+(sIdx+1))
			if _, err := d.DB.Exec(ctx, `
				insert into app.curriculum_steps (id, course_id, step_order, title, description)
				values ($1, $2, $3, $4, $5)
				on conflict (id) do nothing`, stepUUID, lv.id, sIdx+1, st.title, st.desc); err != nil {
				return err
			}
		}
	}

	classes := []struct {
		id, courseID, schedTypeID, name, status, schedule string
		seats, startOffsetDays                            int
	}{
		{class1A3Day, course1A, sched3Day, "1A · 3 өдрийн анги (Да, Лх, Ба 10:00)", "open", `{"days":"Даваа, Лхагва, Баасан","time":"10:00–12:00","location":"Улаанбаатар · 204 тоот"}`, 14, 7},
		{class1A5Day, course1A, sched5Day, "1A · 5 өдрийн эрчимжүүлсэн анги (09:00)", "open", `{"days":"Даваа – Баасан","time":"09:00–11:00","location":"Улаанбаатар · 201 тоот"}`, 12, 10},
		{class1APast, course1A, schedEvening, "1A · Оройн анги (Өмнөх элсэлт)", "completed", `{"days":"Даваа – Пүрэв","time":"18:30–20:30","location":"Улаанбаатар · 302 тоот"}`, 15, -60},
		{class1BEve, course1B, schedEvening, "1B · Оройн анги (Да–Пү 18:30)", "in_progress", `{"days":"Даваа – Пүрэв","time":"18:30–20:30","location":"Улаанбаатар · 302 тоот"}`, 15, -14},
		{class1B5Day, course1B, sched5Day, "1B · 5 өдрийн анги (14:00)", "open", `{"days":"Даваа – Баасан","time":"14:00–16:00","location":"Улаанбаатар · 205 тоот"}`, 12, 7},
		{class2APast, course2A, sched3Day, "2A · 3 өдрийн анги (Өмнөх элсэлт)", "completed", `{"days":"Даваа, Лхагва, Баасан","time":"14:00–16:00","location":"Улаанбаатар · 305 тоот"}`, 14, -50},
		{class2A3Day, course2A, sched3Day, "2A · 3 өдрийн анги (Да, Лх, Ба 15:00)", "open", `{"days":"Даваа, Лхагва, Баасан","time":"15:00–17:00","location":"Улаанбаатар · 305 тоот"}`, 14, 5},
		{class2AEve, course2A, schedEvening, "2A · Оройн анги (Да–Пү 19:00)", "open", `{"days":"Даваа – Пүрэв","time":"19:00–21:00","location":"Улаанбаатар · 304 тоот"}`, 15, 12},
		{class2B5Day, course2B, sched5Day, "2B · 5 өдрийн анги (10:00)", "open", `{"days":"Даваа – Баасан","time":"10:00–12:00","location":"Улаанбаатар · 301 тоот"}`, 12, 9},
		{class3A3Day, course3A, sched3Day, "3A · 3 өдрийн анги (Мя, Пү, Бя 11:00)", "open", `{"days":"Мягмар, Пүрэв, Бямба","time":"11:00–13:00","location":"Улаанбаатар · 401 тоот"}`, 12, 14},
	}
	for _, cl := range classes {
		if _, err := d.DB.Exec(ctx, `
			insert into app.course_classes (id, course_id, schedule_type_id, teacher_id, name, starts_on, schedule, seats, status)
			values ($1, $2, $3, $4, $5, current_date + $6::int, $7::jsonb, $8, $9)
			on conflict (id) do update
			  set schedule_type_id = coalesce(app.course_classes.schedule_type_id, excluded.schedule_type_id)`,
			cl.id, cl.courseID, cl.schedTypeID, teacherID, cl.name, cl.startOffsetDays, cl.schedule, cl.seats, cl.status); err != nil {
			return err
		}
	}

	studentByEmail := func(email string) (string, bool) {
		var sid string
		err := d.DB.QueryRow(ctx, `
			select s.account_id from app.students s
			join app.accounts a on a.id = s.account_id
			where lower(a.email) = $1 and a.deleted_at is null`, email).Scan(&sid)
		return sid, err == nil
	}

	// Demo student 1: test.academy@example.com — graduated 1A, eligible for 1B, actively studying 1B evening.
	if academyStudentID, ok := studentByEmail("test.academy@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			update app.students
			set eligible_course_id = $2, eligibility_source = 'exam_passed', eligibility_updated_at = now() - interval '14 days'
			where account_id = $1 and eligible_course_id is null`, academyStudentID, course1B); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, last_completed_step_id, exam_result, exam_graded_at, exam_graded_by, contract_signed_at, paid_at)
			values ($1, $2, 'completed', '41000000-0000-4000-8000-000000000105', 'passed', now() - interval '14 days', $3, now() - interval '60 days', now() - interval '60 days')
			on conflict (class_id, student_id) do nothing`, class1APast, academyStudentID, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, '41000000-0000-4000-8000-000000000105', 'completed', $3)
			on conflict (student_id, course_id) do nothing`, academyStudentID, course1A, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, last_completed_step_id, contract_signed_at, paid_at)
			values ($1, $2, 'active', '41000000-0000-4000-8000-000000000203', now() - interval '12 days', now() - interval '12 days')
			on conflict (class_id, student_id) do nothing`, class1BEve, academyStudentID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, '41000000-0000-4000-8000-000000000203', 'in_progress', $3)
			on conflict (student_id, course_id) do nothing`, academyStudentID, course1B, teacherAccountID); err != nil {
			return err
		}

		now := time.Now().UTC().Truncate(time.Hour)
		sessions := []struct {
			id, title, loc, status string
			startOffset            time.Duration
			attStatus, attNote     string
		}{
			{"51000000-0000-4000-8000-000000000001", "5-р бүлэг · Өдөр тутмын төлөвлөгөө", "Eduline төв · 302 тоот", "completed", -144 * time.Hour, "present", "Идэвхтэй оролцсон."},
			{"51000000-0000-4000-8000-000000000002", "6-р бүлэг · Зам асуух ба тээвэр", "Eduline төв · 302 тоот", "completed", -96 * time.Hour, "late", "10 минут хоцорч орсон."},
			{"51000000-0000-4000-8000-000000000003", "7-р бүлэг · Уулзалт ба урилга", "Eduline төв · 302 тоот", "completed", -48 * time.Hour, "excused", "Урьдчилан мэдэгдэж чөлөө авсан."},
			{"51000000-0000-4000-8000-000000000004", "8-р бүлэг · Хобби ба амралтын өдөр", "Eduline төв · 302 тоот", "scheduled", 24 * time.Hour, "", ""},
			{"51000000-0000-4000-8000-000000000005", "1B ярианы дадлага ба давталт", "Eduline төв · 302 тоот", "scheduled", 72 * time.Hour, "", ""},
			{"51000000-0000-4000-8000-000000000006", "1B түвшний төгсөлтийн шалгалт", "Eduline төв · 302 тоот", "scheduled", 144 * time.Hour, "", ""},
		}
		for _, s := range sessions {
			startsAt := now.Add(s.startOffset)
			endsAt := startsAt.Add(2 * time.Hour)
			if _, err := d.DB.Exec(ctx, `
				insert into app.class_sessions (id, class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
				values ($1, $2, $3, $4, $5, $6, $7, $8)
				on conflict (id) do nothing`,
				s.id, class1BEve, teacherID, s.title, startsAt, endsAt, s.loc, s.status); err != nil {
				return err
			}
			if s.attStatus != "" {
				if _, err := d.DB.Exec(ctx, `
					insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
					values ($1, $2, $3, $4, $5)
					on conflict (session_id, student_id) do nothing`,
					s.id, academyStudentID, s.attStatus, s.attNote, teacherAccountID); err != nil {
					return err
				}
			}
		}
	}

	// Demo student 2: test.language@example.com stays unplaced (eligible_course_id = NULL)
	// so the mandatory placement assessment gate can be exercised immediately.

	// Demo student 3: test.higher@example.com — placed into 2A, failed 2A final exam, must repeat 2A.
	if higherStudentID, ok := studentByEmail("test.higher@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			insert into app.placement_assessments (id, student_id, format, status, placed_course_id, evaluated_by, evaluated_at, note)
			values ($1, $2, 'in_person', 'completed', $3, $4, now() - interval '55 days', 'Түвшин тогтоох уулзалтаар 2A түвшинд хуваарилав.')
			on conflict (id) do nothing`, assessHigher, higherStudentID, course2A, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, exam_result, exam_graded_at, exam_graded_by, contract_signed_at, paid_at)
			values ($1, $2, 'failed', 'failed', now() - interval '3 days', $3, now() - interval '50 days', now() - interval '50 days')
			on conflict (class_id, student_id) do nothing`, class2APast, higherStudentID, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			update app.students
			set eligible_course_id = $2, eligibility_source = 'repeat_required', eligibility_updated_at = now() - interval '3 days'
			where account_id = $1 and eligible_course_id is null`, higherStudentID, course2A); err != nil {
			return err
		}
	}

	fmt.Printf("%-28s %s (seeded dynamic training catalog 1A–6B)\n", "test.teacher@example.com", teacherID)
	return nil
}
