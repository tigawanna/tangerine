package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github"
)

func TestOpenMigratesOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	for range 2 { // reopening must be a no-op, not a second CREATE TABLE
		db, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var gooseVersion int
		if err := db.DB().QueryRowContext(ctx,
			`SELECT max(version_id) FROM goose_db_version WHERE is_applied = 1`).Scan(&gooseVersion); err != nil {
			t.Fatal(err)
		}
		if gooseVersion != 1 {
			t.Fatalf("goose version = %d, want 1", gooseVersion)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLastFinishedIngest(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	if finished, err := db.LastFinishedIngest(ctx, viewer, Owner); err != nil || !finished.IsZero() {
		t.Fatalf("never ingested = %v, %v; want zero", finished, err)
	}
	if err := db.StartIngestRun(ctx, viewer, Owner, "run1"); err != nil {
		t.Fatal(err)
	}
	if finished, err := db.LastFinishedIngest(ctx, viewer, Owner); err != nil || !finished.IsZero() {
		t.Fatalf("unfinished run = %v, %v; want zero", finished, err)
	}
	if _, err := db.FinishIngestRun(ctx, viewer, Owner, "run1"); err != nil {
		t.Fatal(err)
	}
	if finished, err := db.LastFinishedIngest(ctx, viewer, Owner); err != nil || time.Since(finished) > time.Minute {
		t.Fatalf("just finished = %v, %v; want now", finished, err)
	}
}

// A refresh upserts and links but never touches ingest_progress or prunes.
func TestSaveLatestReposDoesNotTouchIngestProgress(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	if err := db.StartIngestRun(ctx, viewer, Star, "full1"); err != nil {
		t.Fatal(err)
	}
	items := []Listed{{Repo: github.Repo{ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"}}}}
	if _, err := db.SaveLatestRepos(ctx, viewer, Star, "refresh1", items); err != nil {
		t.Fatal(err)
	}
	if run, err := db.CurrentIngestRun(ctx, viewer, Star); err != nil || run != "full1" {
		t.Fatalf("CurrentIngestRun = %q, %v; want full1 untouched", run, err)
	}
	repos, err := db.ListRepos(ctx, viewer, Star, 10, 0)
	if err != nil || len(repos) != 1 {
		t.Fatalf("ListRepos = %d, %v; want the refreshed repo", len(repos), err)
	}
}

func TestListReposOrdersByRelation(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	old := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := func(id int64, name string, pushed *time.Time) github.Repo {
		return github.Repo{
			ID: id, FullName: "o/" + name, Name: name,
			Owner: github.Owner{Login: "o"}, HTMLURL: "https://github.com/o/" + name,
			PushedAt: pushed,
		}
	}
	if err := db.StartIngestRun(ctx, "u1", Owner, "r1"); err != nil {
		t.Fatal(err)
	}
	items := []Listed{
		{Repo: repo(1, "old", &old)},
		{Repo: repo(2, "new", &recent)},
	}
	if _, err := db.SaveIngestPage(ctx, "u1", Owner, "r1", 1, items); err != nil {
		t.Fatal(err)
	}
	owned, err := db.ListRepos(ctx, "u1", Owner, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 2 || owned[0].FullName != "o/new" {
		t.Fatalf("owned order = %+v, want newest first", owned)
	}

	// Starred order uses starred_at instead of pushed_at; the same repos get
	// a second (star) link with the opposite recency.
	if err := db.StartIngestRun(ctx, "u1", Star, "r2"); err != nil {
		t.Fatal(err)
	}
	starred := []Listed{
		{Repo: repo(1, "old", &old), StarredAt: &recent},
		{Repo: repo(2, "new", &recent), StarredAt: &old},
	}
	if _, err := db.SaveIngestPage(ctx, "u1", Star, "r2", 1, starred); err != nil {
		t.Fatal(err)
	}
	stars, err := db.ListRepos(ctx, "u1", Star, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(stars) != 2 || stars[0].FullName != "o/old" {
		t.Fatalf("starred order = %+v, want most recently starred first", stars)
	}
}

// RepoCounts uses repeated named parameters, which sqlc renders as ?1/?2.
// This pins that the SQLite driver understands numbered placeholders.
func TestRepoCounts(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	if err := db.StartIngestRun(ctx, viewer, Owner, "r1"); err != nil {
		t.Fatal(err)
	}
	items := []Listed{
		{Repo: github.Repo{ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"}}},
		{Repo: github.Repo{ID: 2, FullName: "o/b", Owner: github.Owner{Login: "o"}}},
	}
	if _, err := db.SaveIngestPage(ctx, viewer, Owner, "r1", 1, items); err != nil {
		t.Fatal(err)
	}
	counts, err := db.RepoCounts(ctx, viewer, "model")
	if err != nil {
		t.Fatal(err)
	}
	if counts.Owned != 2 || counts.Repos != 2 || counts.Starred != 0 {
		t.Fatalf("counts = %+v, want 2 owned/2 repos/0 starred", counts)
	}
}

// SaveEmbedding goes through ext/vec's vec_f32(); make sure a vector survives
// the round trip, is comparable by cosine distance, and that a repo without
// one is reported as missing.
func TestSaveEmbedding(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	vector := make([]float32, EmbeddingDims)
	vector[0] = 1
	if err := db.SaveEmbedding(ctx, 1, "model", 0, "hash1", vector); err != nil {
		t.Fatal(err)
	}
	hash, err := db.EmbeddingHash(ctx, 1, "model")
	if err != nil || hash != "hash1" {
		t.Fatalf("EmbeddingHash = %q, %v; want hash1", hash, err)
	}
	// The stored BLOB must be the float32 vector the distance functions read.
	var distance float64
	if err := db.DB().QueryRowContext(ctx,
		`SELECT vec_distance_cosine(embedding, vec_f32(?)) FROM repo_embeddings WHERE repo_id = 1`,
		vectorJSON(vector)).Scan(&distance); err != nil {
		t.Fatal(err)
	}
	if distance != 0 {
		t.Fatalf("cosine distance to itself = %v, want 0", distance)
	}
	missing, err := db.ReposWithoutEmbedding(ctx, "model")
	if err != nil {
		t.Fatal(err)
	}
	// No repos rows exist, so only the embedding itself is checked here.
	if len(missing) != 0 {
		t.Fatalf("ReposWithoutEmbedding = %v, want none", missing)
	}
}

func TestEmbeddingRowsAndPurge(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	if _, err := db.SaveIngestPage(ctx, viewer, Owner, "r1", 1, []Listed{
		{Repo: github.Repo{ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"}}},
	}); err != nil {
		t.Fatal(err)
	}
	vector := make([]float32, EmbeddingDims)
	for i := range vector {
		vector[i] = float32(i) / float32(EmbeddingDims)
	}
	if err := db.SaveEmbedding(ctx, 1, "embeddinggemma-2", 0, "hash-a", vector); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveEmbedding(ctx, 1, "other-model", 0, "hash-b", vector); err != nil {
		t.Fatal(err)
	}

	summaries, err := db.EmbeddingModelSummaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 2 || summaries[0].Model != "embeddinggemma-2" || summaries[0].Rows != 1 {
		t.Fatalf("summaries = %+v", summaries)
	}

	all, err := db.EmbeddingRows(ctx, "", false, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 2 || len(all.Rows) != 2 || all.Rows[0].Dimensions != EmbeddingDims {
		t.Fatalf("all = %+v", all)
	}
	if all.Rows[0].Vector != nil {
		t.Fatal("vectors should be omitted unless asked for")
	}

	one, err := db.EmbeddingRows(ctx, "embeddinggemma-2", true, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if one.Total != 1 || len(one.Rows) != 1 || one.Rows[0].RepoFullName != "o/a" {
		t.Fatalf("one = %+v", one)
	}
	if len(one.Rows[0].Vector) != EmbeddingDims || one.Rows[0].Vector[1] != vector[1] {
		t.Fatalf("vector did not round-trip: %d dims", len(one.Rows[0].Vector))
	}

	deleted, err := db.DeleteEmbeddingModel(ctx, "embeddinggemma-2")
	if err != nil || deleted != 1 {
		t.Fatalf("deleted = %d, %v; want 1", deleted, err)
	}
	remaining, err := db.EmbeddingRows(ctx, "", false, 50, 0)
	if err != nil || remaining.Total != 1 {
		t.Fatalf("remaining = %+v, %v", remaining, err)
	}
}

// RepoDetail reads one repo with its README, and RelatedRepos ranks the
// viewer's starred repos by cosine similarity of their embeddings.
func TestRepoDetailAndRelatedRepos(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	starredAt := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	description := "a tiny repo"
	if err := db.StartIngestRun(ctx, viewer, Star, "r1"); err != nil {
		t.Fatal(err)
	}
	items := []Listed{
		{Repo: github.Repo{
			ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"},
			Description: &description, Topics: []string{"go", "sqlite"},
			HTMLURL: "https://github.com/o/a", StargazersCount: 7,
		}, StarredAt: &starredAt},
		{Repo: github.Repo{ID: 2, FullName: "o/b", Owner: github.Owner{Login: "o"}}},
		{Repo: github.Repo{ID: 3, FullName: "o/c", Owner: github.Owner{Login: "o"}}},
	}
	if _, err := db.SaveIngestPage(ctx, viewer, Star, "r1", 1, items); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveReadme(ctx, 1, github.Readme{Text: "# A\nhello", ETag: "e1"}, nil); err != nil {
		t.Fatal(err)
	}

	detail, err := db.RepoDetail(ctx, viewer, "o/a")
	if err != nil {
		t.Fatal(err)
	}
	if detail.FullName != "o/a" || detail.Stars != 7 || len(detail.Topics) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Readme == nil || *detail.Readme != "# A\nhello" || !detail.HasReadme {
		t.Fatalf("readme = %v, has = %v", detail.Readme, detail.HasReadme)
	}
	if detail.StarredAt == nil || detail.Description == nil || *detail.Description != description {
		t.Fatalf("detail metadata = %+v", detail)
	}
	// The repo is in viewer's library, not everyone's.
	if _, err := db.RepoDetail(ctx, "u2", "o/a"); !errors.Is(err, ErrNoRepo) {
		t.Fatalf("other viewer err = %v, want ErrNoRepo", err)
	}

	// Repo 2 points almost the same way as 1; repo 3 is orthogonal; repo 4 is
	// owned only, to prove the related list is not starred-only.
	if _, err := db.SaveIngestPage(ctx, viewer, Owner, "r2", 1, []Listed{
		{Repo: github.Repo{ID: 4, FullName: "o/d", Owner: github.Owner{Login: "o"}}},
	}); err != nil {
		t.Fatal(err)
	}
	near := make([]float32, EmbeddingDims)
	near[0] = 0.9
	near[1] = 0.1
	owned := make([]float32, EmbeddingDims)
	owned[0] = 0.7
	owned[1] = 0.3
	orthogonal := make([]float32, EmbeddingDims)
	orthogonal[1] = 1
	same := make([]float32, EmbeddingDims)
	same[0] = 1
	for id, vector := range map[int64][]float32{1: same, 2: near, 3: orthogonal, 4: owned} {
		if err := db.SaveEmbedding(ctx, id, "model", 0, "h", vector); err != nil {
			t.Fatal(err)
		}
	}
	related, err := db.RelatedRepos(ctx, viewer, 1, "model", 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(related) != 3 || related[0].Repo.ID != 2 || related[0].Similarity <= related[1].Similarity {
		t.Fatalf("related = %+v, want repo 2 first", related)
	}
	// Repo 4 is owned, not starred: it is included, with no starred date.
	if related[1].Repo.ID != 4 || related[1].Repo.StarredAt != nil {
		t.Fatalf("related[1] = %+v, want owned-only repo 4", related[1].Repo)
	}
	// A repo without a vector has nothing to compare against.
	empty, err := db.RelatedRepos(ctx, viewer, 99, "model", 8)
	if err != nil || len(empty) != 0 {
		t.Fatalf("related for unembedded = %+v, %v; want empty", empty, err)
	}
}

// SearchRepos ranks the viewer's embedded repos against a query vector, keeps
// a repo linked by both relations to one row, and honours the relation filter.
func TestSearchRepos(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	starredAt := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	// Repo 1 is owned, 2 starred, 3 both.
	if _, err := db.SaveIngestPage(ctx, viewer, Owner, "r1", 1, []Listed{
		{Repo: github.Repo{ID: 1, FullName: "o/one", Owner: github.Owner{Login: "o"}}},
		{Repo: github.Repo{ID: 3, FullName: "o/three", Owner: github.Owner{Login: "o"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveIngestPage(ctx, viewer, Star, "r2", 1, []Listed{
		{Repo: github.Repo{ID: 2, FullName: "o/two", Owner: github.Owner{Login: "o"}}, StarredAt: &starredAt},
		{Repo: github.Repo{ID: 3, FullName: "o/three", Owner: github.Owner{Login: "o"}}, StarredAt: &starredAt},
	}); err != nil {
		t.Fatal(err)
	}

	// Query points along the first axis: 1 is identical, 2 is nearby, 3 is
	// orthogonal to it.
	query := make([]float32, EmbeddingDims)
	query[0] = 1
	near := make([]float32, EmbeddingDims)
	near[0], near[1] = 0.9, 0.1
	orthogonal := make([]float32, EmbeddingDims)
	orthogonal[1] = 1
	for id, vector := range map[int64][]float32{1: query, 2: near, 3: orthogonal} {
		if err := db.SaveEmbedding(ctx, id, "model", 0, "h", vector); err != nil {
			t.Fatal(err)
		}
	}

	all, err := db.SearchRepos(ctx, viewer, "model", "", query, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].Repo.ID != 1 || all[1].Repo.ID != 2 || all[2].Repo.ID != 3 {
		t.Fatalf("all = %+v, want 1, 2, 3", all)
	}
	if all[0].Similarity < 0.99 || all[2].Similarity > all[1].Similarity {
		t.Fatalf("similarities = %+v", all)
	}
	// Repo 3 is both owned and starred: one row, and the star link wins.
	if all[2].Repo.StarredAt == nil {
		t.Fatalf("repo 3 should be marked starred: %+v", all[2].Repo)
	}

	starred, err := db.SearchRepos(ctx, viewer, "model", Star, query, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(starred) != 2 || starred[0].Repo.ID != 2 || starred[1].Repo.ID != 3 {
		t.Fatalf("starred = %+v, want 2, 3", starred)
	}

	owned, err := db.SearchRepos(ctx, viewer, "model", Owner, query, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 2 || owned[0].Repo.ID != 1 || owned[1].Repo.ID != 3 {
		t.Fatalf("owned = %+v, want 1, 3", owned)
	}

	// Another viewer is not linked to anything, and a wrong-width vector is
	// a programming error, not an empty result.
	if other, err := db.SearchRepos(ctx, "u2", "model", "", query, 10); err != nil || len(other) != 0 {
		t.Fatalf("other viewer = %+v, %v; want empty", other, err)
	}
	if _, err := db.SearchRepos(ctx, viewer, "model", "", []float32{1}, 10); err == nil {
		t.Fatal("short query vector should fail")
	}
}

// A manual star mirrors to both relations, and a deleted repo leaves no rows.
func TestSetRepoStarredAndDeleteRepo(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const viewer = "u1"
	items := []Listed{{Repo: github.Repo{ID: 1, FullName: "o/a", Owner: github.Owner{Login: "o"}}}}
	if _, err := db.SaveLatestRepos(ctx, viewer, Owner, "run1", items); err != nil {
		t.Fatal(err)
	}
	if err := db.SetRepoStarred(ctx, viewer, "o/a", true); err != nil {
		t.Fatal(err)
	}

	owned, err := db.ListRepos(ctx, viewer, Owner, 10, 0)
	if err != nil || len(owned) != 1 || !owned[0].ViewerOwns || !owned[0].ViewerStarred {
		t.Fatalf("owned = %+v, %v; want one repo owned and starred", owned, err)
	}
	starred, err := db.ListRepos(ctx, viewer, Star, 10, 0)
	if err != nil || len(starred) != 1 || starred[0].FullName != "o/a" {
		t.Fatalf("starred = %+v, %v; want o/a", starred, err)
	}

	// An edit mirrors description/homepage/topics, and the detail page sees
	// the owner link it needs for its options dialog.
	if err := db.UpdateRepoMeta(ctx, "o/a", "new description", "https://a.dev", []string{"go", "sqlite"}); err != nil {
		t.Fatal(err)
	}
	detail, err := db.RepoDetail(ctx, viewer, "o/a")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Description == nil || *detail.Description != "new description" ||
		detail.Homepage == nil || *detail.Homepage != "https://a.dev" ||
		len(detail.Topics) != 2 || !detail.ViewerOwns {
		t.Fatalf("detail = %+v; want the edited fields and ViewerOwns", detail)
	}

	if err := db.UpdateRepoPrivate(ctx, "o/a", true); err != nil {
		t.Fatal(err)
	}
	if detail, err = db.RepoDetail(ctx, viewer, "o/a"); err != nil || !detail.Private {
		t.Fatalf("detail after making private = %+v, %v; want Private", detail, err)
	}

	if err := db.SetRepoStarred(ctx, viewer, "o/a", false); err != nil {
		t.Fatal(err)
	}
	if starred, err = db.ListRepos(ctx, viewer, Star, 10, 0); err != nil || len(starred) != 0 {
		t.Fatalf("starred after unstar = %+v, %v; want none", starred, err)
	}

	if err := db.DeleteRepo(ctx, "o/a"); err != nil {
		t.Fatal(err)
	}
	if owned, err = db.ListRepos(ctx, viewer, Owner, 10, 0); err != nil || len(owned) != 0 {
		t.Fatalf("owned after delete = %+v, %v; want none", owned, err)
	}
	// Deleting again is a no-op, not an error: the caller already succeeded.
	if err := db.DeleteRepo(ctx, "o/a"); err != nil {
		t.Fatalf("second delete = %v, want nil", err)
	}
}
