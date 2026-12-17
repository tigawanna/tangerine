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
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/telemetry"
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
	// Pacer spaces out background embeds so the CPU gets rests between them
	// (embeddings.Pacer). Nil embeds back to back.
	Pacer   Pacer
	Enqueue JobEnqueuer
	Stats   func(ctx context.Context) (worker.Stats, error)
	Viewer  ViewerIDSource
	Log     *slog.Logger
	// Emit sends IngestProgressEvent; nil until the app starts.
	EmitProgress func(IngestProgress)
}

// RepoIngestService is bound to the WebView: the repo list, detail and
// related reads, the ingest controls, and the embedding storage view.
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
	worker.RegisterJobHandler(w, KindList, markedJob(KindList, s.handleCrawlPage))
	worker.RegisterJobHandler(w, KindLatest, markedJob(KindLatest, s.handleLatestRefreshPage))
	worker.RegisterJobHandler(w, KindEnrich, markedJob(KindEnrich, s.handleReadmeEnrichment))
	worker.RegisterJobHandler(w, KindEmbed, markedJob(KindEmbed, s.handleRepoEmbedding))
}

// markedJob wraps a job handler so the performance monitor knows it is
// running: a CPU or memory spike then lists "ingest: <kind>". It returns a
// closure, a function value that remembers kind and handler.
func markedJob(kind string, handler worker.JobHandler) worker.JobHandler {
	return func(ctx context.Context, job worker.QueuedJob) error {
		// Begin returns the "end" func; defer calls it when the job returns.
		defer telemetry.Begin("ingest: " + kind)()
		return handler(ctx, job)
	}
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
