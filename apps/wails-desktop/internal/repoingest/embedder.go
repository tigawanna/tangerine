package repoingest

import (
	"context"
	"errors"
)

// Embedder turns a repo document into a vector of store.EmbeddingDims floats.
// The real one (EmbeddingGemma or similar) is a separate service still to
// be written; pass it to NewRepoIngestService in place of StubEmbedder.
type Embedder interface {
	// Model names the model; embeddings are stored per model, so changing
	// it re-embeds everything without touching the repos table.
	Model() string
	Embed(ctx context.Context, text string) ([]float32, error)
}

// ErrEmbedderNotReady, from Embed, skips the repo without failing the job.
// Service.EmbedMissing queues those repos again once an embedder is ready.
var ErrEmbedderNotReady = errors.New("repoingest: embedder not ready")

// StubEmbedder is the placeholder: it embeds nothing.
type StubEmbedder struct{}

// Model implements Embedder.
func (StubEmbedder) Model() string { return "stub" }

// Embed implements Embedder.
func (StubEmbedder) Embed(context.Context, string) ([]float32, error) {
	return nil, ErrEmbedderNotReady
}
