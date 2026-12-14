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
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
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

	// The universities' document lists ship with the API: written again only when they changed.
	if cmd == "serve" && cfg.MigrateOnStart {
		res, err := crm.ImportRequirements(ctx, d.DB, false)
		if err != nil {
			return fmt.Errorf("import requirements: %w", err)
		}
		if !res.Skipped {
			slog.Info("university requirements imported", "lists", res.Lists, "documents", res.Documents, "schoolsAdded", len(res.SchoolsAdded), "forms", res.Forms)
		}
	}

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
	case "import-requirements":
		res, err := crm.ImportRequirements(ctx, d.DB, len(args) > 1 && args[1] == "--force")
		if err != nil {
			return err
		}
		if res.Skipped {
			fmt.Println("university requirements: already imported (--force to write them again)")
			return nil
		}
		fmt.Printf("university requirements: %d bachelor and %d master lists (%d and %d documents), %d forms with %d fields; %d schools matched, added unpublished: %s\n",
			res.Lists["ba"], res.Lists["ma"], res.Documents["ba"], res.Documents["ma"], res.Forms, res.Fields, res.SchoolsMatched, strings.Join(res.SchoolsAdded, ", "))
		return nil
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

// seedTraining seeds representative Korean language courses, steps, classes, sessions, attendance, and progress
// for test.academy@example.com. Safe to re-run (deterministic IDs + ON CONFLICT DO NOTHING).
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

	const (
		teacherID         = "10000000-0000-4000-8000-000000000001"
		courseSejong1A    = "20000000-0000-4000-8000-000000000001"
		courseTopik1      = "20000000-0000-4000-8000-000000000002"
		courseTopik2      = "20000000-0000-4000-8000-000000000003"
		classSejongEve    = "30000000-0000-4000-8000-000000000001"
		classSejongMorn   = "30000000-0000-4000-8000-000000000002"
		classTopik1Eve    = "30000000-0000-4000-8000-000000000003"
		classTopik1Wknd   = "30000000-0000-4000-8000-000000000004"
		classTopik2Online = "30000000-0000-4000-8000-000000000005"
	)

	if _, err := d.DB.Exec(ctx, `
		insert into app.teachers (id, account_id, full_name, bio, status)
		values ($1, $2, 'Ким Сүжин багш', 'Сэжон болон TOPIK хөтөлбөрийн ахлах багш', 'active')
		on conflict (account_id) do nothing`, teacherID, teacherAccountID); err != nil {
		return err
	}

	courses := []struct {
		id, code, title, desc, mode string
		level                       int
		steps                       []struct{ id, title, desc string }
	}{
		{
			id: courseSejong1A, code: "SEJONG-1A", title: "Сэжон 1A · Анхан шат",
			desc: "Солонгос хэлний анхан шатны цагаан толгой, өдөр тутмын яриа ба суурь дүрэм.", mode: "hybrid", level: 1,
			steps: []struct{ id, title, desc string }{
				{"40000000-0000-4000-8000-000000000001", "Хангыл үсэг ба авиа", "Эгшиг, гийгүүлэгч ба үе холбох дүрэм"},
				{"40000000-0000-4000-8000-000000000002", "Мэндчилгээ ба танилцуулга", "Өөрийгөө танилцуулах, мэргэжил, улс орон"},
				{"40000000-0000-4000-8000-000000000003", "Тоо ба цаг хугацаа", "Солонгос ба хятад тоо, цаг хэлэх"},
				{"40000000-0000-4000-8000-000000000004", "Өдөр тутмын худалдаа ба хоол", "Үнэ асуух, захиалга өгөх харилцан яриа"},
				{"40000000-0000-4000-8000-000000000005", "1A түвшний нэгтгэл ба шалгалт", "Сонсгол, уншлага, ярианы түвшний шалгалт"},
			},
		},
		{
			id: courseTopik1, code: "TOPIK-1", title: "TOPIK I бэлтгэл",
			desc: "TOPIK 1–2-р зэрэгт бэлтгэх сонсгол, уншлагын стратеги ба жишиг тест.", mode: "offline", level: 2,
			steps: []struct{ id, title, desc string }{
				{"40000000-0000-4000-8000-000000000011", "TOPIK I үгийн сан ба суурь дүрэм", "Түгээмэл 800 үг ба нөхцөлүүд"},
				{"40000000-0000-4000-8000-000000000012", "Сонсголын 1-р хэсэг", "Богино харилцан яриа ба зураг тааруулах"},
				{"40000000-0000-4000-8000-000000000013", "Уншлагын стратеги", "Зарлал, мессеж, богино эх унших"},
				{"40000000-0000-4000-8000-000000000014", "Жишиг шалгалт №1", "Цаг барьж шалгалт өгөх ба алдааны шинжилгээ"},
				{"40000000-0000-4000-8000-000000000015", "Жишиг шалгалт №2 ба зөвлөгөө", "Сүүлийн шалгалт ба онооны үнэлгээ"},
			},
		},
		{
			id: courseTopik2, code: "TOPIK-2", title: "TOPIK II дунд шат",
			desc: "TOPIK 3–4-р зэрэгт зориулсан бичгийн даалгавар, академик уншлага.", mode: "online", level: 4,
			steps: []struct{ id, title, desc string }{
				{"40000000-0000-4000-8000-000000000021", "Дунд шатны холбоос дүрэм", "Шалтгаан, нөхцөл, эсрэгцэл илэрхийлэх"},
				{"40000000-0000-4000-8000-000000000022", "Бичгийн 51–52-р даалгавар", "Албан ба тайлбар бичвэр нөхөх"},
				{"40000000-0000-4000-8000-000000000023", "График тайлбарлах (53-р даалгавар)", "Өгөгдөл харьцуулж дүгнэх бүтэц"},
				{"40000000-0000-4000-8000-000000000024", "Эссэ бичих (54-р даалгавар)", "Санаа гаргах ба догол мөр зохион байгуулах"},
				{"40000000-0000-4000-8000-000000000025", "Бүрэн жишиг шалгалт", "Сонсгол, бичиг, уншлагын нэгдсэн сорил"},
			},
		},
	}

	for _, c := range courses {
		if _, err := d.DB.Exec(ctx, `
			insert into app.courses (id, level_code, title, level, description, mode, active)
			values ($1, $2, $3, $4, $5, $6, true)
			on conflict (id) do nothing`, c.id, c.code, c.title, c.level, c.desc, c.mode); err != nil {
			return err
		}
		for i, st := range c.steps {
			if _, err := d.DB.Exec(ctx, `
				insert into app.curriculum_steps (id, course_id, step_order, title, description)
				values ($1, $2, $3, $4, $5)
				on conflict (id) do nothing`, st.id, c.id, i+1, st.title, st.desc); err != nil {
				return err
			}
		}
	}

	classes := []struct {
		id, courseID, name, status, schedule string
		seats                                int
	}{
		{classSejongEve, courseSejong1A, "Оройн анги · Даваа–Пүрэв 18:30", "in_progress", `{"days":"Даваа – Пүрэв","time":"18:30–20:30","location":"Улаанбаатар · 302 тоот"}`, 15},
		{classSejongMorn, courseSejong1A, "Өглөөний анги · Даваа–Баасан 09:00", "open", `{"days":"Даваа – Баасан","time":"09:00–11:00","location":"Улаанбаатар · 204 тоот"}`, 12},
		{classTopik1Eve, courseTopik1, "Оройн анги · Мягмар, Пүрэв 19:00", "open", `{"days":"Мягмар, Пүрэв","time":"19:00–21:00","location":"Улаанбаатар · 305 тоот"}`, 15},
		{classTopik1Wknd, courseTopik1, "Амралтын өдрийн анги · Бямба 10:00", "open", `{"days":"Бямба, Ням","time":"10:00–13:00","location":"Улаанбаатар · 301 тоот"}`, 12},
		{classTopik2Online, courseTopik2, "Онлайн анги · Даваа, Лхагва 20:00", "open", `{"days":"Даваа, Лхагва","time":"20:00–22:00","location":"Онлайн · Zoom"}`, 20},
	}
	for _, cl := range classes {
		if _, err := d.DB.Exec(ctx, `
			insert into app.course_classes (id, course_id, teacher_id, name, starts_on, schedule, seats, status)
			values ($1, $2, $3, $4, current_date + 7, $5::jsonb, $6, $7)
			on conflict (id) do nothing`, cl.id, cl.courseID, teacherID, cl.name, cl.schedule, cl.seats, cl.status); err != nil {
			return err
		}
	}

	var academyStudentID string
	err = d.DB.QueryRow(ctx, `
		select s.account_id from app.students s
		join app.accounts a on a.id = s.account_id
		where lower(a.email) = 'test.academy@example.com' and a.deleted_at is null`).Scan(&academyStudentID)
	if err != nil {
		// Demo students may not be seeded yet if running seed-training standalone.
		return nil
	}

	if _, err := d.DB.Exec(ctx, `
		insert into app.enrollments (class_id, student_id, status)
		values ($1, $2, 'active')
		on conflict (class_id, student_id) do nothing`, classSejongEve, academyStudentID); err != nil {
		return err
	}

	if _, err := d.DB.Exec(ctx, `
		insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
		values ($1, $2, $3, 'in_progress', $4)
		on conflict (student_id, course_id) do nothing`,
		academyStudentID, courseSejong1A, "40000000-0000-4000-8000-000000000003", teacherAccountID); err != nil {
		return err
	}

	now := time.Now().UTC().Truncate(time.Hour)
	sessions := []struct {
		id, title, loc, status string
		startOffset            time.Duration
		attStatus, attNote     string
	}{
		{"50000000-0000-4000-8000-000000000001", "Хангыл эгшиг ба гийгүүлэгч", "Eduline төв · 302 тоот", "completed", -144 * time.Hour, "present", "Идэвхтэй оролцсон."},
		{"50000000-0000-4000-8000-000000000002", "Мэндчилгээ ба танилцуулга", "Eduline төв · 302 тоот", "completed", -96 * time.Hour, "late", "10 минут хоцорч орсон."},
		{"50000000-0000-4000-8000-000000000003", "Тоо ба цаг хугацаа", "https://zoom.us/j/9876543210", "completed", -48 * time.Hour, "excused", "Урьдчилан мэдэгдэж чөлөө авсан."},
		{"50000000-0000-4000-8000-000000000004", "Өдөр тутмын худалдаа ба хоол", "Eduline төв · 302 тоот", "scheduled", 24 * time.Hour, "", ""},
		{"50000000-0000-4000-8000-000000000005", "Харилцан ярианы дадлага", "https://zoom.us/j/9876543210", "scheduled", 72 * time.Hour, "", ""},
		{"50000000-0000-4000-8000-000000000006", "1A түвшний нэгтгэл давталт", "Eduline төв · 302 тоот", "scheduled", 144 * time.Hour, "", ""},
	}
	for _, s := range sessions {
		startsAt := now.Add(s.startOffset)
		endsAt := startsAt.Add(2 * time.Hour)
		if _, err := d.DB.Exec(ctx, `
			insert into app.class_sessions (id, class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
			values ($1, $2, $3, $4, $5, $6, $7, $8)
			on conflict (id) do nothing`,
			s.id, classSejongEve, teacherID, s.title, startsAt, endsAt, s.loc, s.status); err != nil {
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
	fmt.Printf("%-28s %s (seeded training data)\n", "test.teacher@example.com", teacherID)
	return nil
}
