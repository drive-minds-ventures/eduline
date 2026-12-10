// Package testutil builds the whole API (every module, the real router, a real Postgres) for tests,
// and seeds the accounts they need. Use it from any _test.go file:
//
//	env := testutil.Open(t)                      // skips when no database is configured
//	id, _ := env.SeedStudent(t, "Bat", "Erdene")
//	rec := env.Do(t, "GET", "/v1/me", env.Token(t, id), nil)
//
// The database comes from TEST_DATABASE_URL, else DATABASE_URL (CI sets DATABASE_URL). Migrations run
// first. Rows are not cleaned up: every seed uses fresh UUIDs and emails, so tests don't collide.
package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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

const jwtSecret = "test-only-jwt-secret-0123456789abcdef"

// Env is one running API on a real database.
type Env struct {
	App      *server.App
	Pool     *pgxpool.Pool
	Verifier *auth.Verifier
	Router   http.Handler
}

// Option changes the config the API is built with, e.g. to switch dev tools on.
type Option func(*config.Config)

// Open migrates the test database and builds the API. It skips the test when no database is set.
func Open(t *testing.T, opts ...Option) *Env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL and DATABASE_URL not set; skipping Postgres tests")
	}

	// One request-log line per call drowns the failures; set EDULINE_TEST_LOGS=1 to see them.
	if os.Getenv("EDULINE_TEST_LOGS") == "" {
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	}

	ctx := context.Background()
	if err := db.Migrate(dsn, "up"); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(pool.Close)

	v, err := auth.NewVerifier(auth.Options{Secret: jwtSecret, Issuer: "eduline", Audience: "eduline-app"})
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	store, err := storage.New(storage.Options{})
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	cfg := config.Config{Env: "test", CORSOrigins: []string{"*"}}
	for _, o := range opts {
		o(&cfg)
	}
	bx := bitrix.New(bitrix.Options{WebhookURL: cfg.BitrixWebhookURL, RatePerSec: 1000, WriteEnabled: cfg.BitrixWriteEnable})
	if cfg.BitrixDemo {
		bx = demo.NewClient(0)
	}
	d := &deps.Deps{
		Config: cfg,
		DB:     pool,
		// Not configured unless a test points BitrixWebhookURL at a fake portal or sets BitrixDemo: no call ever
		// reaches a real one.
		Bitrix:  bx,
		Jobs:    jobs.New(pool),
		Storage: store,
		Push:    push.New("log", ""),
		Mail:    mail.New("log", "test@eduline.mn"),
	}
	app := server.New(d, v)
	return &Env{App: app, Pool: pool, Verifier: v, Router: app.Router}
}

// WithBitrixDemo builds the API on the made-up demo portal (internal/bitrix/demo), fresh for this test.
func WithBitrixDemo() Option { return func(c *config.Config) { c.BitrixDemo = true } }

// WithDevTools builds the API with the /dev/bitrix stage tool switched on.
func WithDevTools() Option { return func(c *config.Config) { c.DevToolsEnabled = true } }

// Token signs an access token for the account, as a real sign-in would.
func (e *Env) Token(t *testing.T, accountID string) string {
	t.Helper()
	var email string
	if err := e.Pool.QueryRow(context.Background(), `select coalesce(email, '') from app.accounts where id = $1`, accountID).Scan(&email); err != nil {
		t.Fatalf("token: look up account %s: %v", accountID, err)
	}
	tok, _, err := e.Verifier.Issue(accountID, email, time.Hour)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return tok
}

// Do sends one request through the router. tok "" sends no Authorization header; body nil sends none.
func (e *Env) Do(t *testing.T, method, path, tok string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec
}

// Exec runs SQL for test setup and fails the test on error.
func (e *Env) Exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// SeedAccount inserts an account of kind student, guardian or staff, with nothing attached to it.
func (e *Env) SeedAccount(t *testing.T, kind string) (id, email string) {
	t.Helper()
	id = uuid.NewString()
	email = kind + "-" + id[:8] + "@test.local"
	e.Exec(t, `insert into app.accounts (id, kind, email) values ($1, $2, $3)`, id, kind, email)
	return id, email
}

// SeedStudent inserts a student account with a profile in the academy group.
func (e *Env) SeedStudent(t *testing.T, first, last string) (id, email string) {
	t.Helper()
	id, email = e.SeedAccount(t, "student")
	e.Exec(t, `insert into app.students (account_id, first_name, last_name, group_id) values ($1, $2, $3, 'academy')`, id, first, last)
	return id, email
}

// SeedGuardian inserts a guardian account linked to no student.
func (e *Env) SeedGuardian(t *testing.T) (id, email string) {
	t.Helper()
	return e.SeedAccount(t, "guardian")
}

// LinkGuardian makes guardianID an active guardian of studentID.
func (e *Env) LinkGuardian(t *testing.T, guardianID, studentID string) {
	t.Helper()
	e.Exec(t, `insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status)
		values ($1, $2, 'mother', 'Test Guardian', $3, 'active')`, studentID, guardianID, "+976"+guardianID[:8])
}

// SeedStaff inserts an active staff member with the role: admin, consultant, editor or viewer.
func (e *Env) SeedStaff(t *testing.T, role auth.StaffRole) (id, email string) {
	t.Helper()
	id, email = e.SeedAccount(t, "staff")
	e.Exec(t, `insert into app.staff_members (account_id, role, display_name) values ($1, $2, $3)`, id, string(role), "Test "+string(role))
	return id, email
}
