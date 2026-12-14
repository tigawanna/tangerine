package repoingest

import (
	"context"
	"crypto/sha256"
	"errors"
	"math"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
)

// Embedder turns a repo document into a vector of store.EmbeddingDims floats.
// The real one (EmbeddingGemma or similar) is a separate service still to
// be written; pass it to NewRepoIngestService in place of StubEmbedder.
type Embedder interface {
	// Model names the model; embeddings are stored per model, so changing
	// it re-embeds everything without touching the repos table.
	Model() string
	Embed(ctx context.Context, text string) ([]float32, error)
	// EmbedQuery embeds search text. Models trained asymmetrically (a query
	// prompt, a document prompt) apply the query side here; plain models
	// simply embed the text.
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

// ErrEmbedderNotReady, from Embed, skips the repo without failing the job.
// Service.EmbedMissing queues those repos again once an embedder is ready.
var ErrEmbedderNotReady = errors.New("repoingest: embedder not ready")

// StubEmbedder is the placeholder until the real model lands: it derives a
// deterministic unit vector from the text instead of embedding nothing, so
// the whole pipeline (hash -> skip unchanged, store -> vector search) runs in
// tests and dev. Swap it for the real Embedder when that service exists.
type StubEmbedder struct{}

// Model implements Embedder. Embeddings are stored per model, so the real
// embedder's name re-embeds everything without touching the stub's vectors.
func (StubEmbedder) Model() string { return "stub" }

// Embed implements Embedder: hash the text, spread it over the dimensions,
// then normalize to length 1 so cosine distance is meaningful.
func (StubEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	sum := sha256.Sum256([]byte(text))
	vector := make([]float32, store.EmbeddingDims)
	var norm float64
	for i := range vector {
		// A hash byte is 0..255; map it to [-1, 1).
		vector[i] = float32(sum[i%len(sum)])/128 - 1
		norm += float64(vector[i]) * float64(vector[i])
	}
	if norm == 0 {
		return nil, errors.New("repoingest: stub embedder produced a zero vector")
	}
	norm = math.Sqrt(norm)
	for i := range vector {
		vector[i] = float32(float64(vector[i]) / norm)
	}
	return vector, nil
}

// EmbedQuery implements Embedder: the stub has no asymmetric prompts, so a
// query is hashed exactly like a document.
func (e StubEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	return e.Embed(ctx, text)
}
