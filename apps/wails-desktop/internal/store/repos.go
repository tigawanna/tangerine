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

	"github.com/pocketbase/dbx"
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

// StartIngestRun begins (or restarts) a crawl of viewer's relation as runID.
func (s *Store) StartIngestRun(ctx context.Context, viewer string, rel Relation, runID string) error {
	// Named placeholders ({:name}) are bound as parameters by dbx. An upsert
	// can't be expressed with dbx.Insert, so that one statement keeps its SQL
	// text — but reads far better than a row of anonymous "?" arguments.
	_, err := s.builder(ctx).NewQuery(`
		INSERT INTO ingest_progress (viewer, relation, run_id, page, seen, started_at, finished_at, error)
		VALUES ({:viewer}, {:relation}, {:run_id}, 0, 0, {:started_at}, NULL, NULL)
		ON CONFLICT(viewer, relation) DO UPDATE SET
			run_id = excluded.run_id, page = 0, seen = 0,
			started_at = excluded.started_at, finished_at = NULL, error = NULL`).Bind(dbx.Params{
		"viewer":     viewer,
		"relation":   string(rel),
		"run_id":     runID,
		"started_at": now(),
	}).Execute()
	return err
}

// CurrentIngestRun is the crawl in progress for viewer's relation ("" if none).
func (s *Store) CurrentIngestRun(ctx context.Context, viewer string, rel Relation) (string, error) {
	var runID string
	var finished sql.NullString
	// HashExp ANDs its keys into a WHERE clause: dbx quotes the columns and
	// binds every value, so nothing is spliced into the SQL text.
	err := s.builder(ctx).Select("run_id", "finished_at").From("ingest_progress").
		Where(dbx.HashExp{"viewer": viewer, "relation": string(rel)}).
		Row(&runID, &finished)
	if errors.Is(err, sql.ErrNoRows) || finished.Valid {
		return "", nil
	}
	return runID, err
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

	stale, err := saveListed(tx, now(), viewer, rel, runID, items)
	if err != nil {
		return nil, err
	}
	// An Expression used as a Params value stays SQL (a database increment)
	// instead of becoming a bound literal.
	_, err = tx.Update("ingest_progress", dbx.Params{
		"page": page,
		"seen": dbx.NewExp("seen + {:count}", dbx.Params{"count": len(items)}),
	}, dbx.HashExp{"viewer": viewer, "relation": string(rel), "run_id": runID}).Execute()
	if err != nil {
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

	stale, err := saveListed(tx, now(), viewer, rel, refreshID, items)
	if err != nil {
		return nil, err
	}
	return stale, tx.Commit()
}

// LastFinishedIngest is when viewer's relation last completed a full crawl
// (zero if none): data older than this can be trusted to be unchanged.
func (s *Store) LastFinishedIngest(ctx context.Context, viewer string, rel Relation) (time.Time, error) {
	var finished sql.NullString
	err := s.builder(ctx).Select("finished_at").From("ingest_progress").
		Where(dbx.HashExp{"viewer": viewer, "relation": string(rel)}).
		Row(&finished)
	if errors.Is(err, sql.ErrNoRows) || !finished.Valid {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, finished.String)
}

// saveListed upserts one page's repos and links inside tx and returns the ids
// whose README should be (re)fetched: never fetched, or pushed to since.
func saveListed(tx *dbx.Tx, syncedAt, viewer string, rel Relation, runID string, items []Listed) ([]int64, error) {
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
		_, err = tx.NewQuery(`
			INSERT INTO repos (id, node_id, full_name, owner, name, description, html_url, homepage,
				language, topics, stars, forks, private, fork, archived, default_branch, license,
				created_at, updated_at, pushed_at, synced_at)
			VALUES ({:id}, {:node_id}, {:full_name}, {:owner}, {:name}, {:description}, {:html_url}, {:homepage},
				{:language}, {:topics}, {:stars}, {:forks}, {:private}, {:fork}, {:archived},
				{:default_branch}, {:license}, {:created_at}, {:updated_at}, {:pushed_at}, {:synced_at})
			ON CONFLICT(id) DO UPDATE SET
				node_id = excluded.node_id, full_name = excluded.full_name, owner = excluded.owner,
				name = excluded.name, description = excluded.description, html_url = excluded.html_url,
				homepage = excluded.homepage, language = excluded.language, topics = excluded.topics,
				stars = excluded.stars, forks = excluded.forks, private = excluded.private,
				fork = excluded.fork, archived = excluded.archived,
				default_branch = excluded.default_branch, license = excluded.license,
				created_at = excluded.created_at, updated_at = excluded.updated_at,
				pushed_at = excluded.pushed_at, synced_at = excluded.synced_at`).Bind(dbx.Params{
			"id":             r.ID,
			"node_id":        r.NodeID,
			"full_name":      r.FullName,
			"owner":          r.Owner.Login,
			"name":           r.Name,
			"description":    r.Description,
			"html_url":       r.HTMLURL,
			"homepage":       r.Homepage,
			"language":       r.Language,
			"topics":         string(topics),
			"stars":          r.StargazersCount,
			"forks":          r.ForksCount,
			"private":        boolInt(r.Private),
			"fork":           boolInt(r.Fork),
			"archived":       boolInt(r.Archived),
			"default_branch": r.DefaultBranch,
			"license":        license,
			"created_at":     formatTime(r.CreatedAt),
			"updated_at":     formatTime(r.UpdatedAt),
			"pushed_at":      pushedAt,
			"synced_at":      syncedAt,
		}).Execute()
		if err != nil {
			return nil, fmt.Errorf("store: upsert %s: %w", r.FullName, err)
		}
		_, err = tx.NewQuery(`
			INSERT INTO repo_links (viewer, repo_id, relation, starred_at, run_id)
			VALUES ({:viewer}, {:repo_id}, {:relation}, {:starred_at}, {:run_id})
			ON CONFLICT(viewer, repo_id, relation) DO UPDATE SET
				starred_at = excluded.starred_at, run_id = excluded.run_id`).Bind(dbx.Params{
			"viewer":     viewer,
			"repo_id":    r.ID,
			"relation":   string(rel),
			"starred_at": timePtr(item.StarredAt),
			"run_id":     runID,
		}).Execute()
		if err != nil {
			return nil, fmt.Errorf("store: link %s: %w", r.FullName, err)
		}

		var enrichedAt, enrichedPushedAt sql.NullString
		err = tx.Select("enriched_at", "enriched_pushed_at").From("repos").
			Where(dbx.HashExp{"id": r.ID}).
			Row(&enrichedAt, &enrichedPushedAt)
		if err != nil {
			return nil, err
		}
		if !enrichedAt.Valid || pushedAt == nil || enrichedPushedAt.String != *pushedAt {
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

	res, err := tx.Delete("repo_links", dbx.And(
		dbx.HashExp{"viewer": viewer, "relation": string(rel)},
		dbx.NewExp("run_id <> {:run_id}", dbx.Params{"run_id": runID}),
	)).Execute()
	if err != nil {
		return 0, err
	}
	removed, _ = res.RowsAffected()
	// Prune the repos no one links to any more, then their vectors. The
	// subquery is shared; embeddings are keyed by repo_id, repos by id.
	unlinked := `SELECT id FROM repos WHERE id NOT IN (SELECT repo_id FROM repo_links)`
	if _, err := tx.Delete("repo_embeddings", dbx.NewExp("repo_id IN ("+unlinked+")")).Execute(); err != nil {
		return 0, err
	}
	if _, err := tx.Delete("repos", dbx.NewExp("id IN ("+unlinked+")")).Execute(); err != nil {
		return 0, err
	}
	_, err = tx.Update("ingest_progress", dbx.Params{"finished_at": now()},
		dbx.HashExp{"viewer": viewer, "relation": string(rel), "run_id": runID}).Execute()
	if err != nil {
		return 0, err
	}
	return removed, tx.Commit()
}

// FailIngestRun records why runID stopped. The run stays open so Start can resume
// it; nothing is pruned.
func (s *Store) FailIngestRun(ctx context.Context, viewer string, rel Relation, runID string, cause error) error {
	_, err := s.builder(ctx).Update("ingest_progress", dbx.Params{"error": cause.Error()},
		dbx.HashExp{"viewer": viewer, "relation": string(rel), "run_id": runID}).Execute()
	return err
}

// ResumeIngestPage is the next page to fetch for runID (last stored + 1).
func (s *Store) ResumeIngestPage(ctx context.Context, viewer string, rel Relation, runID string) (int, error) {
	var page int
	err := s.builder(ctx).Select("page").From("ingest_progress").
		Where(dbx.HashExp{"viewer": viewer, "relation": string(rel), "run_id": runID}).
		Row(&page)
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
	err := s.builder(ctx).Select("id", "full_name", "readme_etag", "pushed_at").
		From("repos").Where(dbx.HashExp{"id": id}).
		Row(&t.ID, &t.FullName, &etag, &pushed)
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
	where := dbx.HashExp{"id": id}
	if readme.NotModified {
		_, err := s.builder(ctx).Update("repos", dbx.Params{
			"enriched_at":        now(),
			"enriched_pushed_at": pushedAt,
		}, where).Execute()
		return err
	}
	var text, etag *string
	if !readme.Missing {
		text, etag = &readme.Text, &readme.ETag
	}
	_, err := s.builder(ctx).Update("repos", dbx.Params{
		"readme":             text,
		"readme_etag":        etag,
		"enriched_at":        now(),
		"enriched_pushed_at": pushedAt,
	}, where).Execute()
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
	err := s.builder(ctx).Select("full_name", "description", "language", "topics", "readme").
		From("repos").Where(dbx.HashExp{"id": id}).
		Row(&fullName, &description, &language, &topicsJSON, &readme)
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
	err := s.builder(ctx).Select("content_hash").From("repo_embeddings").
		Where(dbx.HashExp{"repo_id": id, "model": model, "chunk": 0}).
		Row(&hash)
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
	// vector32() is a Turso function, so the vector is bound into it as a
	// parameter rather than passed to a dbx.Insert.
	_, err := s.builder(ctx).NewQuery(`
		INSERT INTO repo_embeddings (repo_id, model, chunk, content_hash, embedding, embedded_at)
		VALUES ({:repo_id}, {:model}, {:chunk}, {:content_hash}, vector32({:vector}), {:embedded_at})
		ON CONFLICT(repo_id, model, chunk) DO UPDATE SET
			content_hash = excluded.content_hash, embedding = excluded.embedding,
			embedded_at = excluded.embedded_at`).Bind(dbx.Params{
		"repo_id":      id,
		"model":        model,
		"chunk":        chunk,
		"content_hash": hash,
		"vector":       vectorJSON(vector),
		"embedded_at":  now(),
	}).Execute()
	return err
}

// ReposWithoutEmbedding lists the repos with no chunk-0 embedding by model.
func (s *Store) ReposWithoutEmbedding(ctx context.Context, model string) ([]int64, error) {
	var ids []int64
	err := s.builder(ctx).Select("id").From("repos").
		Where(dbx.NewExp(`id NOT IN (
			SELECT repo_id FROM repo_embeddings WHERE model={:model} AND chunk=0)`,
			dbx.Params{"model": model})).
		OrderBy("id").Column(&ids)
	return ids, err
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

// Runs returns viewer's crawl states.
func (s *Store) IngestRuns(ctx context.Context, viewer string) ([]IngestRunState, error) {
	type runRow struct {
		Relation   string         `db:"relation"`
		RunID      string         `db:"run_id"`
		Page       int            `db:"page"`
		Seen       int            `db:"seen"`
		StartedAt  string         `db:"started_at"`
		FinishedAt sql.NullString `db:"finished_at"`
		Error      sql.NullString `db:"error"`
	}
	var scanned []runRow
	err := s.builder(ctx).Select("relation", "run_id", "page", "seen", "started_at", "finished_at", "error").
		From("ingest_progress").Where(dbx.HashExp{"viewer": viewer}).
		OrderBy("relation").All(&scanned)
	if err != nil {
		return nil, err
	}
	out := make([]IngestRunState, 0, len(scanned))
	for _, row := range scanned {
		state := IngestRunState{
			Relation:  Relation(row.Relation),
			RunID:     row.RunID,
			Page:      row.Page,
			Seen:      row.Seen,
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

// RepoCounts tallies viewer's library; embedded counts model's vectors. Each
// column is a correlated subquery, aliased so dbx can scan it by name.
func (s *Store) RepoCounts(ctx context.Context, viewer, model string) (RepoCounts, error) {
	var c RepoCounts
	err := s.builder(ctx).Select(
		`(SELECT count(*) FROM repo_links WHERE viewer={:viewer} AND relation='owner') AS owned`,
		`(SELECT count(*) FROM repo_links WHERE viewer={:viewer} AND relation='star') AS starred`,
		`(SELECT count(DISTINCT repo_id) FROM repo_links WHERE viewer={:viewer}) AS repos`,
		`(SELECT count(*) FROM repos WHERE enriched_at IS NOT NULL
			AND id IN (SELECT repo_id FROM repo_links WHERE viewer={:viewer})) AS enriched`,
		`(SELECT count(*) FROM repo_embeddings WHERE model={:model} AND chunk=0
			AND repo_id IN (SELECT repo_id FROM repo_links WHERE viewer={:viewer})) AS embedded`,
	).Bind(dbx.Params{"viewer": viewer, "model": model}).
		Row(&c.Owned, &c.Starred, &c.Repos, &c.Enriched, &c.Embedded)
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

	// dbx quotes table and column names and binds the values. The order clause
	// is built from a fixed switch above, never from user input.
	query := s.builder(ctx).Select(
		"r.id", "r.full_name", "r.description", "r.html_url", "r.language", "r.topics",
		"r.stars", "r.forks", "r.private", "r.fork", "r.archived", "r.pushed_at",
		"l.starred_at", "(r.readme IS NOT NULL AND r.readme <> '')",
	).From("repo_links l").InnerJoin("repos r", dbx.NewExp("r.id = l.repo_id")).
		Where(dbx.HashExp{"l.viewer": viewer, "l.relation": string(rel)}).
		OrderBy(order).Limit(int64(limit)).Offset(int64(offset))
	rows, err := query.Rows()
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
