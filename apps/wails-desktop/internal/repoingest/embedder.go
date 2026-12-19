package repoingest

import (
	"context"
	"crypto/sha256"
	"errors"
	"math"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
)

// Pacer is what the embed job needs from embeddings.Pacer: wait out the rest
// before an embed, report how long it took after. An interface, so tests can
// run without one; Go interfaces are implicit, so *embeddings.Pacer
// satisfies it without saying so.
type Pacer interface {
	// Wait returns embeddings.ErrEmbeddingOff while the user has embedding
	// switched off; the job drops its work then (see handleRepoEmbedding).
	Wait(ctx context.Context) error
	Done(busy time.Duration)
	// Active reports whether background embedding may run at all.
	Active() bool
}

// Embedder turns a repo document into vectors of store.EmbeddingDims floats,
// one per chunk the model can hold. The real one (EmbeddingGemma or similar)
// lives in internal/embeddings; pass it to NewRepoIngestService in place of
// StubEmbedder.
type Embedder interface {
	// Model names the model; embeddings are stored per model, so changing
	// it re-embeds everything without touching the repos table.
	Model() string
	Embed(ctx context.Context, text string) ([]float32, error)
	// EmbedQuery embeds search text. Models trained asymmetrically (a query
	// prompt, a document prompt) apply the query side here; plain models
	// simply embed the text.
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
	// ChunkDocument splits body into the pieces this model can embed, in
	// order, each with prefix (the "title: … | text: " head) in front, so
	// every chunk names its repo. A model with a token limit returns several
	// so a long README is indexed past its first window; one without returns
	// prefix+body as is.
	ChunkDocument(ctx context.Context, prefix, body string) []string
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

// ChunkDocument implements Embedder: the stub has no token limit, so the
// whole document is one chunk.
func (StubEmbedder) ChunkDocument(_ context.Context, prefix, body string) []string {
	return []string{prefix + body}
}
