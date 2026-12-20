// Package db opens the Postgres pool and runs the embedded goose migrations.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for goose
	"github.com/pressly/goose/v3"

	"github.com/drive-minds-ventures/eduline/backend/migrations"
)

// minPoolConns is the pool size when DATABASE_URL doesn't set pool_max_conns. pgxpool's own default is
// max(4, CPUs), and each job worker holds a connection for as long as its job runs (jobs.go keeps the claim
// open), so on a small server a burst of jobs could leave no connection for API requests.
const minPoolConns = 20

func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(url, "pool_max_conns") && cfg.MaxConns < minPoolConns {
		cfg.MaxConns = minPoolConns
	}
	cfg.ConnConfig.Tracer = queryTracer{}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	return pool, nil
}

// migrateLockKey is the advisory lock Migrate holds ("eduline" in ASCII), so two processes migrating the
// same database at once (test packages run in parallel; the API migrating on start) take turns instead of
// both creating the same tables.
const migrateLockKey int64 = 0x6564756c696e65

// migrateMu does the same within one process: goose keeps its settings in package globals.
var migrateMu sync.Mutex

// Migrate applies migrations/*.sql. cmd: "up" | "down" | "status".
func Migrate(url, cmd string) error {
	migrateMu.Lock()
	defer migrateMu.Unlock()
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	// Separate version table inside our own schema.
	goose.SetTableName("app.goose_db_version")

	// The lock is per session, so it lives on one connection held open until the migration ends. Closing
	// that connection (also when the process dies) releases it.
	ctx := context.Background()
	lock, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, err := lock.ExecContext(ctx, `select pg_advisory_lock($1)`, migrateLockKey); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer lock.ExecContext(ctx, `select pg_advisory_unlock($1)`, migrateLockKey) //nolint:errcheck // closing the connection releases it too

	if _, err := sqlDB.Exec(`create schema if not exists app`); err != nil {
		return err
	}
	switch cmd {
	case "up":
		// Branches add migrations in parallel, so one can merge with a lower number than one a database already
		// ran (#123's 00048 after #125's 00049). Apply such a migration instead of refusing to start.
		return goose.Up(sqlDB, ".", goose.WithAllowMissing())
	case "down":
		return goose.Down(sqlDB, ".")
	case "status":
		return goose.Status(sqlDB, ".")
	}
	return fmt.Errorf("unknown migrate command %q", cmd)
}

// IsNoRows reports pgx's "no rows" so stores can map it to 404.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
