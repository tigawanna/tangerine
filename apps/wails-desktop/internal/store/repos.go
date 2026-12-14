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
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store/storegen"
)

// Relation is how a viewer is linked to a repo.
type Relation string

const (
	Owner Relation = "owner"
	Star  Relation = "star"
)

// Listed is one repo from a list page, with when it was starred (stars only).
type Listed struct {
	Repo      github.Repo
	StarredAt *time.Time
}

// StartIngestRun begins (or restarts) a crawl of viewer's relation as runID.
func (s *Store) StartIngestRun(ctx context.Context, viewer string, rel Relation, runID string) error {
	return s.q.StartIngestRun(ctx, storegen.StartIngestRunParams{
		Viewer:    viewer,
		Relation:  string(rel),
		RunID:     runID,
		StartedAt: now(),
	})
}

// CurrentIngestRun is the crawl in progress for viewer's relation ("" if none).
func (s *Store) CurrentIngestRun(ctx context.Context, viewer string, rel Relation) (string, error) {
	row, err := s.q.CurrentIngestRun(ctx, storegen.CurrentIngestRunParams{
		Viewer:   viewer,
		Relation: string(rel),
	})
	if errors.Is(err, sql.ErrNoRows) || row.FinishedAt.Valid {
		return "", nil
	}
	return row.RunID, err
}

// SaveIngestPage stores one list page of runID in a transaction: upserts the repos
// and links, and records the page. It returns the ids whose README should be
// (re)fetched: never fetched, or pushed to since.
func (s *Store) SaveIngestPage(ctx context.Context, viewer string, rel Relation, runID string, page int, items []Listed) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// WithTx returns the same generated methods bound to the transaction, so
	// every statement below commits (or rolls back) together.
	q := s.q.WithTx(tx)
	stale, err := saveListed(ctx, q, now(), viewer, rel, runID, items)
	if err != nil {
		return nil, err
	}
	if err := q.UpdateIngestPage(ctx, storegen.UpdateIngestPageParams{
		Page:     int64(page),
		Seen:     int64(len(items)),
		Viewer:   viewer,
		Relation: string(rel),
		RunID:    runID,
	}); err != nil {
		return nil, err
	}
	return stale, tx.Commit()
}

// SaveLatestRepos upserts a page of a "latest" refresh. Unlike SaveIngestPage
// it never touches ingest_progress and never prunes: a partial refresh must
// not delete links it did not see. refreshID groups the jobs of one refresh.
func (s *Store) SaveLatestRepos(ctx context.Context, viewer string, rel Relation, refreshID string, items []Listed) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	stale, err := saveListed(ctx, s.q.WithTx(tx), now(), viewer, rel, refreshID, items)
	if err != nil {
		return nil, err
	}
	return stale, tx.Commit()
}

// LastFinishedIngest is when viewer's relation last completed a full crawl
// (zero if none): data older than this can be trusted to be unchanged.
func (s *Store) LastFinishedIngest(ctx context.Context, viewer string, rel Relation) (time.Time, error) {
	finished, err := s.q.LastFinishedIngest(ctx, storegen.LastFinishedIngestParams{
		Viewer:   viewer,
		Relation: string(rel),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	if !finished.Valid {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, finished.String)
}

// saveListed upserts one page's repos and links inside q and returns the ids
// whose README should be (re)fetched: never fetched, or pushed to since.
func saveListed(ctx context.Context, q *storegen.Queries, syncedAt, viewer string, rel Relation, runID string, items []Listed) ([]int64, error) {
	var stale []int64
	for _, item := range items {
		r := item.Repo
		topics, err := json.Marshal(nonNil(r.Topics))
		if err != nil {
			return nil, err
		}
		var license sql.NullString
		if r.License != nil && r.License.SPDXID != "" && r.License.SPDXID != "NOASSERTION" {
			license = nullString(r.License.SPDXID)
		}
		pushedAt := timePtr(r.PushedAt)
		err = q.UpsertRepo(ctx, storegen.UpsertRepoParams{
			ID:            r.ID,
			NodeID:        r.NodeID,
			FullName:      r.FullName,
			Owner:         r.Owner.Login,
			Name:          r.Name,
			Description:   nullStringPtr(r.Description),
			HtmlUrl:       r.HTMLURL,
			Homepage:      nullStringPtr(r.Homepage),
			Language:      nullStringPtr(r.Language),
			Topics:        string(topics),
			Stars:         int64(r.StargazersCount),
			Forks:         int64(r.ForksCount),
			Private:       int64(boolInt(r.Private)),
			Fork:          int64(boolInt(r.Fork)),
			Archived:      int64(boolInt(r.Archived)),
			DefaultBranch: r.DefaultBranch,
			License:       license,
			CreatedAt:     formatTime(r.CreatedAt),
			UpdatedAt:     formatTime(r.UpdatedAt),
			PushedAt:      nullStringPtr(pushedAt),
			SyncedAt:      syncedAt,
		})
		if err != nil {
			return nil, fmt.Errorf("store: upsert %s: %w", r.FullName, err)
		}
		err = q.UpsertRepoLink(ctx, storegen.UpsertRepoLinkParams{
			Viewer:    viewer,
			RepoID:    r.ID,
			Relation:  string(rel),
			StarredAt: nullStringPtr(timePtr(item.StarredAt)),
			RunID:     runID,
		})
		if err != nil {
			return nil, fmt.Errorf("store: link %s: %w", r.FullName, err)
		}

		enrichState, err := q.RepoEnrichState(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		if !enrichState.EnrichedAt.Valid || pushedAt == nil || enrichState.EnrichedPushedAt.String != *pushedAt {
			stale = append(stale, r.ID)
		}
	}
	return stale, nil
}

// FinishIngestRun ends runID: drops the links it did not see (unstarred, deleted or
// transferred repos), then repos no one links to and their embeddings.
func (s *Store) FinishIngestRun(ctx context.Context, viewer string, rel Relation, runID string) (removed int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	q := s.q.WithTx(tx)
	res, err := q.DeleteStaleRepoLinks(ctx, storegen.DeleteStaleRepoLinksParams{
		Viewer:   viewer,
		Relation: string(rel),
		RunID:    runID,
	})
	if err != nil {
		return 0, err
	}
	removed, _ = res.RowsAffected()
	// Prune the repos no one links to any more, then their vectors.
	if err := q.DeleteUnlinkedRepoEmbeddings(ctx); err != nil {
		return 0, err
	}
	if err := q.DeleteUnlinkedRepos(ctx); err != nil {
		return 0, err
	}
	if err := q.FinishIngestProgress(ctx, storegen.FinishIngestProgressParams{
		FinishedAt: nullString(now()),
		Viewer:     viewer,
		Relation:   string(rel),
		RunID:      runID,
	}); err != nil {
		return 0, err
	}
	return removed, tx.Commit()
}

// FailIngestRun records why runID stopped. The run stays open so Start can resume
// it; nothing is pruned.
func (s *Store) FailIngestRun(ctx context.Context, viewer string, rel Relation, runID string, cause error) error {
	return s.q.FailIngestRun(ctx, storegen.FailIngestRunParams{
		Error:    nullString(cause.Error()),
		Viewer:   viewer,
		Relation: string(rel),
		RunID:    runID,
	})
}

// ResumeIngestPage is the next page to fetch for runID (last stored + 1).
func (s *Store) ResumeIngestPage(ctx context.Context, viewer string, rel Relation, runID string) (int, error) {
	page, err := s.q.ResumeIngestPage(ctx, storegen.ResumeIngestPageParams{
		Viewer:   viewer,
		Relation: string(rel),
		RunID:    runID,
	})
	return int(page) + 1, err
}

// EnrichTarget is what the README fetch needs about a repo.
type EnrichTarget struct {
	ID         int64
	FullName   string
	ReadmeETag string
	PushedAt   *string
}

// ErrNoRepo means the repo was pruned before its job ran.
var ErrNoRepo = errors.New("store: repo not found")

// EnrichTarget loads repo id for a README fetch.
func (s *Store) EnrichTarget(ctx context.Context, id int64) (EnrichTarget, error) {
	row, err := s.q.EnrichTarget(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return EnrichTarget{}, ErrNoRepo
	}
	t := EnrichTarget{ID: row.ID, FullName: row.FullName, ReadmeETag: row.ReadmeEtag.String}
	if row.PushedAt.Valid {
		t.PushedAt = &row.PushedAt.String
	}
	return t, err
}

// SaveReadme records a README fetch. When readme.NotModified the stored text
// stays; when readme.Missing it is cleared.
func (s *Store) SaveReadme(ctx context.Context, id int64, readme github.Readme, pushedAt *string) error {
	if readme.NotModified {
		return s.q.TouchReadme(ctx, storegen.TouchReadmeParams{
			EnrichedAt:       nullString(now()),
			EnrichedPushedAt: nullStringPtr(pushedAt),
			ID:               id,
		})
	}
	var text, etag sql.NullString
	if !readme.Missing {
		text, etag = nullString(readme.Text), nullString(readme.ETag)
	}
	return s.q.SaveReadme(ctx, storegen.SaveReadmeParams{
		Readme:           text,
		ReadmeEtag:       etag,
		EnrichedAt:       nullString(now()),
		EnrichedPushedAt: nullStringPtr(pushedAt),
		ID:               id,
	})
}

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
		b.WriteString("\n");b.WriteString(row.Description.String)
	}
	if row.Language.String != "" {
		b.WriteString("\nLanguage: ");b.WriteString(row.Language.String)
	}
	if len(topics) > 0 {
		b.WriteString("\nTopics: ");b.WriteString(strings.Join(topics, ", "))
	}
	if row.Readme.String != "" {
		b.WriteString("\n\n");b.WriteString(row.Readme.String)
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

// IngestRunState is one crawl's progress.
type IngestRunState struct {
	Relation   Relation `json:"relation"`
	RunID      string   `json:"runId"`
	Page       int      `json:"page"`
	Seen       int      `json:"seen"`
	StartedAt  string   `json:"startedAt"`
	FinishedAt *string  `json:"finishedAt"`
	Error      *string  `json:"error"`
}

// RepoCounts is how much of viewer's library is stored.
type RepoCounts struct {
	Owned    int `json:"owned"`
	Starred  int `json:"starred"`
	Repos    int `json:"repos"`
	Enriched int `json:"enriched"`
	Embedded int `json:"embedded"`
}

// IngestRuns returns viewer's crawl states.
func (s *Store) IngestRuns(ctx context.Context, viewer string) ([]IngestRunState, error) {
	rows, err := s.q.ListIngestRuns(ctx, viewer)
	if err != nil {
		return nil, err
	}
	out := make([]IngestRunState, 0, len(rows))
	for _, row := range rows {
		state := IngestRunState{
			Relation:  Relation(row.Relation),
			RunID:     row.RunID,
			Page:      int(row.Page),
			Seen:      int(row.Seen),
			StartedAt: row.StartedAt,
		}
		if row.FinishedAt.Valid {
			state.FinishedAt = &row.FinishedAt.String
		}
		if row.Error.Valid {
			state.Error = &row.Error.String
		}
		out = append(out, state)
	}
	return out, nil
}

// RepoCounts tallies viewer's library; embedded counts model's vectors.
func (s *Store) RepoCounts(ctx context.Context, viewer, model string) (RepoCounts, error) {
	row, err := s.q.RepoCounts(ctx, storegen.RepoCountsParams{ViewerID: viewer, EmbeddingModel: model})
	return RepoCounts{
		Owned:    int(row.Owned),
		Starred:  int(row.Starred),
		Repos:    int(row.Repos),
		Enriched: int(row.Enriched),
		Embedded: int(row.Embedded),
	}, err
}

// ListedRepo is one stored repo for the WebView's owned/starred lists.
type ListedRepo struct {
	ID          int64    `json:"id"`
	FullName    string   `json:"fullName"`
	Description *string  `json:"description"`
	HTMLURL     string   `json:"htmlUrl"`
	Language    *string  `json:"language"`
	Topics      []string `json:"topics"`
	Stars       int      `json:"stars"`
	Forks       int      `json:"forks"`
	Private     bool     `json:"private"`
	Fork        bool     `json:"fork"`
	Archived    bool     `json:"archived"`
	PushedAt    *string  `json:"pushedAt"`
	StarredAt   *string  `json:"starredAt"`
	HasReadme   bool     `json:"hasReadme"`
}

// ListRepos returns viewer's repos linked by rel, newest first. It reads only
// the local store: no GitHub request, so the WebView can page through the
// library freely. limit is capped at 500.
func (s *Store) ListRepos(ctx context.Context, viewer string, rel Relation, limit, offset int) ([]ListedRepo, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	// The relation picks one of three generated queries: each has its sort
	// column in the SQL, instead of building an ORDER BY string in Go.
	switch rel {
	case Owner:
		rows, err := s.q.ListReposOwned(ctx, storegen.ListReposOwnedParams{
			Viewer: viewer, Relation: string(rel), Limit: int64(limit), Offset: int64(offset),
		})
		if err != nil {
			return nil, err
		}
		out := make([]ListedRepo, 0, len(rows))
		for _, row := range rows {
			out = append(out, listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl,
				row.Language, row.Topics, row.Stars, row.Forks, row.Private, row.Fork,
				row.Archived, row.PushedAt, row.StarredAt, row.HasReadme))
		}
		return out, nil
	case Star:
		rows, err := s.q.ListReposStarred(ctx, storegen.ListReposStarredParams{
			Viewer: viewer, Relation: string(rel), Limit: int64(limit), Offset: int64(offset),
		})
		if err != nil {
			return nil, err
		}
		out := make([]ListedRepo, 0, len(rows))
		for _, row := range rows {
			out = append(out, listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl,
				row.Language, row.Topics, row.Stars, row.Forks, row.Private, row.Fork,
				row.Archived, row.PushedAt, row.StarredAt, row.HasReadme))
		}
		return out, nil
	default:
		rows, err := s.q.ListReposByFullName(ctx, storegen.ListReposByFullNameParams{
			Viewer: viewer, Relation: string(rel), Limit: int64(limit), Offset: int64(offset),
		})
		if err != nil {
			return nil, err
		}
		out := make([]ListedRepo, 0, len(rows))
		for _, row := range rows {
			out = append(out, listedRepo(row.ID, row.FullName, row.Description, row.HtmlUrl,
				row.Language, row.Topics, row.Stars, row.Forks, row.Private, row.Fork,
				row.Archived, row.PushedAt, row.StarredAt, row.HasReadme))
		}
		return out, nil
	}
}

// listedRepo converts one generated row (the three list queries have the same
// columns under different struct names) to the WebView type.
func listedRepo(id int64, fullName string, description sql.NullString, htmlURL string,
	language sql.NullString, topics string, stars, forks, private, fork, archived int64,
	pushedAt, starredAt sql.NullString, hasReadme any,
) ListedRepo {
	item := ListedRepo{
		ID:        id,
		FullName:  fullName,
		HTMLURL:   htmlURL,
		Stars:     int(stars),
		Forks:     int(forks),
		Private:   private != 0,
		Fork:      fork != 0,
		Archived:  archived != 0,
		HasReadme: truthy(hasReadme),
	}
	if description.Valid {
		item.Description = &description.String
	}
	if language.Valid {
		item.Language = &language.String
	}
	if pushedAt.Valid {
		item.PushedAt = &pushedAt.String
	}
	if starredAt.Valid {
		item.StarredAt = &starredAt.String
	}
	_ = json.Unmarshal([]byte(topics), &item.Topics)
	return item
}

// truthy converts SQLite's boolean expression result: this driver returns an
// integer, but database/sql leaves the Go type up to the driver.
func truthy(v any) bool {
	switch value := v.(type) {
	case int64:
		return value != 0
	case bool:
		return value
	default:
		return false
	}
}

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

func now() string { return formatTime(time.Now()) }

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: true}
}

func nullStringPtr(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return nullString(*v)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
