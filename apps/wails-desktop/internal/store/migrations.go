package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

// migrationsFS embeds every *.sql file in migrations/ into the binary.
//
// //go:embed is a compiler directive: the named files are compiled into the
// executable, so a shipped desktop app never needs to find them on disk. They
// stay real .sql files in the repo, which means syntax highlighting, a SQL
// formatter and normal diffs — none of which work for SQL in a Go string.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// migrate brings the schema up to date with goose. goose keeps its own
// goose_db_version table, understands the -- +goose Up annotations in the SQL
// files, and runs each migration in a transaction.
//
// It runs before the store is wrapped for queries, on the plain *sql.DB: the
// driver (Turso here, liustack/sqlite in the worker) is any database/sql
// driver, and goose does not need to know which one beyond the SQL dialect.
func migrate(ctx context.Context, db *sql.DB) error {
	// The embedded files live under migrations/; fs.Sub re-roots the FS so
	// goose sees 0001_init.sql at the top level instead of migrations/0001...
	migrations, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("store: migrations: %w", err)
	}
	// DialectTurso is goose's SQLite dialect with Turso's quirks. The worker's
	// liustack driver would use DialectSQLite3: both speak SQLite.
	provider, err := goose.NewProvider(goose.DialectTurso, db, migrations)
	if err != nil {
		return fmt.Errorf("store: goose: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("store: migrate: %w", err)
	}
	return nil
}
