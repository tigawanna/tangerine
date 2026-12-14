package store

import (
	"context"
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
		var version int
		if err := db.DB().QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version != 2 {
			t.Fatalf("user_version = %d, want 2", version)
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
