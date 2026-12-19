package repoingest

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker"
)

// IngestStatus is the ingest's state for the UI.
type IngestStatus struct {
	SignedIn   bool                   `json:"signedIn"`
	Running    bool                   `json:"running"`
	Runs       []store.IngestRunState `json:"runs"`
	RepoCounts store.RepoCounts       `json:"counts"`
	Queue      worker.Stats           `json:"queue"`
	// RateLimitedUntil is set while GitHub asked us to wait (RFC 3339).
	RateLimitedUntil *string `json:"rateLimitedUntil"`
	RateLimitReason  string  `json:"rateLimitReason"`
	EmbeddingModel   string  `json:"embeddingModel"`
}

// Status reports crawl progress, stored counts and the job backlog.
func (s *RepoIngestService) Status() (IngestStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out := IngestStatus{EmbeddingModel: s.d.Embedder.Model()}
	if until, reason := s.d.GitHub.BlockedUntil(); !until.IsZero() {
		formatted := until.UTC().Format(time.RFC3339)
		out.RateLimitedUntil, out.RateLimitReason = &formatted, reason
	}
	if s.d.Stats != nil {
		if stats, err := s.d.Stats(ctx); err == nil {
			out.Queue = stats
		}
	}
	viewer := s.d.Viewer()
	db := s.db.Load()
	if viewer == "" || db == nil {
		return out, nil
	}
	out.SignedIn = true
	var err error
	if out.Runs, err = db.IngestRuns(ctx, viewer); err != nil {
		return out, err
	}
	if out.RepoCounts, err = db.RepoCounts(ctx, viewer, s.d.Embedder.Model()); err != nil {
		return out, err
	}
	for _, run := range out.Runs {
		if run.FinishedAt == nil {
			out.Running = true
		}
	}
	if out.Queue.Waiting+out.Queue.Delayed+out.Queue.Running > 0 {
		out.Running = true
	}
	return out, nil
}

// List returns one page of the signed-in viewer's stored repos for a relation
// ("owner" or "star"). This is a local store read, not a GitHub call, so the
// WebView can refresh it as often as it likes; Status counts the pages.
func (s *RepoIngestService) List(relation string, limit, offset int) ([]store.ListedRepo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	viewer := s.d.Viewer()
	if viewer == "" {
		return nil, ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return nil, errNoStore
	}
	rel := store.Relation(relation)
	if rel != store.Owner && rel != store.Star {
		return nil, fmt.Errorf("repoingest: unknown relation %q", relation)
	}
	return db.ListRepos(ctx, viewer, rel, limit, offset)
}

// Detail returns one stored repo with its README and metadata for the detail
// page, looked up by "owner/name". A local store read like List: no GitHub request.
func (s *RepoIngestService) Detail(fullName string) (store.RepoDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	viewer := s.d.Viewer()
	if viewer == "" {
		return store.RepoDetail{}, ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return store.RepoDetail{}, errNoStore
	}
	return db.RepoDetail(ctx, viewer, fullName)
}

// Related returns the viewer's starred repos nearest to id in the current
// embedding model's space. Empty until this repo (and others) are embedded.
func (s *RepoIngestService) Related(id int64, limit int) ([]store.RelatedRepo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	viewer := s.d.Viewer()
	if viewer == "" {
		return nil, ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return nil, errNoStore
	}
	return db.RelatedRepos(ctx, viewer, id, s.d.Embedder.Model(), limit)
}

// parseSearchRelation validates the UI's relation filter: "" is everything,
// otherwise one of the two crawled relations.
func parseSearchRelation(relation string) (store.Relation, error) {
	rel := store.Relation(relation)
	if rel != "" && rel != store.Owner && rel != store.Star {
		return "", fmt.Errorf("repoingest: unknown relation %q", relation)
	}
	return rel, nil
}

// Search embeds a natural-language query on-device and returns the viewer's
// repos nearest to it, optionally narrowed to one relation ("" searches owned
// and starred). Local only: no GitHub request, the model runs in this process.
//
// When no embedding model is ready, or nothing has been embedded yet, it
// answers from the full-text index instead of failing: text matching is the
// fallback, not an error state. Hits say which half found them (Match).
func (s *RepoIngestService) Search(query string, relation string, limit int) ([]store.SearchedRepo, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []store.SearchedRepo{}, nil
	}
	viewer := s.d.Viewer()
	if viewer == "" {
		return nil, ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return nil, errNoStore
	}
	rel, err := parseSearchRelation(relation)
	if err != nil {
		return nil, err
	}
	// The first search also loads the model (seconds), so this is more
	// generous than the list reads' 10s; one inference after that is quick.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if s.d.Pacer != nil && !s.d.Pacer.Active() {
		// Local AI or embedding is off: answer from text only.
		return db.SearchReposText(ctx, viewer, rel, query, limit)
	}
	vector, err := s.d.Embedder.EmbedQuery(ctx, query)
	if errors.Is(err, ErrEmbedderNotReady) {
		return db.SearchReposText(ctx, viewer, rel, query, limit)
	}
	if err != nil {
		return nil, err
	}
	semantic, err := db.SearchRepos(ctx, viewer, s.d.Embedder.Model(), rel, vector, limit)
	if err != nil {
		return nil, err
	}
	semantic = withinDistance(semantic, MaxDistance)
	words, err := db.SearchReposTextAll(ctx, viewer, rel, query, limit)
	if err != nil {
		return nil, err
	}
	if len(semantic) == 0 && len(words) == 0 {
		// The model ran but no repo has a vector yet (or none is close),
		// and no repo has every word: a looser text match is still a
		// useful answer.
		return db.SearchReposText(ctx, viewer, rel, query, limit)
	}
	return fuseSearch(semantic, words, limit), nil
}

// SearchText is the fast, model-free half of search: it matches the query
// against the local full-text index (name, description, language, topics,
// README) and returns ranked hits immediately. The UI shows these first and
// swaps in Search's semantic hits when they arrive; with no embedding model
// ready they are the whole answer. Same relation filter as Search.
func (s *RepoIngestService) SearchText(query string, relation string, limit int) ([]store.SearchedRepo, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []store.SearchedRepo{}, nil
	}
	viewer := s.d.Viewer()
	if viewer == "" {
		return nil, ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return nil, errNoStore
	}
	rel, err := parseSearchRelation(relation)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return db.SearchReposText(ctx, viewer, rel, query, limit)
}

// EmbedMissing queues an embed job for every stored repo without a vector
// from the current model: run it once a real Embedder is in place.
func (s *RepoIngestService) EmbedMissing() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := s.db.Load()
	if db == nil {
		return 0, errNoStore
	}
	ids, err := db.ReposWithoutEmbedding(ctx, s.d.Embedder.Model())
	if err != nil {
		return 0, err
	}
	batch := strconv.FormatInt(time.Now().UnixMilli(), 36)
	for _, id := range ids {
		key := fmt.Sprintf("%s:missing-%s:%d", KindEmbed, batch, id)
		if err := s.d.Enqueue(ctx, KindEmbed, SingleRepoJob{RepoID: id}, worker.Dedup(key)); err != nil {
			return 0, err
		}
	}
	s.emitProgress("embed-missing", true)
	return len(ids), nil
}

// DeleteRepoResult tells the card what a delete attempt did.
// NeedsDeleteRepoScope means the GitHub token did not include delete_repo, so
// nothing was deleted and the UI should ask the user to sign in again.
type DeleteRepoResult struct {
	Deleted              bool `json:"deleted"`
	NeedsDeleteRepoScope bool `json:"needsDeleteRepoScope"`
}

// SetStarred stars or unstars fullName on GitHub, then mirrors it in the local
// store so lists and counts update without waiting for the next crawl. Bound to
// the WebView: window.go...RepoIngestService.SetStarred.
func (s *RepoIngestService) SetStarred(fullName string, starred bool) error {
	// The GitHub client may sleep out a rate limit (up to 2 minutes), so the
	// deadline is well above one request.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	viewer := s.d.Viewer()
	if viewer == "" {
		return ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return errNoStore
	}
	var err error
	if starred {
		err = s.d.GitHub.StarRepo(ctx, fullName)
	} else {
		err = s.d.GitHub.UnstarRepo(ctx, fullName)
	}
	if err != nil {
		return err
	}
	return db.SetRepoStarred(ctx, viewer, fullName, starred)
}

// DeleteRepo deletes fullName on GitHub (only the owner can), then drops it
// from the local store. A token without delete_repo comes back as a result
// flag instead of an error, so the card can explain "sign out and back in".
// Bound to the WebView: window.go...RepoIngestService.DeleteRepo.
func (s *RepoIngestService) DeleteRepo(fullName string) (DeleteRepoResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if s.d.Viewer() == "" {
		return DeleteRepoResult{}, ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return DeleteRepoResult{}, errNoStore
	}
	err := s.d.GitHub.DeleteRepo(ctx, fullName)
	if err != nil && !errors.Is(err, github.ErrNotFound) {
		if github.NeedsScope(err, "delete_repo") {
			return DeleteRepoResult{NeedsDeleteRepoScope: true}, nil
		}
		return DeleteRepoResult{}, err
	}
	if err := db.DeleteRepo(ctx, fullName); err != nil {
		return DeleteRepoResult{}, err
	}
	return DeleteRepoResult{Deleted: true}, nil
}

// UpdateRepo edits fullName's description, homepage and topics on GitHub, then
// mirrors them in the local store so the detail page and cards update without
// waiting for a crawl. Only someone with push access (the owner) can; other
// repos get GitHub's 403 back. Bound to the WebView:
// window.go...RepoIngestService.UpdateRepo.
func (s *RepoIngestService) UpdateRepo(fullName, description, homepage string, topics []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if s.d.Viewer() == "" {
		return ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return errNoStore
	}
	description = strings.TrimSpace(description)
	homepage = strings.TrimSpace(homepage)
	cleaned := cleanTopics(topics)
	if err := s.d.GitHub.UpdateRepo(ctx, fullName, github.RepoUpdate{
		Description: description,
		Homepage:    homepage,
		Topics:      cleaned,
	}); err != nil {
		return err
	}
	return db.UpdateRepoMeta(ctx, fullName, description, homepage, cleaned)
}

// SetRepoPrivate flips fullName's visibility on GitHub (admin rights needed),
// then mirrors it in the local store. Bound to the WebView:
// window.go...RepoIngestService.SetRepoPrivate.
func (s *RepoIngestService) SetRepoPrivate(fullName string, private bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if s.d.Viewer() == "" {
		return ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return errNoStore
	}
	if err := s.d.GitHub.SetRepoPrivate(ctx, fullName, private); err != nil {
		return err
	}
	return db.UpdateRepoPrivate(ctx, fullName, private)
}

// cleanTopics normalizes what the dialog typed: GitHub topics are lowercase,
// trimmed tokens with no duplicates. Limits (20 topics, 50 chars each) are left
// to GitHub so its error message reaches the dialog instead of being silently
// truncated.
func cleanTopics(topics []string) []string {
	seen := make(map[string]struct{}, len(topics))
	out := make([]string, 0, len(topics))
	for _, topic := range topics {
		topic = strings.ToLower(strings.TrimSpace(topic))
		if topic == "" {
			continue
		}
		if _, duplicate := seen[topic]; duplicate {
			continue
		}
		seen[topic] = struct{}{}
		out = append(out, topic)
	}
	return out
}
