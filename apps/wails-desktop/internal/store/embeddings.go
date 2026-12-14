package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store/storegen"
)

// EmbeddingDims is the width of repo_embeddings.embedding: EmbeddingGemma's
// 768, as in apps/deno-desktop. Another width needs a migration.
const EmbeddingDims = 768

// Document is the text embedded for a repo, and its hash.
type Document struct {
	RepoID int64
	Text   string
	Hash   string
}

// Document builds repo id's embedding text: name, description, language,
// topics and README. The hash changes whenever the text does.
func (s *Store) Document(ctx context.Context, id int64) (Document, error) {
	row, err := s.q.RepoDocument(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNoRepo
	}
	if err != nil {
		return Document{}, err
	}
	var topics []string
	_ = json.Unmarshal([]byte(row.Topics), &topics)

	var b strings.Builder
	
	b.WriteString(row.FullName)
	if row.Description.String != "" {
		b.WriteString("\n")
		b.WriteString(row.Description.String)
	}
	if row.Language.String != "" {
		b.WriteString("\nLanguage: ")
		b.WriteString(row.Language.String)
	}
	if len(topics) > 0 {
		b.WriteString("\nTopics: ")
		b.WriteString(strings.Join(topics, ", "))
	}
	if row.Readme.String != "" {
		b.WriteString("\n\n")
		b.WriteString(row.Readme.String)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return Document{RepoID: id, Text: b.String(), Hash: hex.EncodeToString(sum[:])}, nil
}

// EmbeddingHash is the content hash of repo id's chunk-0 embedding by model
// ("" when there is none).
func (s *Store) EmbeddingHash(ctx context.Context, id int64, model string) (string, error) {
	hash, err := s.q.EmbeddingHash(ctx, storegen.EmbeddingHashParams{RepoID: id, Model: model})
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}

// SaveEmbedding stores a vector of EmbeddingDims floats.
func (s *Store) SaveEmbedding(ctx context.Context, id int64, model string, chunk int, hash string, vector []float32) error {
	if len(vector) != EmbeddingDims {
		return fmt.Errorf("store: embedding has %d dims, want %d", len(vector), EmbeddingDims)
	}
	// vec_f32() comes from liustack's ext/vec: sqlc types its argument as
	// interface{}, so the vector goes in as the JSON array string it parses.
	return s.q.SaveEmbedding(ctx, storegen.SaveEmbeddingParams{
		RepoID:      id,
		Model:       model,
		Chunk:       int64(chunk),
		ContentHash: hash,
		VecF32:      vectorJSON(vector),
		EmbeddedAt:  now(),
	})
}

// ReposWithoutEmbedding lists the repos with no chunk-0 embedding by model.
func (s *Store) ReposWithoutEmbedding(ctx context.Context, model string) ([]int64, error) {
	return s.q.ReposWithoutEmbedding(ctx, model)
}

// vectorJSON writes a float32 vector as the JSON array ext/vec parses.
func vectorJSON(v []float32) string {
	var b strings.Builder
	b.Grow(len(v) * 10)
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}
