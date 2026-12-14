// Package store is Tangerine's main database: a local SQLite file
// (github.com/liustack/sqlite, pure Go, vectors via its ext/vec extension)
// holding the viewer's repositories and their embeddings.
//
// Schema (see migrations/), sized for ~10k repos per viewer:
//
//	repos           one row per GitHub repo (keyed by GitHub's id): facts
//	                about the repo, its README, and what ingest last saw.
//	repo_links      who has what: (viewer, repo, 'owner' | 'star'). A repo
//	                you own and starred is one repos row with two links.
//	repo_embeddings vectors, apart from the rows: (repo, model, chunk).
//	                Re-embedding with another model, or chunking READMEs,
//	                never rewrites repos; upserting repos never touches
//	                vectors.
//	ingest_progress per (viewer, relation): the crawl's run and page, so a
//	                crawl resumes after a restart and prunes only once done.
//
// SQL lives in migrations/ and queries/; sqlc generates the typed Go in
// storegen/. The store only adds the domain logic around those queries.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"github.com/liustack/sqlite"
	"github.com/liustack/sqlite/ext/vec"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store/storegen"
)

// EmbeddingDims is the width of repo_embeddings.embedding: EmbeddingGemma's
// 768, as in apps/deno-desktop. Another width needs a migration.
const EmbeddingDims = 768

// Store wraps the database and its generated queries.
type Store struct {
	db *sql.DB
	q  *storegen.Queries
}

// Open opens (creating if needed) the database at path and migrates it.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	sqlDB, err := sqlite.Open(path, vec.Option())
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	// One writer: keeps the worker's goroutines from tripping over each
	// other's transactions. Reads are fast enough at this size.
	sqlDB.SetMaxOpenConns(1)
	// Migrate on the raw pool: goose only needs database/sql, so the same
	// runner works for the store and the worker's queue database.
	if err := migrate(ctx, sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return &Store{db: sqlDB, q: storegen.New(sqlDB)}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB is the raw handle, for anything this package does not wrap yet.
func (s *Store) DB() *sql.DB { return s.db }
