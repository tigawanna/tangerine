// Package store is Tangerine's main database: a local Turso file
// (turso.tech/database/tursogo, pure Go, vectors built in) holding the
// viewer's repositories and their embeddings.
//
// Schema (see migrations below), sized for ~10k repos per viewer:
//
//	repos           one row per GitHub repo (keyed by GitHub's id): facts
//	                about the repo, its README, and what the sync last saw.
//	repo_links      who has what: (viewer, repo, 'owner' | 'star'). A repo
//	                you own and starred is one repos row with two links.
//	repo_embeddings vectors, apart from the rows: (repo, model, chunk).
//	                Re-embedding with another model, or chunking READMEs,
//	                never rewrites repos; upserting repos never touches
//	                vectors.
//	sync_state      per (viewer, relation): the crawl's run and page, so a
//	                crawl resumes after a restart and prunes only once done.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "turso.tech/database/tursogo" // registers the "turso" driver
)

// EmbeddingDims is the width of repo_embeddings.embedding: EmbeddingGemma's
// 768, as in apps/deno-desktop. Another width needs a migration.
const EmbeddingDims = 768

// Store wraps the database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path and migrates it.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	db, err := sql.Open("turso", path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	// One writer: keeps the worker's goroutines from tripping over each
	// other's transactions. Reads are fast enough at this size.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB is the handle, for queries this package does not wrap yet (search).
func (s *Store) DB() *sql.DB { return s.db }

// migrations run in order; user_version records how many ran.
var migrations = []string{
	`CREATE TABLE repos (
		id            INTEGER PRIMARY KEY, -- GitHub repo id
		node_id       TEXT NOT NULL,
		full_name     TEXT NOT NULL,
		owner         TEXT NOT NULL,
		name          TEXT NOT NULL,
		description   TEXT,
		html_url      TEXT NOT NULL,
		homepage      TEXT,
		language      TEXT,
		topics        TEXT NOT NULL DEFAULT '[]', -- JSON array
		stars         INTEGER NOT NULL DEFAULT 0,
		forks         INTEGER NOT NULL DEFAULT 0,
		private       INTEGER NOT NULL DEFAULT 0,
		fork          INTEGER NOT NULL DEFAULT 0,
		archived      INTEGER NOT NULL DEFAULT 0,
		default_branch TEXT NOT NULL DEFAULT '',
		license       TEXT,
		created_at    TEXT NOT NULL,
		updated_at    TEXT NOT NULL,
		pushed_at     TEXT,
		readme        TEXT,
		readme_etag   TEXT,
		-- pushed_at when the README was last fetched (differs: fetch again)
		enriched_pushed_at TEXT,
		enriched_at   TEXT,
		synced_at     TEXT NOT NULL
	);
	CREATE INDEX repos_full_name ON repos(full_name);

	CREATE TABLE repo_links (
		viewer     TEXT NOT NULL, -- Tangerine user id (apps/api)
		repo_id    INTEGER NOT NULL,
		relation   TEXT NOT NULL CHECK (relation IN ('owner', 'star')),
		starred_at TEXT,
		run_id     TEXT NOT NULL, -- last crawl that saw it
		PRIMARY KEY (viewer, repo_id, relation)
	);
	CREATE INDEX repo_links_run ON repo_links(viewer, relation, run_id);
	CREATE INDEX repo_links_repo ON repo_links(repo_id);

	CREATE TABLE repo_embeddings (
		repo_id      INTEGER NOT NULL,
		model        TEXT NOT NULL,
		chunk        INTEGER NOT NULL DEFAULT 0, -- 0: the whole repo document
		content_hash TEXT NOT NULL,              -- of the text embedded
		embedding    F32_BLOB(768) NOT NULL,
		embedded_at  TEXT NOT NULL,
		PRIMARY KEY (repo_id, model, chunk)
	);

	CREATE TABLE sync_state (
		viewer      TEXT NOT NULL,
		relation    TEXT NOT NULL,
		run_id      TEXT NOT NULL,
		page        INTEGER NOT NULL DEFAULT 0, -- last page stored
		seen        INTEGER NOT NULL DEFAULT 0,
		started_at  TEXT NOT NULL,
		finished_at TEXT,
		error       TEXT,
		PRIMARY KEY (viewer, relation)
	);`,
}

func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("store: read version: %w", err)
	}
	for i := version; i < len(migrations); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
		for _, stmt := range splitStatements(migrations[i]) {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("store: migration %d: %w", i+1, err)
			}
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: migration %d: %w", i+1, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: migration %d: %w", i+1, err)
		}
	}
	return nil
}

// splitStatements splits a migration on ";" at line ends (no semicolons
// inside the statements above).
func splitStatements(script string) []string {
	var out []string
	start := 0
	for i := 0; i < len(script); i++ {
		if script[i] != ';' {
			continue
		}
		if stmt := strings.TrimSpace(script[start:i]); stmt != "" {
			out = append(out, stmt)
		}
		start = i + 1
	}
	if stmt := strings.TrimSpace(script[start:]); stmt != "" {
		out = append(out, stmt)
	}
	return out
}
