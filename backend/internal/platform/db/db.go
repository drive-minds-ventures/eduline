// Package db opens the Postgres pool and runs the embedded goose migrations.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for goose
	"github.com/pressly/goose/v3"

	"github.com/drive-minds-ventures/eduline/backend/migrations"
)

func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	return pool, nil
}

// Migrate applies migrations/*.sql. cmd: "up" | "down" | "status".
func Migrate(url, cmd string) error {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	// Separate version table so this can live next to Supabase's own schema.
	goose.SetTableName("app.goose_db_version")
	if _, err := sqlDB.Exec(`create schema if not exists app`); err != nil {
		return err
	}
	switch cmd {
	case "up":
		return goose.Up(sqlDB, ".")
	case "down":
		return goose.Down(sqlDB, ".")
	case "status":
		return goose.Status(sqlDB, ".")
	}
	return fmt.Errorf("unknown migrate command %q", cmd)
}

// IsNoRows reports pgx's "no rows" so stores can map it to 404.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
