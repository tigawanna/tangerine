package store

import (
	"context"
	"embed"
	"fmt"
	"strings"

	"github.com/pocketbase/dbx"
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

// migration is one numbered file, e.g. migrations/0001_init.sql.
type migration struct {
	name   string // for error messages only
	script string // the file's SQL
}

// loadMigrations reads the embedded files in filename order. ReadDir returns
// entries sorted by name, so 0001 runs before 0002 etc.; a file's position in
// the slice is its PRAGMA user_version number.
func loadMigrations() ([]migration, error) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("store: read migrations: %w", err)
	}
	var files []migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		name := "migrations/" + entry.Name()
		script, err := migrationsFS.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("store: read %s: %w", name, err)
		}
		files = append(files, migration{name: name, script: string(script)})
	}
	return files, nil
}

// migrate brings the schema up to date. user_version records how many files
// have run, so each migration runs exactly once and a restart resumes safely.
func migrate(ctx context.Context, db *dbx.DB) error {
	files, err := loadMigrations()
	if err != nil {
		return err
	}
	builder := db.WithContext(ctx) // a cancelled caller stops its queries
	var version int
	if err := builder.NewQuery(`PRAGMA user_version`).Row(&version); err != nil {
		return fmt.Errorf("store: read version: %w", err)
	}
	if version > len(files) {
		return fmt.Errorf("store: database version %d is newer than %d migrations", version, len(files))
	}
	for i := version; i < len(files); i++ {
		// One transaction per file: a failure leaves neither half-applied
		// tables nor a bumped version behind.
		tx, err := builder.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
		for _, stmt := range splitStatements(files[i].script) {
			if _, err := tx.NewQuery(stmt).Execute(); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("store: %s: %w", files[i].name, err)
			}
		}
		// SQLite will not bind a value into PRAGMA, so the version is the
		// only bit of SQL still formatted from a Go value — and it is an int.
		if _, err := tx.NewQuery(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)).Execute(); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: %s: set version: %w", files[i].name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: %s: commit: %w", files[i].name, err)
		}
	}
	return nil
}

// splitStatements splits a migration file into statements. A ";" only counts
// as a separator outside -- comments and quoted strings, so a SQL file can
// freely explain itself in comments (which now contain semicolons of their
// own) without the loader mistaking prose for SQL.
func splitStatements(script string) []string {
	var out []string
	start := 0
	inString := false
	for i := 0; i < len(script); {
		switch {
		case inString:
			// SQL escapes a quote inside a string by doubling it.
			if script[i] == '\'' {
				if i+1 < len(script) && script[i+1] == '\'' {
					i += 2
					continue
				}
				inString = false
			}
			i++
		case script[i] == '\'':
			inString = true
			i++
		case script[i] == '-' && i+1 < len(script) && script[i+1] == '-':
			for i < len(script) && script[i] != '\n' { // skip to the line end
				i++
			}
		case script[i] == ';':
			if stmt := strings.TrimSpace(script[start:i]); stmt != "" {
				out = append(out, stmt)
			}
			i++
			start = i
		default:
			i++
		}
	}
	if stmt := strings.TrimSpace(script[start:]); stmt != "" {
		out = append(out, stmt)
	}
	return out
}
