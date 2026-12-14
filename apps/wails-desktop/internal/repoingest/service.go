// Package reposync crawls the viewer's GitHub repositories (owned and
// starred) into the store, fetches their READMEs, and hands each repo to an
// Embedder. All of it runs as worker jobs, so a crawl survives restarts and
// rate limits:
//
//	Start ─► repos.list (owner, page 1) ─► page 2 ─► … ─► last page: prune
//	      └► repos.list (star,  page 1) ─► …
//	           │ every repo new or pushed to since its last README fetch
//	           ▼
//	         repos.enrich (README, conditional GET) ─► repos.embed (Embedder)
//
// GitHub rate limits are handled in package github: short waits sleep in
// the job, long ones give the job back with worker.RetryIn.
package repoingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Job kinds.
const (
	KindList   = "ingest.list"
	KindLatest = "ingest.latest"
	KindEnrich = "ingest.enrich"
	KindEmbed  = "ingest.embed"
)

// FullIngestMaxAge is how stale the last full crawl may get before a launch
// runs another one. Between full crawls, launches do a cheap "latest" refresh.
// Only a full crawl prunes repos that were unstarred or deleted.
const FullIngestMaxAge = 7 * 24 * time.Hour

// IngestProgressEvent fires (throttled) as an ingest makes progress; call Status.
const IngestProgressEvent = "repos:ingest"

// IngestProgress is IngestProgressEvent's payload.
type IngestProgress struct {
	Reason string `json:"reason"`
}

// ViewerIDSource returns the signed-in Tangerine user's id ("" when signed out).
type ViewerIDSource func() string

// JobEnqueuer publishes a job (worker.Enqueue bound to a worker.JobQueueService).
type JobEnqueuer func(ctx context.Context, kind string, payload any, opts ...worker.Option) error

// RepoIngestDeps are what the service runs on.
type RepoIngestDeps struct {
	// StorePath is the database the service opens at startup. Tests pass
	// an open Store instead.
	StorePath string
	Store     *store.Store
	GitHub    *github.Client
	Embedder  Embedder
	Enqueue   JobEnqueuer
	Stats     func(ctx context.Context) (worker.Stats, error)
	Viewer    ViewerIDSource
	Log       *slog.Logger
	// Emit sends IngestProgressEvent; nil until the app starts.
	EmitProgress func(IngestProgress)
}

// RepoIngestService is bound to the WebView: Start, Status, List, EmbedMissing.
type RepoIngestService struct {
	d  RepoIngestDeps
	db atomic.Pointer[store.Store]

	mu       sync.Mutex
	lastEmit time.Time
	pending  bool
}

// NewRepoIngestService makes the service. Register its jobs with
// RegisterIngestJobs before the worker starts.
func NewRepoIngestService(d RepoIngestDeps) *RepoIngestService {
	if d.Embedder == nil {
		d.Embedder = StubEmbedder{}
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	d.Log = d.Log.With("component", "reposync")
	s := &RepoIngestService{d: d}
	if d.Store != nil {
		s.db.Store(d.Store)
	}
	return s
}

// RegisterIngestJobs adds the sync's job handlers to the queue service. A
// function, so Wails does not try to bind it to the WebView.
func RegisterIngestJobs(s *RepoIngestService, w *worker.JobQueueService) {
	worker.RegisterJobHandler(w, KindList, s.handleCrawlPage)
	worker.RegisterJobHandler(w, KindLatest, s.handleLatestRefreshPage)
	worker.RegisterJobHandler(w, KindEnrich, s.handleReadmeEnrichment)
	worker.RegisterJobHandler(w, KindEmbed, s.handleRepoEmbedding)
}

// ServiceStartup opens the database and wires the event emitter. List this
// service before the worker so the store opens first and closes last.
func (s *RepoIngestService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s.d.EmitProgress == nil {
		app := application.Get()
		s.d.EmitProgress = func(c IngestProgress) { app.Event.Emit(IngestProgressEvent, c) }
	}
	if s.db.Load() != nil || s.d.StorePath == "" {
		return nil
	}
	db, err := store.Open(ctx, s.d.StorePath)
	if err != nil {
		return err
	}
	s.db.Store(db)
	s.d.Log.Info("store open", "db", s.d.StorePath)
	return nil
}

// ServiceShutdown closes the database.
func (s *RepoIngestService) ServiceShutdown() error {
	if db := s.db.Swap(nil); db != nil && s.d.StorePath != "" {
		return db.Close()
	}
	return nil
}

var (
	// ErrSignedOut: there is no viewer to sync for.
	ErrSignedOut = errors.New("sign in to sync repositories")
	errNoStore   = errors.New("repoingest: database not open yet")
)

// StartIngest crawls the viewer's own and starred repos. A crawl that is still
// open (running, or stopped by a restart or error) resumes from its last
// page; a finished one starts over, refreshing everything. Calling it twice
// is harmless: page jobs are deduplicated.
func (s *RepoIngestService) StartIngest() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	viewer := s.d.Viewer()
	if viewer == "" {
		return ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return errNoStore
	}
	// One run id for both crawls, so a repo both owned and starred gets one
	// README job (its dedup key carries the run id).
	newRun := strconv.FormatInt(time.Now().UnixMilli(), 36)
	for _, rel := range []store.Relation{store.Owner, store.Star} {
		runID, err := db.CurrentIngestRun(ctx, viewer, rel)
		if err != nil {
			return err
		}
		page := 1
		if runID == "" {
			runID = newRun
			if err := db.StartIngestRun(ctx, viewer, rel, runID); err != nil {
				return err
			}
		} else if page, err = db.ResumeIngestPage(ctx, viewer, rel, runID); err != nil {
			return err
		}
		job := CrawlPageJob{Viewer: viewer, Relation: rel, RunID: runID, Page: page}
		if err := s.d.Enqueue(ctx, KindList, job, worker.Dedup(job.dedupKey())); err != nil {
			return err
		}
		s.d.Log.Info("ingest queued", "relation", rel, "run", runID, "page", page)
	}
	s.emitProgress("started", true)
	return nil
}

// StartLatestRefresh refreshes only what changed since the last full crawl:
// owned repos via GitHub's `since` filter, stars by walking the newest pages
// until they are older than that crawl. It never prunes. force ignores the
// once-a-day dedup, for the UI's "refresh now" button.
//
// A bound method: exported so the WebView can call it.
func (s *RepoIngestService) StartLatestRefresh(force bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	viewer := s.d.Viewer()
	if viewer == "" {
		return ErrSignedOut
	}
	db := s.db.Load()
	if db == nil {
		return errNoStore
	}
	// One refresh id per day (dedup keeps it to one run), or a unique one when
	// forced so the button always fetches.
	refreshID := time.Now().UTC().Format("2006-01-02")
	if force {
		refreshID = strconv.FormatInt(time.Now().UnixMilli(), 36)
	}
	for _, rel := range []store.Relation{store.Owner, store.Star} {
		since, err := db.LastFinishedIngest(ctx, viewer, rel)
		if err != nil {
			return err
		}
		if since.IsZero() {
			return s.StartIngest() // nothing to diff against: do the full crawl
		}
		job := LatestRefreshJob{Viewer: viewer, Relation: rel, Since: since.UTC().Format(time.RFC3339), RefreshID: refreshID}
		if err := s.d.Enqueue(ctx, KindLatest, job, worker.Dedup(job.dedupKey())); err != nil {
			return err
		}
	}
	s.emitProgress("latest", true)
	return nil
}

// StartIngestAtLaunch runs at startup: a full crawl when the viewer has never
// ingested or the last one is over a week old, otherwise the once-a-day
// "latest" refresh. A package function, so Wails does not bind it.
//
// Call it in a goroutine: the session is restored asynchronously at startup,
// so this waits briefly for it before deciding.
func StartIngestAtLaunch(s *RepoIngestService) {
	deadline := time.Now().Add(10 * time.Second)
	for s.d.Viewer() == "" && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	viewer := s.d.Viewer()
	db := s.db.Load()
	if viewer == "" || db == nil {
		return // signed out, or the store has not opened yet
	}
	fullCrawl := false
	for _, rel := range []store.Relation{store.Owner, store.Star} {
		finished, err := db.LastFinishedIngest(ctx, viewer, rel)
		if err != nil {
			s.d.Log.Warn("ingest due check failed", "relation", rel, "error", err)
			return
		}
		if finished.IsZero() || time.Since(finished) >= FullIngestMaxAge {
			fullCrawl = true
			break
		}
	}
	var err error
	if fullCrawl {
		err = s.StartIngest()
	} else {
		err = s.StartLatestRefresh(false)
	}
	if err != nil {
		s.d.Log.Warn("automatic ingest could not start", "error", err)
	}
}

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

// List returns the signed-in viewer's stored repos for a relation ("owner" or
// "star"). This is a local store read, not a GitHub call, so the WebView can
// refresh it as often as it likes.
func (s *RepoIngestService) List(relation string, limit int) ([]store.ListedRepo, error) {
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
	return db.ListRepos(ctx, viewer, rel, limit, 0)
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

// CrawlPageJob fetches one page of a crawl.
type CrawlPageJob struct {
	Viewer   string         `json:"viewer"`
	Relation store.Relation `json:"relation"`
	RunID    string         `json:"runId"`
	Page     int            `json:"page"`
}

func (j CrawlPageJob) dedupKey() string {
	return fmt.Sprintf("%s:%s:%s:%s:%d", KindList, j.Viewer, j.Relation, j.RunID, j.Page)
}

// SingleRepoJob works on one repo.
type SingleRepoJob struct {
	RunID  string `json:"runId,omitempty"`
	RepoID int64  `json:"repoId"`
}

// LatestRefreshJob is one page of a "latest" refresh: the newest changes of a
// relation since a full crawl finished. It never prunes.
type LatestRefreshJob struct {
	Viewer    string         `json:"viewer"`
	Relation  store.Relation `json:"relation"`
	Since     string         `json:"since"` // RFC3339, when the last full crawl finished
	RefreshID string         `json:"refreshId"`
	Page      int            `json:"page"`
}

func (j LatestRefreshJob) dedupKey() string {
	return fmt.Sprintf("%s:%s:%s:%s:%d", KindLatest, j.Viewer, j.Relation, j.RefreshID, j.Page)
}

// maxLatestPages bounds a refresh if GitHub keeps returning full pages.
const maxLatestPages = 20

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
	model := s.d.Embedder.Model()
	if hash, err := db.EmbeddingHash(ctx, j.RepoID, model); err != nil {
		return err
	} else if hash == doc.Hash {
		return nil // text unchanged since the last embedding
	}
	vector, err := s.d.Embedder.Embed(ctx, doc.Text)
	if errors.Is(err, ErrEmbedderNotReady) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := db.SaveEmbedding(ctx, j.RepoID, model, 0, doc.Hash, vector); err != nil {
		return err
	}
	s.emitProgress("embedded", false)
	return nil
}

// rateLimitWait is how long to give a job back for after a rate limit.
func rateLimitWait(err error) (time.Duration, bool) {
	var rl *github.RateLimitError
	if !errors.As(err, &rl) {
		return 0, false
	}
	return time.Until(rl.Until), true
}

// emitProgress emits IngestProgressEvent, at most once a second unless now.
func (s *RepoIngestService) emitProgress(reason string, now bool) {
	if s.d.EmitProgress == nil {
		return
	}
	s.mu.Lock()
	if !now && time.Since(s.lastEmit) < time.Second {
		if !s.pending {
			s.pending = true
			time.AfterFunc(time.Second, func() {
				s.mu.Lock()
				s.pending = false
				s.lastEmit = time.Now()
				s.mu.Unlock()
				s.d.EmitProgress(IngestProgress{Reason: reason})
			})
		}
		s.mu.Unlock()
		return
	}
	s.lastEmit = time.Now()
	s.mu.Unlock()
	s.d.EmitProgress(IngestProgress{Reason: reason})
}
