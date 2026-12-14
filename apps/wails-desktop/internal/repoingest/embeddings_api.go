package repoingest

import (
	"context"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
)

// EmbeddingRowFilter selects stored vectors for ListEmbeddings.
type EmbeddingRowFilter struct {
	// Model limits the rows to one embedding model; empty means every model.
	Model string `json:"model"`
	// IncludeVectors carries the float32 values back, for inspecting or
	// copying one; off by default because a page of 768-d vectors is ~150 KB.
	IncludeVectors bool `json:"includeVectors"`
	// Limit is capped at store.MaxEmbeddingPageSize (50) by the store.
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// EmbeddingRow is one stored vector as the WebView sees it.
type EmbeddingRow struct {
	RepoID       int64     `json:"repoId"`
	RepoFullName string    `json:"repoFullName"`
	Model        string    `json:"model"`
	Chunk        int       `json:"chunk"`
	ContentHash  string    `json:"contentHash"`
	EmbeddedAt   string    `json:"embeddedAt"`
	Dimensions   int       `json:"dimensions"`
	Vector       []float32 `json:"vector,omitempty"`
}

// EmbeddingRowPage is one page of stored vectors.
type EmbeddingRowPage struct {
	Rows   []EmbeddingRow `json:"rows"`
	Total  int64          `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}

// EmbeddingModels counts stored vectors per model, for the filter and the
// storage view.
func (s *RepoIngestService) EmbeddingModels() ([]store.EmbeddingModelSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := s.db.Load()
	if db == nil {
		return nil, errNoStore
	}
	return db.EmbeddingModelSummaries(ctx)
}

// ListEmbeddings returns one page (max 50) of stored vectors, optionally
// filtered by model and optionally with the vector values.
func (s *RepoIngestService) ListEmbeddings(filter EmbeddingRowFilter) (EmbeddingRowPage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := s.db.Load()
	if db == nil {
		return EmbeddingRowPage{}, errNoStore
	}
	page, err := db.EmbeddingRows(ctx, filter.Model, filter.IncludeVectors, filter.Limit, filter.Offset)
	if err != nil {
		return EmbeddingRowPage{}, err
	}
	rows := make([]EmbeddingRow, len(page.Rows))
	for i, row := range page.Rows {
		rows[i] = EmbeddingRow{
			RepoID:       row.RepoID,
			RepoFullName: row.RepoFullName,
			Model:        row.Model,
			Chunk:        row.Chunk,
			ContentHash:  row.ContentHash,
			EmbeddedAt:   row.EmbeddedAt,
			Dimensions:   row.Dimensions,
			Vector:       row.Vector,
		}
	}
	return EmbeddingRowPage{Rows: rows, Total: page.Total, Limit: page.Limit, Offset: page.Offset}, nil
}

// PurgeEmbeddings deletes every stored vector of one model and reports how
// many rows went away. Repos and links stay; the model can re-embed them.
func (s *RepoIngestService) PurgeEmbeddings(model string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := s.db.Load()
	if db == nil {
		return 0, errNoStore
	}
	return db.DeleteEmbeddingModel(ctx, model)
}
