package repoingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker"
)

// fakeGitHub serves /user/repos, /user/starred and READMEs.
type fakeGitHub struct {
	mu          sync.Mutex
	stars       []int64 // repo ids, oldest first
	starBase    time.Time
	owned       []int64
	readmeCalls int
	limitOnce   bool // answer the next starred page 2 with a 429
}

// starredAt is star i's timestamp: one hour apart from starBase, oldest first.
func (f *fakeGitHub) starredAt(i int) time.Time {
	base := f.starBase
	if base.IsZero() {
		base = time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	}
	return base.Add(time.Duration(i) * time.Hour)
}

func repoJSON(id int64) map[string]any {
	return map[string]any{
		"id": id, "node_id": fmt.Sprint("R_", id), "name": fmt.Sprint("r", id),
		"full_name": fmt.Sprintf("o/r%d", id), "owner": map[string]any{"login": "o"},
		"description": fmt.Sprintf("repo %d", id), "html_url": "https://github.com/o/r" + strconv.FormatInt(id, 10),
		"topics": []string{"go"}, "created_at": "2020-01-01T00:00:00Z",
		"updated_at": "2024-01-01T00:00:00Z", "pushed_at": "2024-01-01T00:00:00Z",
	}
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageOf := func(ids []int64) []int64 {
		start := (page - 1) * github.PageSize
		if start >= len(ids) {
			return nil
		}
		end := min(start+github.PageSize, len(ids))
		if end < len(ids) {
			w.Header().Set("Link", `<x>; rel="next"`)
		}
		return ids[start:end]
	}
	switch {
	case r.URL.Path == "/user/repos":
		var out []map[string]any
		for _, id := range pageOf(f.owned) {
			out = append(out, repoJSON(id))
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.URL.Path == "/user/starred":
		if page == 2 && f.limitOnce {
			f.limitOnce = false
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		ids := append([]int64{}, f.stars...)
		if r.URL.Query().Get("direction") == "desc" {
			slices.Reverse(ids) // newest first, like the real API
		}
		var out []map[string]any
		for _, id := range pageOf(ids) {
			i := slices.Index(f.stars, id)
			out = append(out, map[string]any{"starred_at": f.starredAt(i).Format(time.RFC3339), "repo": repoJSON(id)})
		}
		_ = json.NewEncoder(w).Encode(out)
	default: // /repos/o/rN/readme
		f.readmeCalls++
		fmt.Fprintf(w, "# %s", r.URL.Path)
	}
}

// fakeEmbedder returns a fixed vector.
type fakeEmbedder struct{ calls int }

func (e *fakeEmbedder) Model() string { return "fake" }
func (e *fakeEmbedder) Embed(context.Context, string) ([]float32, error) {
	e.calls++
	v := make([]float32, store.EmbeddingDims)
	v[0] = 1
	return v, nil
}
func (e *fakeEmbedder) EmbedQuery(context.Context, string) ([]float32, error) {
	return e.Embed(context.Background(), "")
}

func (e *fakeEmbedder) ChunkDocument(_ context.Context, prefix, body string) []string {
	return []string{prefix + body}
}

// queue runs jobs in order, honouring dedup keys, in place of worker.JobQueueService.
type queue struct {
	jobs []worker.QueuedJob
	keys map[string]bool
}

func TestSyncCrawlsStoresEmbedsAndPrunes(t *testing.T) {
	ctx := context.Background()
	gh := &fakeGitHub{limitOnce: true}
	for i := int64(1); i <= 250; i++ {
		gh.stars = append(gh.stars, i)
	}
	gh.owned = []int64{7, 1000} // 7 is also starred
	srv := httptest.NewServer(gh)
	defer srv.Close()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	q := &queue{keys: map[string]bool{}}
	embedder := &fakeEmbedder{}
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewRepoIngestService(RepoIngestDeps{
		Store: db,
		GitHub: github.New(func(context.Context) (string, error) { return "tok", nil },
			github.Options{BaseURL: srv.URL, Log: discard}),
		Embedder: embedder,
		Enqueue: func(_ context.Context, kind string, payload any, opts ...worker.Option) error {
			// Dedup keys are opaque here; key on kind+payload instead.
			raw, _ := json.Marshal(payload)
			key := kind + string(raw)
			if q.keys[key] {
				return nil
			}
			q.keys[key] = true
			q.jobs = append(q.jobs, worker.QueuedJob{Kind: kind, Payload: raw})
			return nil
		},
		Viewer: func() string { return "u1" },
		Log:    discard,
	})
	handlers := map[string]worker.JobHandler{KindList: svc.handleCrawlPage, KindEnrich: svc.handleReadmeEnrichment, KindEmbed: svc.handleRepoEmbedding}
	drain := func() (ran map[string]int) {
		ran = map[string]int{}
		for retries := 0; len(q.jobs) > 0; {
			job := q.jobs[0]
			q.jobs = q.jobs[1:]
			if err := handlers[job.Kind](ctx, job); err != nil {
				if retries++; retries > 5 {
					t.Fatalf("%s keeps failing: %v", job.Kind, err)
				}
				q.jobs = append(q.jobs, job) // given back (RetryIn or error)
				continue
			}
			ran[job.Kind]++
		}
		return ran
	}

	if err := svc.StartIngest(); err != nil {
		t.Fatal(err)
	}
	ran := drain()
	counts, err := db.RepoCounts(ctx, "u1", "fake")
	if err != nil {
		t.Fatal(err)
	}
	want := store.RepoCounts{Owned: 2, Starred: 250, Repos: 251, Enriched: 251, Embedded: 251}
	if counts != want {
		t.Fatalf("counts = %+v, want %+v", counts, want)
	}
	if ran[KindList] != 4 || ran[KindEnrich] != 251 || embedder.calls != 251 {
		t.Fatalf("ran = %v, embeds = %d", ran, embedder.calls)
	}
	// The WebView reads this list from the store, not from GitHub.
	owned, err := svc.List("owner", 500, 0)
	if err != nil || len(owned) != 2 {
		t.Fatalf("List(owner) = %d, %v; want 2", len(owned), err)
	}
	starred, err := svc.List("star", 500, 0)
	if err != nil || len(starred) != 250 {
		t.Fatalf("List(star) = %d, %v; want 250", len(starred), err)
	}
	if _, err := svc.List("nope", 10, 0); err == nil {
		t.Fatal("List with an unknown relation should fail")
	}
	status, err := svc.Status()
	if err != nil || status.Running {
		t.Fatalf("status = %+v, %v; want finished", status, err)
	}

	// Second sync: one repo unstarred, nothing pushed. Only list pages run;
	// no README is fetched again and nothing re-embeds.
	gh.mu.Lock()
	gh.stars = gh.stars[1:] // unstar repo 1
	readmesBefore := gh.readmeCalls
	gh.mu.Unlock()
	time.Sleep(2 * time.Millisecond) // new run id
	if err := svc.StartIngest(); err != nil {
		t.Fatal(err)
	}
	ran = drain()
	counts, _ = db.RepoCounts(ctx, "u1", "fake")
	want = store.RepoCounts{Owned: 2, Starred: 249, Repos: 250, Enriched: 250, Embedded: 250}
	if counts != want {
		t.Fatalf("after unstar counts = %+v, want %+v", counts, want)
	}
	if ran[KindEnrich] != 0 || gh.readmeCalls != readmesBefore || embedder.calls != 251 {
		t.Fatalf("second run re-fetched: ran=%v readmes=%d embeds=%d", ran, gh.readmeCalls-readmesBefore, embedder.calls)
	}
	if ids, _ := db.ReposWithoutEmbedding(ctx, "fake"); len(ids) != 0 {
		t.Fatalf("pruned repo left behind: %v", ids)
	}
}

func TestStubEmbedderStoresFixedVector(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.StartIngestRun(ctx, "u1", store.Star, "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveIngestPage(ctx, "u1", store.Star, "r1", 1, []store.Listed{{Repo: github.Repo{ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"}}}}); err != nil {
		t.Fatal(err)
	}
	svc := NewRepoIngestService(RepoIngestDeps{Store: db, Viewer: func() string { return "u1" }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := svc.handleRepoEmbedding(ctx, worker.QueuedJob{Kind: KindEmbed, Payload: json.RawMessage(`{"repoId":1}`)}); err != nil {
		t.Fatalf("stub embed: %v", err)
	}
	if ids, err := db.ReposWithoutEmbedding(ctx, "stub"); err != nil || len(ids) != 0 {
		t.Fatalf("stub should have embedded repo 1, still waiting: %v, %v", ids, err)
	}
	if hash, err := db.EmbeddingHash(ctx, 1, "stub"); err != nil || hash == "" {
		t.Fatalf("stored embedding hash = %q, %v", hash, err)
	}
}

// chunkingEmbedder is fakeEmbedder with a fixed number of chunks per document.
type chunkingEmbedder struct {
	fakeEmbedder
	chunks int
}

func (e *chunkingEmbedder) ChunkDocument(_ context.Context, prefix, body string) []string {
	out := make([]string, e.chunks)
	for i := range out {
		out[i] = fmt.Sprintf("%s%s#%d", prefix, body, i)
	}
	return out
}

// One document is stored as one row per chunk, all sharing its hash.
func TestEmbeddingStoresOneRowPerChunk(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.StartIngestRun(ctx, "u1", store.Star, "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveIngestPage(ctx, "u1", store.Star, "r1", 1, []store.Listed{{Repo: github.Repo{ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"}}}}); err != nil {
		t.Fatal(err)
	}
	embedder := &chunkingEmbedder{chunks: 3}
	svc := NewRepoIngestService(RepoIngestDeps{
		Store: db, Embedder: embedder, Viewer: func() string { return "u1" },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err := svc.handleRepoEmbedding(ctx, worker.QueuedJob{Kind: KindEmbed, Payload: json.RawMessage(`{"repoId":1}`)}); err != nil {
		t.Fatalf("chunked embed: %v", err)
	}
	var rows int
	var hash string
	if err := db.DB().QueryRow(`SELECT count(*), max(content_hash) FROM repo_embeddings WHERE repo_id = 1`).Scan(&rows, &hash); err != nil {
		t.Fatal(err)
	}
	if rows != 3 || hash == "" {
		t.Fatalf("stored %d chunks, hash %q; want 3 with the document hash", rows, hash)
	}
	if got, err := db.EmbeddingHash(ctx, 1, "fake"); err != nil || got != hash {
		t.Fatalf("chunk 0 hash = %q, %v; want %q", got, err, hash)
	}
}

// At launch: a recent full crawl gets a cheap latest refresh; a week-old one
// gets a full crawl (the only one that prunes).
func TestStartIngestAtLaunch(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var kinds []string
	svc := NewRepoIngestService(RepoIngestDeps{
		Store: db,
		Enqueue: func(_ context.Context, kind string, _ any, _ ...worker.Option) error {
			kinds = append(kinds, kind)
			return nil
		},
		Viewer: func() string { return "u1" },
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	finish := func(rel store.Relation) {
		run := string(rel)
		if err := db.StartIngestRun(ctx, "u1", rel, run); err != nil {
			t.Fatal(err)
		}
		if _, err := db.FinishIngestRun(ctx, "u1", rel, run); err != nil {
			t.Fatal(err)
		}
	}
	finish(store.Owner)
	finish(store.Star)

	StartIngestAtLaunch(svc)
	if len(kinds) != 2 || kinds[0] != KindLatest || kinds[1] != KindLatest {
		t.Fatalf("fresh launch queued %v, want two %s jobs", kinds, KindLatest)
	}

	kinds = nil
	old := time.Now().Add(-8 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if _, err := db.DB().ExecContext(ctx,
		`UPDATE ingest_progress SET finished_at = ? WHERE viewer = ?`, old, "u1"); err != nil {
		t.Fatal(err)
	}
	StartIngestAtLaunch(svc)
	if len(kinds) != 2 || kinds[0] != KindList || kinds[1] != KindList {
		t.Fatalf("week-old launch queued %v, want two %s jobs", kinds, KindList)
	}
}

// A latest refresh picks up a new star, stops at stars older than the last
// full crawl, and does not re-enqueue unchanged repos.
func TestLatestRefreshIsIncremental(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	gh := &fakeGitHub{stars: []int64{1}, owned: []int64{9}, starBase: base}
	srv := httptest.NewServer(gh)
	defer srv.Close()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// The repo we already know, from a finished full crawl.
	if err := db.StartIngestRun(ctx, "u1", store.Star, "full1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveIngestPage(ctx, "u1", store.Star, "full1", 1, []store.Listed{
		{Repo: github.Repo{ID: 1, FullName: "o/r1", Owner: github.Owner{Login: "o"}, PushedAt: ptrTime(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.FinishIngestRun(ctx, "u1", store.Star, "full1"); err != nil {
		t.Fatal(err)
	}
	if err := db.StartIngestRun(ctx, "u1", store.Owner, "full2"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.FinishIngestRun(ctx, "u1", store.Owner, "full2"); err != nil {
		t.Fatal(err)
	}
	// Pretend the crawl finished between the two stars (star 1 at base, star 2 at base+1h).
	since := base.Add(30 * time.Minute).UTC().Format(time.RFC3339)
	if _, err := db.DB().ExecContext(ctx,
		`UPDATE ingest_progress SET finished_at = ? WHERE viewer = ?`, since, "u1"); err != nil {
		t.Fatal(err)
	}

	gh.stars = append(gh.stars, 2) // a new star, one hour after the old one
	var jobs []worker.QueuedJob
	svc := NewRepoIngestService(RepoIngestDeps{
		Store: db,
		GitHub: github.New(func(context.Context) (string, error) { return "tok", nil },
			github.Options{BaseURL: srv.URL, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}),
		Embedder: &fakeEmbedder{},
		Enqueue: func(_ context.Context, kind string, payload any, _ ...worker.Option) error {
			raw, _ := json.Marshal(payload)
			jobs = append(jobs, worker.QueuedJob{Kind: kind, Payload: raw})
			return nil
		},
		Viewer: func() string { return "u1" },
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	job := LatestRefreshJob{Viewer: "u1", Relation: store.Star, Since: since, RefreshID: "2024-02-01", Page: 1}
	raw, _ := json.Marshal(job)
	if err := svc.handleLatestRefreshPage(ctx, worker.QueuedJob{Kind: KindLatest, Payload: raw}); err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Kind != KindEnrich {
		t.Fatalf("jobs = %v, want one %s for the new star only", kindsOf(jobs), KindEnrich)
	}
	var enrich SingleRepoJob
	if err := json.Unmarshal(jobs[0].Payload, &enrich); err != nil {
		t.Fatal(err)
	}
	if enrich.RepoID != 2 {
		t.Fatalf("enriched repo %d, want the new star 2", enrich.RepoID)
	}
	if repos, _ := db.ListRepos(ctx, "u1", store.Star, 10, 0); len(repos) != 2 {
		t.Fatalf("stored stars = %d, want 2", len(repos))
	}
}

func kindsOf(jobs []worker.QueuedJob) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.Kind
	}
	return out
}

func ptrTime(t time.Time) *time.Time { return &t }
