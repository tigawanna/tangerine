package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
