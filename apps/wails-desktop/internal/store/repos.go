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

// StartRun begins (or restarts) a crawl of viewer's relation as runID.
func (s *Store) StartRun(ctx context.Context, viewer string, rel Relation, runID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sync_state (viewer, relation, run_id, page, seen, started_at, finished_at, error)
		VALUES (?, ?, ?, 0, 0, ?, NULL, NULL)
		ON CONFLICT(viewer, relation) DO UPDATE SET
			run_id = excluded.run_id, page = 0, seen = 0,
			started_at = excluded.started_at, finished_at = NULL, error = NULL`,
		viewer, string(rel), runID, now())
	return err
}

// CurrentRun is the crawl in progress for viewer's relation ("" if none).
func (s *Store) CurrentRun(ctx context.Context, viewer string, rel Relation) (string, error) {
	var runID string
	var finished sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT run_id, finished_at FROM sync_state WHERE viewer = ? AND relation = ?`,
		viewer, string(rel)).Scan(&runID, &finished)
	if errors.Is(err, sql.ErrNoRows) || finished.Valid {
		return "", nil
	}
	return runID, err
}

// SavePage stores one list page of runID in a transaction: upserts the repos
// and links, and records the page. It returns the ids whose README should be
// (re)fetched: never fetched, or pushed to since.
func (s *Store) SavePage(ctx context.Context, viewer string, rel Relation, runID string, page int, items []Listed) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	syncedAt := now()
	var stale []int64
	for _, item := range items {
		r := item.Repo
		topics, err := json.Marshal(nonNil(r.Topics))
		if err != nil {
			return nil, err
		}
		var license *string
		if r.License != nil && r.License.SPDXID != "" && r.License.SPDXID != "NOASSERTION" {
			license = &r.License.SPDXID
		}
		pushedAt := timePtr(r.PushedAt)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO repos (id, node_id, full_name, owner, name, description, html_url, homepage,
				language, topics, stars, forks, private, fork, archived, default_branch, license,
				created_at, updated_at, pushed_at, synced_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				node_id = excluded.node_id, full_name = excluded.full_name, owner = excluded.owner,
				name = excluded.name, description = excluded.description, html_url = excluded.html_url,
				homepage = excluded.homepage, language = excluded.language, topics = excluded.topics,
				stars = excluded.stars, forks = excluded.forks, private = excluded.private,
				fork = excluded.fork, archived = excluded.archived,
				default_branch = excluded.default_branch, license = excluded.license,
				created_at = excluded.created_at, updated_at = excluded.updated_at,
				pushed_at = excluded.pushed_at, synced_at = excluded.synced_at`,
			r.ID, r.NodeID, r.FullName, r.Owner.Login, r.Name, r.Description, r.HTMLURL, r.Homepage,
			r.Language, string(topics), r.StargazersCount, r.ForksCount, boolInt(r.Private),
			boolInt(r.Fork), boolInt(r.Archived), r.DefaultBranch, license,
			formatTime(r.CreatedAt), formatTime(r.UpdatedAt), pushedAt, syncedAt)
		if err != nil {
			return nil, fmt.Errorf("store: upsert %s: %w", r.FullName, err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO repo_links (viewer, repo_id, relation, starred_at, run_id)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(viewer, repo_id, relation) DO UPDATE SET
				starred_at = excluded.starred_at, run_id = excluded.run_id`,
			viewer, r.ID, string(rel), timePtr(item.StarredAt), runID)
		if err != nil {
			return nil, fmt.Errorf("store: link %s: %w", r.FullName, err)
		}

		var enrichedAt, enrichedPushedAt sql.NullString
		err = tx.QueryRowContext(ctx,
			`SELECT enriched_at, enriched_pushed_at FROM repos WHERE id = ?`, r.ID).
			Scan(&enrichedAt, &enrichedPushedAt)
		if err != nil {
			return nil, err
		}
		if !enrichedAt.Valid || pushedAt == nil || enrichedPushedAt.String != *pushedAt {
			stale = append(stale, r.ID)
		}
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE sync_state SET page = ?, seen = seen + ?
		WHERE viewer = ? AND relation = ? AND run_id = ?`,
		page, len(items), viewer, string(rel), runID)
	if err != nil {
		return nil, err
	}
	return stale, tx.Commit()
}

// FinishRun ends runID: drops the links it did not see (unstarred, deleted or
// transferred repos), then repos no one links to and their embeddings.
func (s *Store) FinishRun(ctx context.Context, viewer string, rel Relation, runID string) (removed int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`DELETE FROM repo_links WHERE viewer = ? AND relation = ? AND run_id <> ?`,
		viewer, string(rel), runID)
	if err != nil {
		return 0, err
	}
	removed, _ = res.RowsAffected()
	orphans := `SELECT id FROM repos WHERE id NOT IN (SELECT repo_id FROM repo_links)`
	if _, err := tx.ExecContext(ctx, `DELETE FROM repo_embeddings WHERE repo_id IN (`+orphans+`)`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM repos WHERE id IN (`+orphans+`)`); err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE sync_state SET finished_at = ? WHERE viewer = ? AND relation = ? AND run_id = ?`,
		now(), viewer, string(rel), runID)
	if err != nil {
		return 0, err
	}
	return removed, tx.Commit()
}

// FailRun records why runID stopped. The run stays open so Start can resume
// it; nothing is pruned.
func (s *Store) FailRun(ctx context.Context, viewer string, rel Relation, runID string, cause error) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sync_state SET error = ? WHERE viewer = ? AND relation = ? AND run_id = ?`,
		cause.Error(), viewer, string(rel), runID)
	return err
}

// ResumePage is the next page to fetch for runID (last stored + 1).
func (s *Store) ResumePage(ctx context.Context, viewer string, rel Relation, runID string) (int, error) {
	var page int
	err := s.db.QueryRowContext(ctx,
		`SELECT page FROM sync_state WHERE viewer = ? AND relation = ? AND run_id = ?`,
		viewer, string(rel), runID).Scan(&page)
	return page + 1, err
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
	var t EnrichTarget
	var etag, pushed sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, full_name, readme_etag, pushed_at FROM repos WHERE id = ?`, id).
		Scan(&t.ID, &t.FullName, &etag, &pushed)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoRepo
	}
	t.ReadmeETag = etag.String
	if pushed.Valid {
		t.PushedAt = &pushed.String
	}
	return t, err
}

// SaveReadme records a README fetch. When readme.NotModified the stored text
// stays; when readme.Missing it is cleared.
func (s *Store) SaveReadme(ctx context.Context, id int64, readme github.Readme, pushedAt *string) error {
	if readme.NotModified {
		_, err := s.db.ExecContext(ctx,
			`UPDATE repos SET enriched_at = ?, enriched_pushed_at = ? WHERE id = ?`,
			now(), pushedAt, id)
		return err
	}
	var text, etag *string
	if !readme.Missing {
		text, etag = &readme.Text, &readme.ETag
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE repos SET readme = ?, readme_etag = ?, enriched_at = ?, enriched_pushed_at = ? WHERE id = ?`,
		text, etag, now(), pushedAt, id)
	return err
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
	var fullName string
	var description, language, readme sql.NullString
	var topicsJSON string
	err := s.db.QueryRowContext(ctx,
		`SELECT full_name, description, language, topics, readme FROM repos WHERE id = ?`, id).
		Scan(&fullName, &description, &language, &topicsJSON, &readme)
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNoRepo
	}
	if err != nil {
		return Document{}, err
	}
	var topics []string
	_ = json.Unmarshal([]byte(topicsJSON), &topics)

	var b strings.Builder
	b.WriteString(fullName)
	if description.String != "" {
		b.WriteString("\n" + description.String)
	}
	if language.String != "" {
		b.WriteString("\nLanguage: " + language.String)
	}
	if len(topics) > 0 {
		b.WriteString("\nTopics: " + strings.Join(topics, ", "))
	}
	if readme.String != "" {
		b.WriteString("\n\n" + readme.String)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return Document{RepoID: id, Text: b.String(), Hash: hex.EncodeToString(sum[:])}, nil
}

// EmbeddingHash is the content hash of repo id's chunk-0 embedding by model
// ("" when there is none).
func (s *Store) EmbeddingHash(ctx context.Context, id int64, model string) (string, error) {
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT content_hash FROM repo_embeddings WHERE repo_id = ? AND model = ? AND chunk = 0`,
		id, model).Scan(&hash)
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
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO repo_embeddings (repo_id, model, chunk, content_hash, embedding, embedded_at)
		VALUES (?, ?, ?, ?, vector32(?), ?)
		ON CONFLICT(repo_id, model, chunk) DO UPDATE SET
			content_hash = excluded.content_hash, embedding = excluded.embedding,
			embedded_at = excluded.embedded_at`,
		id, model, chunk, hash, vectorJSON(vector), now())
	return err
}

// ReposWithoutEmbedding lists the repos with no chunk-0 embedding by model.
func (s *Store) ReposWithoutEmbedding(ctx context.Context, model string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id FROM repos WHERE id NOT IN (
			SELECT repo_id FROM repo_embeddings WHERE model = ? AND chunk = 0)
		ORDER BY id`, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// RunState is one crawl's progress.
type RunState struct {
	Relation   Relation `json:"relation"`
	RunID      string   `json:"runId"`
	Page       int      `json:"page"`
	Seen       int      `json:"seen"`
	StartedAt  string   `json:"startedAt"`
	FinishedAt *string  `json:"finishedAt"`
	Error      *string  `json:"error"`
}

// Counts is how much of viewer's library is stored.
type Counts struct {
	Owned    int `json:"owned"`
	Starred  int `json:"starred"`
	Repos    int `json:"repos"`
	Enriched int `json:"enriched"`
	Embedded int `json:"embedded"`
}

// Runs returns viewer's crawl states.
func (s *Store) Runs(ctx context.Context, viewer string) ([]RunState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT relation, run_id, page, seen, started_at, finished_at, error
		FROM sync_state WHERE viewer = ? ORDER BY relation`, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunState
	for rows.Next() {
		var r RunState
		var rel string
		var finished, failed sql.NullString
		if err := rows.Scan(&rel, &r.RunID, &r.Page, &r.Seen, &r.StartedAt, &finished, &failed); err != nil {
			return nil, err
		}
		r.Relation = Relation(rel)
		if finished.Valid {
			r.FinishedAt = &finished.String
		}
		if failed.Valid {
			r.Error = &failed.String
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Counts tallies viewer's library; embedded counts model's vectors.
func (s *Store) Counts(ctx context.Context, viewer, model string) (Counts, error) {
	var c Counts
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM repo_links WHERE viewer = ?1 AND relation = 'owner'),
			(SELECT count(*) FROM repo_links WHERE viewer = ?1 AND relation = 'star'),
			(SELECT count(DISTINCT repo_id) FROM repo_links WHERE viewer = ?1),
			(SELECT count(*) FROM repos WHERE enriched_at IS NOT NULL
				AND id IN (SELECT repo_id FROM repo_links WHERE viewer = ?1)),
			(SELECT count(*) FROM repo_embeddings WHERE model = ?2 AND chunk = 0
				AND repo_id IN (SELECT repo_id FROM repo_links WHERE viewer = ?1))`,
		viewer, model).Scan(&c.Owned, &c.Starred, &c.Repos, &c.Enriched, &c.Embedded)
	return c, err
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
	order := `r.full_name`
	switch rel {
	case Owner:
		order = `coalesce(r.pushed_at, r.updated_at, r.created_at) DESC, r.full_name`
	case Star:
		order = `coalesce(l.starred_at, r.pushed_at, r.created_at) DESC, r.full_name`
	}

	q := `
		SELECT r.id, r.full_name, r.description, r.html_url, r.language, r.topics,
			r.stars, r.forks, r.private, r.fork, r.archived, r.pushed_at,
			l.starred_at, (r.readme IS NOT NULL AND r.readme <> '')
		FROM repo_links l JOIN repos r ON r.id = l.repo_id
		WHERE l.viewer = ? AND l.relation = ?
		ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, q, viewer, string(rel), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ListedRepo
	for rows.Next() {
		var item ListedRepo
		var description, language, pushedAt, starredAt sql.NullString
		var topicsJSON string
		var private, fork, archived, hasReadme int
		if err := rows.Scan(&item.ID, &item.FullName, &description, &item.HTMLURL, &language,
			&topicsJSON, &item.Stars, &item.Forks, &private, &fork, &archived,
			&pushedAt, &starredAt, &hasReadme); err != nil {
			return nil, err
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
		_ = json.Unmarshal([]byte(topicsJSON), &item.Topics)
		item.Private, item.Fork, item.Archived, item.HasReadme = private != 0, fork != 0, archived != 0, hasReadme != 0
		out = append(out, item)
	}
	return out, rows.Err()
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
