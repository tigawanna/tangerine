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
	if err := adoptLegacyUserVersion(ctx, db, provider); err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("store: migrate: %w", err)
	}
	// Keep PRAGMA user_version in step with goose. It is no longer how this
	// build migrates, but older builds read it to refuse a newer database
	// instead of running against a schema they do not know.
	return syncLegacyUserVersion(ctx, db, provider)
}

// adoptLegacyUserVersion hands a database migrated by the old PRAGMA
// user_version runner over to goose without re-running its migrations.
//
// Old databases have user_version = N and no goose_db_version table. goose
// starts at 0, so it would try to apply 0001 again and fail on "table already
// exists". Marking 1..N as applied in goose's table makes its first Up a no-op
// for those files.
func adoptLegacyUserVersion(ctx context.Context, db *sql.DB, provider *goose.Provider) error {
	var userVersion int64
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&userVersion); err != nil {
		return fmt.Errorf("store: read user_version: %w", err)
	}
	if userVersion == 0 {
		return nil // fresh database: goose applies everything
	}
	// Old builds refused a database newer than their migrations; keep that
	// protection so a downgraded app cannot silently use a newer schema.
	sources := provider.ListSources()
	if len(sources) == 0 {
		return fmt.Errorf("store: no migrations embedded")
	}
	latest := sources[len(sources)-1].Version
	if userVersion > latest {
		return fmt.Errorf("store: database version %d is newer than %d migrations", userVersion, latest)
	}
	// GetDBVersion creates goose_db_version (seeding version 0) when missing.
	current, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("store: goose version: %w", err)
	}
	if current != 0 {
		return nil // already handed over (or mid-way): leave it to goose
	}
	for version := int64(1); version <= userVersion; version++ {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, ?)`,
			version, true,
		); err != nil {
			return fmt.Errorf("store: adopt migration %d: %w", version, err)
		}
	}
	return nil
}

// syncLegacyUserVersion mirrors goose's latest applied version into
// PRAGMA user_version, the number older builds read.
func syncLegacyUserVersion(ctx context.Context, db *sql.DB, provider *goose.Provider) error {
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("store: goose version: %w", err)
	}
	// PRAGMA does not accept a bound parameter; version is an int64 that
	// came from goose, never from user input.
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, version)); err != nil {
		return fmt.Errorf("store: write user_version: %w", err)
	}
	return nil
}
