package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store/storegen"
)

// EmbeddingDims is the width of every vector in repo_embeddings: the first
// 256 of EmbeddingGemma's 768 numbers, re-normalized (shared search spec,
// repoingest/search_settings.go). The column's declared type still says
// F32_BLOB(768); SQLite only reads a declared type for its affinity (BLOB),
// so vectors of any width fit and no migration is needed. The width is part
// of the model key, so vectors of another width are never compared.
const EmbeddingDims = 256

// Document is the text embedded for a repo, and its hash. Prefix is the
// model's document head ("title: <full name> | text: ") and Body the rest;
// the embedder chunks Body and puts Prefix in front of every chunk, so each
// chunk names its repo. Text is Prefix+Body, unchunked: what Hash covers.
type Document struct {
	RepoID int64
	Prefix string
	Body   string
	Text   string
	Hash   string
}

// Document builds repo id's embedding text: the model's document-side task
// prompt (the query side lives in internal/embeddings), then description,
// language, topics and README. The repo full name is the document title, which
// the model weights heavily. The hash changes whenever the text does.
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

	// A strings.Builder appends without copying the whole string each time.
	var b strings.Builder
	prefix := "title: " + row.FullName + " | text: "
	if row.Description.String != "" {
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
	body := strings.TrimLeft(b.String(), "\n") // no description: start at the next part
	text := prefix + body
	sum := sha256.Sum256([]byte(text))
	return Document{RepoID: id, Prefix: prefix, Body: body, Text: text, Hash: hex.EncodeToString(sum[:])}, nil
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

// SaveRepoEmbeddings replaces every chunk of id's document embedding for
// model in one transaction. All chunks carry hash, the whole document's, so
// EmbeddingHash (chunk 0) only reports the text current once every chunk was
// written; a failure halfway rolls back instead of leaving a half document.
func (s *Store) SaveRepoEmbeddings(ctx context.Context, id int64, model, hash string, vectors [][]float32) error {
	if len(vectors) == 0 {
		return errors.New("store: no embedding chunks")
	}
	for i, vector := range vectors {
		if len(vector) != EmbeddingDims {
			return fmt.Errorf("store: embedding chunk %d has %d dims, want %d", i, len(vector), EmbeddingDims)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	q := s.q.WithTx(tx)
	if err := q.DeleteRepoEmbeddings(ctx, storegen.DeleteRepoEmbeddingsParams{RepoID: id, Model: model}); err != nil {
		return err
	}
	for chunk, vector := range vectors {
		if err := q.SaveEmbedding(ctx, storegen.SaveEmbeddingParams{
			RepoID:      id,
			Model:       model,
			Chunk:       int64(chunk),
			ContentHash: hash,
			VecF32:      vectorJSON(vector),
			EmbeddedAt:  now(),
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReposWithoutEmbedding lists the repos with no chunk-0 embedding by model.
func (s *Store) ReposWithoutEmbedding(ctx context.Context, model string) ([]int64, error) {
	return s.q.ReposWithoutEmbedding(ctx, model)
}

// MaxEmbeddingPageSize caps every embeddings listing: 50 rows fit a screen
// and keep a page (with vectors) a few hundred kilobytes.
const MaxEmbeddingPageSize = 50

// EmbeddingModelSummary is one model's stored vector count.
type EmbeddingModelSummary struct {
	Model string `json:"model"`
	Rows  int64  `json:"rows"`
}

// EmbeddingRow is one stored vector, with its repo.
type EmbeddingRow struct {
	RepoID       int64
	RepoFullName string
	Model        string
	Chunk        int
	ContentHash  string
	EmbeddedAt   string
	Dimensions   int
	Vector       []float32
}

// EmbeddingPage is one page of stored vectors plus the filtered total.
type EmbeddingPage struct {
	Rows   []EmbeddingRow
	Total  int64
	Limit  int
	Offset int
}

// EmbeddingModelSummaries counts stored vectors per model.
func (s *Store) EmbeddingModelSummaries(ctx context.Context) ([]EmbeddingModelSummary, error) {
	rows, err := s.q.EmbeddingModelSummaries(ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]EmbeddingModelSummary, len(rows))
	for i, row := range rows {
		summaries[i] = EmbeddingModelSummary{Model: row.Model, Rows: row.EmbeddingCount}
	}
	return summaries, nil
}

// EmbeddingRows lists stored vectors, newest first. model "" means every
// model; includeVector keeps the float32 values (dropped otherwise).
func (s *Store) EmbeddingRows(ctx context.Context, model string, includeVector bool, limit, offset int) (EmbeddingPage, error) {
	if limit <= 0 || limit > MaxEmbeddingPageSize {
		limit = MaxEmbeddingPageSize
	}
	if offset < 0 {
		offset = 0
	}
	total, err := s.q.CountEmbeddingRows(ctx, storegen.CountEmbeddingRowsParams{Column1: model, Model: model})
	if err != nil {
		return EmbeddingPage{}, err
	}
	rows, err := s.q.ListEmbeddingRows(ctx, storegen.ListEmbeddingRowsParams{
		Column1: model,
		Model:   model,
		Limit:   int64(limit),
		Offset:  int64(offset),
	})
	if err != nil {
		return EmbeddingPage{}, err
	}
	page := EmbeddingPage{Rows: make([]EmbeddingRow, len(rows)), Total: total, Limit: limit, Offset: offset}
	for i, row := range rows {
		embedding := EmbeddingRow{
			RepoID:       row.RepoID,
			RepoFullName: row.FullName,
			Model:        row.Model,
			Chunk:        int(row.Chunk),
			ContentHash:  row.ContentHash,
			EmbeddedAt:   row.EmbeddedAt,
		}
		// sqlc cannot know length()'s type or the F32_BLOB's, so both come
		// back as nullable/interface values and are decoded here.
		if row.EmbeddingBytes.Valid {
			embedding.Dimensions = int(row.EmbeddingBytes.Int64) / 4
		}
		if includeVector {
			blob, ok := row.Embedding.([]byte)
			if !ok {
				return EmbeddingPage{}, fmt.Errorf("store: embedding %d/%s is %T, want []byte", row.RepoID, row.Model, row.Embedding)
			}
			embedding.Vector = decodeFloat32Vector(blob)
		}
		page.Rows[i] = embedding
	}
	return page, nil
}

// DeleteEmbeddingModel purges one model's vectors and returns how many rows
// went away. Repos are untouched, so the model can re-embed them later.
func (s *Store) DeleteEmbeddingModel(ctx context.Context, model string) (int64, error) {
	return s.q.DeleteEmbeddingModelRows(ctx, model)
}

// MaxRelatedRepos caps a related list: enough to browse, small enough to stay
// a scan of one vector column.
const MaxRelatedRepos = 24

// RelatedRepo is one repo and how close it sits to the repo being viewed.
type RelatedRepo struct {
	Repo       ListedRepo `json:"repo"`
	Similarity float64    `json:"similarity"`
}

// RelatedRepos returns viewer's starred repos nearest to id by cosine
// similarity: id's first chunk against every candidate chunk, best one per
// repo. It is empty when id has no embedding yet, which is the normal state
// before the embed job runs.
func (s *Store) RelatedRepos(ctx context.Context, viewer string, id int64, model string, limit int) ([]RelatedRepo, error) {
	if limit <= 0 {
		limit = 8
	}
	if limit > MaxRelatedRepos {
		limit = MaxRelatedRepos
	}
	rows, err := s.q.RelatedRepos(ctx, storegen.RelatedReposParams{
		RepoID:     id,
		Model:      model,
		Viewer:     viewer,
		MaxResults: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]RelatedRepo, 0, len(rows))
	for _, row := range rows {
		// sqlc cannot know vec_distance_cosine's return type, so the driver's
		// REAL comes back as any. Skip rather than guess if it ever changes.
		distance, ok := row.Distance.(float64)
		if !ok {
			continue
		}
		out = append(out, RelatedRepo{
			Repo: listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl, row.Language,
				row.Topics, row.Stars, row.Forks, row.Private, row.Fork, row.Archived,
				row.PushedAt, row.StarredAt, row.HasReadme, false, false),
			// Distance 0 is identical, 2 opposite: report similarity in [0, 1].
			Similarity: math.Max(0, math.Min(1, 1-distance)),
		})
	}
	return out, nil
}

// MaxSearchRepos caps one semantic search: the palette shows a short ranked
// list, not the whole library.
const MaxSearchRepos = 50

// How a SearchedRepo was found: by meaning (embedding cosine) or by text (the
// FTS5 fallback). The UI shows a match percentage only for semantic hits.
const (
	SearchMatchSemantic = "semantic"
	SearchMatchText     = "text"
)

// SearchedRepo is one search hit: the repo, how close it sits to the query (1
// is identical, 0 is unrelated; only meaningful for semantic hits) and which
// half of search found it. Repo.StarredAt is set when the viewer starred it,
// which is also how the UI tells owned from starred.
type SearchedRepo struct {
	Repo       ListedRepo `json:"repo"`
	Similarity float64    `json:"similarity"`
	Match      string     `json:"match"`
}

// SearchRepos returns viewer's repos nearest to queryVector by cosine
// similarity, ranked by each repo's best-matching document chunk. rel ""
// searches owned and starred repos; Owner or Star narrows it. An empty vector
// list means "nothing can match yet" and comes back empty rather than
// erroring, because that is the normal state before the first embed job runs.
func (s *Store) SearchRepos(ctx context.Context, viewer, model string, rel Relation, queryVector []float32, limit int) ([]SearchedRepo, error) {
	if len(queryVector) != EmbeddingDims {
		return nil, fmt.Errorf("store: query vector has %d dims, want %d", len(queryVector), EmbeddingDims)
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > MaxSearchRepos {
		limit = MaxSearchRepos
	}
	rows, err := s.q.SearchRepos(ctx, storegen.SearchReposParams{
		Viewer:      viewer,
		QueryVector: vectorBlob(queryVector),
		Model:       model,
		Relation:    string(rel),
		MaxResults:  int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]SearchedRepo, 0, len(rows))
	for _, row := range rows {
		// sqlc cannot know vec_distance_cosine's return type, so the driver's
		// REAL comes back as any. Skip rather than guess if it ever changes.
		distance, ok := row.Distance.(float64)
		if !ok {
			continue
		}
		out = append(out, SearchedRepo{
			Repo: listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl, row.Language,
				row.Topics, row.Stars, row.Forks, row.Private, row.Fork, row.Archived,
				row.PushedAt, row.StarredAt, row.HasReadme, false, false),
			// Distance 0 is identical, 2 opposite: report similarity in [0, 1].
			Similarity: math.Max(0, math.Min(1, 1-distance)),
			Match:      SearchMatchSemantic,
		})
	}
	return out, nil
}

// decodeFloat32Vector reads ext/vec's little-endian float32 blob.
func decodeFloat32Vector(blob []byte) []float32 {
	vector := make([]float32, len(blob)/4)
	for i := range vector {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
	}
	return vector
}

// vectorBlob writes a float32 vector as ext/vec's little-endian blob, the
// format the embedding column holds: the inverse of decodeFloat32Vector.
// Passing it as-is skips parsing a few KB of JSON on every search.
func vectorBlob(v []float32) []byte {
	blob := make([]byte, len(v)*4)
	for i, f := range v {
		binary.LittleEndian.PutUint32(blob[i*4:], math.Float32bits(f))
	}
	return blob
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
