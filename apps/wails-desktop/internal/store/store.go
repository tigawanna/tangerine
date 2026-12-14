// Package store is Tangerine's main database: a local Turso file
// (turso.tech/database/tursogo, pure Go, vectors built in) holding the
// viewer's repositories and their embeddings.
//
// Schema (see migrations/0001_init.sql), sized for ~10k repos per viewer:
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
//
// Queries use dbx (github.com/pocketbase/dbx), the same builder as the desktop
// app in Crafted: it binds values as parameters and reads like SQL clauses
// chained in Go, instead of a pile of "?" and positional arguments.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pocketbase/dbx"
	_ "turso.tech/database/tursogo" // registers the "turso" driver
)

// EmbeddingDims is the width of repo_embeddings.embedding: EmbeddingGemma's
// 768, as in apps/deno-desktop. Another width needs a migration.
const EmbeddingDims = 768

// Store wraps the database.
type Store struct {
	db *dbx.DB
}

// Open opens (creating if needed) the database at path and migrates it.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	sqlDB, err := sql.Open("turso", path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	// One writer: keeps the worker's goroutines from tripping over each
	// other's transactions. Reads are fast enough at this size.
	sqlDB.SetMaxOpenConns(1)
	// dbx wraps the same pool (no second connection). "sqlite" picks its
	// SQLite dialect; Turso speaks SQLite, but dbx doesn't know the driver
	// name "turso".
	db := dbx.NewFromDB(sqlDB, "sqlite")
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB is the raw handle, for anything this package does not wrap yet.
func (s *Store) DB() *sql.DB { return s.db.DB() }

// builder returns the query builder bound to ctx, so a cancelled caller stops
// its queries. Lowercase on purpose: Wails only binds exported methods.
func (s *Store) builder(ctx context.Context) *dbx.DB {
	return s.db.WithContext(ctx)
}
