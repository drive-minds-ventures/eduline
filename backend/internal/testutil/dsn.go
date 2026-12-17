package testutil

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

var (
	dsnOnce sync.Once
	dsnURL  string // the database this test binary uses
	dsnNote string // why it's the shared database, when it is
	dsnErr  error
)

// DSN returns this test package's own database, migrated. The URL comes from TEST_DATABASE_URL, else
// DATABASE_URL; each package gets a database next to that one, named after it plus the package
// (eduline_test → eduline_test_finance), created on first use and kept for the next run.
//
// `go test ./...` runs packages at the same time, and with one shared database a test that empties a table
// or counts its rows could see another package's rows (finance's month close counting a fee that a crm
// test had just confirmed). With a database each, packages only share the server.
//
// When the database user can't create databases, or the URL isn't a postgres:// URL, every package uses
// the named database as before, and the test log says so. The extra databases can be dropped at any time;
// the next run makes them again.
func DSN(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		base = os.Getenv("DATABASE_URL")
	}
	if base == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("CI requires TEST_DATABASE_URL or DATABASE_URL for Postgres integration tests")
		}
		t.Skip("TEST_DATABASE_URL and DATABASE_URL not set; skipping Postgres tests")
	}
	dsnOnce.Do(func() {
		dsnURL, dsnNote, dsnErr = packageDatabase(context.Background(), base, packageName())
		if dsnErr == nil {
			if err := db.Migrate(dsnURL, "up"); err != nil {
				dsnErr = fmt.Errorf("migrate up: %w", err)
			}
		}
	})
	if dsnErr != nil {
		t.Fatalf("test database: %v", dsnErr)
	}
	if dsnNote != "" {
		t.Log(dsnNote)
	}
	return dsnURL
}

// packageName is the test binary's name without ".test": the package's last path element.
func packageName() string {
	name := filepath.Base(os.Args[0])
	name = strings.TrimSuffix(name, ".exe")
	return strings.TrimSuffix(name, ".test")
}

var notIdent = regexp.MustCompile(`[^a-z0-9_]+`)

// packageDatabase returns the URL of base's database plus "_"+pkg, creating that database if needed.
func packageDatabase(ctx context.Context, base, pkg string) (dsn, note string, err error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || strings.Trim(u.Path, "/") == "" {
		return base, "test database: not a postgres:// URL with a database name, so all packages share it", nil
	}
	name := notIdent.ReplaceAllString(strings.ToLower(strings.Trim(u.Path, "/")+"_"+pkg), "_")
	if len(name) > 63 { // Postgres's limit on names
		name = name[:63]
	}

	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		return "", "", err
	}
	defer conn.Close(ctx)
	var exists bool
	if err := conn.QueryRow(ctx, `select exists (select 1 from pg_database where datname = $1)`, name).Scan(&exists); err != nil {
		return "", "", err
	}
	if !exists {
		_, err := conn.Exec(ctx, "create database "+pgx.Identifier{name}.Sanitize())
		var pgErr *pgconn.PgError
		switch {
		case errors.As(err, &pgErr) && pgErr.Code == "42P04": // made by another run of the same package meanwhile
		case errors.As(err, &pgErr) && pgErr.Code == "42501": // no CREATEDB
			return base, "test database: this user can't create databases, so all packages share " + strings.Trim(u.Path, "/") +
				" and may see each other's rows", nil
		case err != nil:
			return "", "", fmt.Errorf("create database %s: %w", name, err)
		}
	}
	u.Path = "/" + name
	return u.String(), "", nil
}
