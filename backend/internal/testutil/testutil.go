// Package testutil builds the whole API (every module, the real router, a real Postgres) for tests,
// and seeds the accounts they need. Use it from any _test.go file:
//
//	env := testutil.Open(t)                      // skips when no database is configured
//	id, _ := env.SeedStudent(t, "Bat", "Erdene")
//	rec := env.Do(t, "GET", "/v1/me", env.Token(t, id), nil)
//
// The database comes from TEST_DATABASE_URL, else DATABASE_URL (CI sets DATABASE_URL); each test package
// gets its own copy next to it (see DSN). Migrations run first. Rows are not cleaned up: every seed uses
// fresh UUIDs and emails, so tests don't collide.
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

const jwtSecret = "test-only-jwt-secret-0123456789abcdef" //nolint:gosec // G101: tests only

// Env is one running API on a real database.
type Env struct {
	App      *server.App
	Deps     *deps.Deps // what the API was built with, for code that takes deps directly (seeds, jobs)
	Pool     *pgxpool.Pool
	Verifier *auth.Verifier
	Router   http.Handler
}

// Option changes the config the API is built with, e.g. to switch dev tools on.
type Option func(*config.Config)

// Open builds the API on this package's own test database (DSN). It skips the test when no database is set.
func Open(t *testing.T, opts ...Option) *Env {
	t.Helper()
	dsn := DSN(t)

	// One request-log line per call drowns the failures; set EDULINE_TEST_LOGS=1 to see them.
	if os.Getenv("EDULINE_TEST_LOGS") == "" {
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	}

	ctx := context.Background()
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
	// A made-up seal key, as every real server has one (compose.prod.yaml requires CRM_TOKEN_KEY).
	cfg := config.Config{Env: "test", CORSOrigins: []string{"*"}, CRMTokenKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY"} //nolint:gosec // G101: a made-up key, only for tests
	for _, o := range opts {
		o(&cfg)
	}
	bx := bitrix.New(bitrix.Options{WebhookURL: cfg.BitrixWebhookURL, RatePerSec: 1000, WriteEnabled: cfg.BitrixWriteEnable})
	if cfg.BitrixDemo {
		bx = demo.NewClient(0)
		// A fresh portal gives its new contacts the same ids again: numbers an earlier test typed for them go.
		if _, err := pool.Exec(ctx, `delete from app.crm_secrets where entity_type_id = 3 and ours`); err != nil {
			t.Fatal(err)
		}
	}
	if cfg.BitrixDemo {
		if _, err := pool.Exec(ctx, `delete from app.result_talks`); err != nil { // same numbers again, as above
			t.Fatal(err)
		}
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
		Mail:    mail.Log("test@eduline.mn"),
	}
	app := server.New(d, v)
	// The one-off move of old answers into the sealed tables, booked at every start with a key: a test of something
	// else would run it in place of the job it waits for.
	if _, err := pool.Exec(ctx, `delete from app.jobs where kind = 'crm.seal_backlog' and done_at is null`); err != nil {
		t.Fatal(err)
	}
	// Alerts go out at any hour, so no test depends on the time it runs at (platform/alerts; its own tests set hours).
	if _, err := pool.Exec(ctx, `insert into app.org_settings (key, value) values ('messages.hours',
		'{"mn":{"days":[1,2,3,4,5,6,7],"from":"00:00","to":"24:00"},"kr":{"days":[1,2,3,4,5,6,7],"from":"00:00","to":"24:00"}}')
		on conflict (key) do update set value = excluded.value`); err != nil {
		t.Fatal(err)
	}
	return &Env{App: app, Deps: d, Pool: pool, Verifier: v, Router: app.Router}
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

// SeedStudent inserts a student account with a profile in the academy group, born 2000-01-01 (an adult: a test of
// the under-18 rule sets its own birth date).
func (e *Env) SeedStudent(t *testing.T, first, last string) (id, email string) {
	t.Helper()
	id, email = e.SeedAccount(t, "student")
	e.Exec(t, `insert into app.students (account_id, first_name, last_name, birth_date, group_id) values ($1, $2, $3, '2000-01-01', 'academy')`, id, first, last)
	e.Exec(t, `insert into app.student_programs (student_id, group_id, status) values ($1, 'academy', 'active')`, id)
	return id, email
}

// SetStudentGroup replaces a student's active program membership with group and updates app.students.group_id.
func (e *Env) SetStudentGroup(t *testing.T, studentID, group string) {
	t.Helper()
	e.Exec(t, `delete from app.student_programs where student_id = $1`, studentID)
	e.Exec(t, `insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')`, studentID, group)
	e.Exec(t, `update app.students set group_id = $2 where account_id = $1`, studentID, group)
}

// AddStudentProgram enrolls a student in an additional active program.
func (e *Env) AddStudentProgram(t *testing.T, studentID, group string) {
	t.Helper()
	e.Exec(t, `insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')
		on conflict (student_id, group_id) do update set status = 'active', updated_at = now()`, studentID, group)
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

// SetDashboard gives a staff account its dashboard role (admin, manager, accountant, staff) and teams, which decide the
// students they see. SeedStaff's have none: dashboard role staff, no team, so no student.
func (e *Env) SetDashboard(t *testing.T, staffID, role string, teams ...string) {
	t.Helper()
	if teams == nil {
		teams = []string{}
	}
	e.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3 where account_id = $1`, staffID, role, teams)
}
