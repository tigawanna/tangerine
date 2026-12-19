package repoingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker"
)

// handleLatestRefreshPage stores one page of newest changes and queues the
// next page while there is one. The normal enrich/embed handlers then skip
// anything whose text did not change.
func (s *RepoIngestService) handleLatestRefreshPage(ctx context.Context, job worker.QueuedJob) error {
	var j LatestRefreshJob
	if err := json.Unmarshal(job.Payload, &j); err != nil {
		return nil // malformed: drop
	}
	db := s.db.Load()
	if db == nil {
		return worker.RetryIn(5 * time.Second)
	}
	if s.d.Viewer() != j.Viewer {
		return nil // another account signed in
	}
	since, err := time.Parse(time.RFC3339, j.Since)
	if err != nil {
		return nil // malformed: drop
	}
	if j.Page < 1 {
		j.Page = 1
	}

	items, hasNext, err := s.fetchLatestPage(ctx, j, since)
	if err != nil {
		if wait, ok := rateLimitWait(err); ok {
			return worker.RetryIn(wait)
		}
		return err
	}
	stale, err := db.SaveLatestRepos(ctx, j.Viewer, j.Relation, j.RefreshID, items)
	if err != nil {
		return err
	}
	for _, id := range stale {
		key := fmt.Sprintf("%s:%s:%d", KindEnrich, j.RefreshID, id)
		if err := s.d.Enqueue(ctx, KindEnrich, SingleRepoJob{RunID: j.RefreshID, RepoID: id}, worker.Dedup(key)); err != nil {
			return err
		}
	}
	if hasNext && j.Page < maxLatestPages {
		j.Page++
		if err := s.d.Enqueue(ctx, KindLatest, j, worker.Dedup(j.dedupKey())); err != nil {
			return err
		}
	}
	s.emitProgress("latest", false)
	return nil
}

// fetchLatestPage lists one page of changes: owned repos from GitHub's `since`
// filter, stars from the newest page inward until they are older than since.
func (s *RepoIngestService) fetchLatestPage(ctx context.Context, j LatestRefreshJob, since time.Time) ([]store.Listed, bool, error) {
	switch j.Relation {
	case store.Owner:
		page, err := s.d.GitHub.ListOwnedSince(ctx, since, j.Page)
		if err != nil {
			return nil, false, err
		}
		items := make([]store.Listed, len(page.Items))
		for i, repo := range page.Items {
			items[i] = store.Listed{Repo: repo}
		}
		return items, page.HasNext, nil
	case store.Star:
		page, err := s.d.GitHub.ListStarredLatest(ctx, j.Page)
		if err != nil {
			return nil, false, err
		}
		var items []store.Listed
		for _, star := range page.Items {
			if !star.StarredAt.After(since) {
				return items, false, nil // reached stars we already had
			}
			starredAt := star.StarredAt
			items = append(items, store.Listed{Repo: star.Repo, StarredAt: &starredAt})
		}
		return items, page.HasNext, nil
	}
	return nil, false, fmt.Errorf("repoingest: unknown relation %q", j.Relation)
}

func (s *RepoIngestService) handleCrawlPage(ctx context.Context, job worker.QueuedJob) error {
	var j CrawlPageJob
	if err := json.Unmarshal(job.Payload, &j); err != nil {
		return nil // malformed: drop
	}
	db := s.db.Load()
	if db == nil {
		return worker.RetryIn(5 * time.Second)
	}
	// Another account signed in, or the run was replaced: this page is moot.
	if s.d.Viewer() != j.Viewer {
		s.d.Log.Info("dropping page of another viewer", "relation", j.Relation, "page", j.Page)
		return nil
	}
	if current, err := db.CurrentIngestRun(ctx, j.Viewer, j.Relation); err != nil {
		return err
	} else if current != j.RunID {
		return nil
	}

	items, hasNext, err := s.fetchRepoPage(ctx, j)
	if err != nil {
		if wait, ok := rateLimitWait(err); ok {
			return worker.RetryIn(wait)
		}
		_ = db.FailIngestRun(ctx, j.Viewer, j.Relation, j.RunID, err)
		s.emitProgress("error", true)
		return err // the queue retries with backoff
	}

	stale, err := db.SaveIngestPage(ctx, j.Viewer, j.Relation, j.RunID, j.Page, items)
	if err != nil {
		return err
	}
	for _, id := range stale {
		key := fmt.Sprintf("%s:%s:%d", KindEnrich, j.RunID, id)
		if err := s.d.Enqueue(ctx, KindEnrich, SingleRepoJob{RunID: j.RunID, RepoID: id}, worker.Dedup(key)); err != nil {
			return err
		}
	}
	s.d.Log.Info("page stored", "relation", j.Relation, "page", j.Page, "repos", len(items), "to-enrich", len(stale))

	if hasNext {
		next := j
		next.Page++
		if err := s.d.Enqueue(ctx, KindList, next, worker.Dedup(next.dedupKey())); err != nil {
			return err
		}
		s.emitProgress("page", false)
		return nil
	}
	removed, err := db.FinishIngestRun(ctx, j.Viewer, j.Relation, j.RunID)
	if err != nil {
		return err
	}
	s.d.Log.Info("crawl finished", "relation", j.Relation, "pages", j.Page, "unlinked", removed)
	s.emitProgress("finished", true)
	return nil
}

func (s *RepoIngestService) fetchRepoPage(ctx context.Context, j CrawlPageJob) ([]store.Listed, bool, error) {
	switch j.Relation {
	case store.Owner:
		page, err := s.d.GitHub.ListOwned(ctx, j.Page)
		if err != nil {
			return nil, false, err
		}
		items := make([]store.Listed, len(page.Items))
		for i, repo := range page.Items {
			items[i] = store.Listed{Repo: repo}
		}
		return items, page.HasNext, nil
	case store.Star:
		page, err := s.d.GitHub.ListStarred(ctx, j.Page)
		if err != nil {
			return nil, false, err
		}
		items := make([]store.Listed, len(page.Items))
		for i, star := range page.Items {
			starredAt := star.StarredAt
			items[i] = store.Listed{Repo: star.Repo, StarredAt: &starredAt}
		}
		return items, page.HasNext, nil
	}
	return nil, false, fmt.Errorf("repoingest: unknown relation %q", j.Relation)
}

func (s *RepoIngestService) handleReadmeEnrichment(ctx context.Context, job worker.QueuedJob) error {
	var j SingleRepoJob
	if err := json.Unmarshal(job.Payload, &j); err != nil {
		return nil
	}
	db := s.db.Load()
	if db == nil {
		return worker.RetryIn(5 * time.Second)
	}
	if s.d.Viewer() == "" {
		return worker.RetryIn(time.Minute) // no token until someone signs in
	}
	target, err := db.EnrichTarget(ctx, j.RepoID)
	if errors.Is(err, store.ErrNoRepo) {
		return nil
	}
	if err != nil {
		return err
	}
	readme, err := s.d.GitHub.GetReadme(ctx, target.FullName, target.ReadmeETag)
	if err != nil {
		if wait, ok := rateLimitWait(err); ok {
			return worker.RetryIn(wait)
		}
		return err
	}
	if err := db.SaveReadme(ctx, j.RepoID, readme, target.PushedAt); err != nil {
		return err
	}
	key := fmt.Sprintf("%s:%s:%d", KindEmbed, j.RunID, j.RepoID)
	if err := s.d.Enqueue(ctx, KindEmbed, SingleRepoJob{RunID: j.RunID, RepoID: j.RepoID}, worker.Dedup(key)); err != nil {
		return err
	}
	s.emitProgress("enriched", false)
	return nil
}

func (s *RepoIngestService) handleRepoEmbedding(ctx context.Context, job worker.QueuedJob) error {
	var j SingleRepoJob
	if err := json.Unmarshal(job.Payload, &j); err != nil {
		return nil
	}
	db := s.db.Load()
	if db == nil {
		return worker.RetryIn(5 * time.Second)
	}
	doc, err := db.Document(ctx, j.RepoID)
	if errors.Is(err, store.ErrNoRepo) {
		return nil
	}
	if err != nil {
		return err
	}
	// Switched off in Settings: drop the job. Switching back on queues every
	// repo still missing a vector (Pacer.OnActivate → EmbedMissing), so
	// nothing is lost by not holding it.
	if s.d.Pacer != nil && !s.d.Pacer.Active() {
		return nil
	}
	model := s.d.Embedder.Model()
	if hash, err := db.EmbeddingHash(ctx, j.RepoID, model); err != nil {
		return err
	} else if hash == doc.Hash {
		return nil // text unchanged since the last embedding
	}
	// One vector per chunk the model can hold, so the whole README is indexed.
	// All of them are computed before anything is written: a failure halfway
	// must not leave a document that looks current because chunk 0 landed.
	chunks := s.d.Embedder.ChunkDocument(ctx, doc.Prefix, doc.Body)
	vectors := make([][]float32, 0, len(chunks))
	for _, chunk := range chunks {
		// With cool-down on, wait out the rest after the previous embed (this
		// job's or another's: the pacer is shared), then report this one.
		if s.d.Pacer != nil {
			if err := s.d.Pacer.Wait(ctx); err != nil {
				if !s.d.Pacer.Active() {
					return nil // switched off mid-document; see above
				}
				return err
			}
		}
		started := time.Now()
		vector, err := s.d.Embedder.Embed(ctx, chunk)
		if s.d.Pacer != nil {
			s.d.Pacer.Done(time.Since(started))
		}
		if errors.Is(err, ErrEmbedderNotReady) {
			return nil
		}
		if err != nil {
			return err
		}
		vectors = append(vectors, vector)
	}
	if err := db.SaveRepoEmbeddings(ctx, j.RepoID, model, doc.Hash, vectors); err != nil {
		return err
	}
	s.emitProgress("embedded", false)
	return nil
}
