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
		if version != 1 {
			t.Fatalf("user_version = %d, want 1", version)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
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
	if err := db.StartRun(ctx, "u1", Owner, "r1"); err != nil {
		t.Fatal(err)
	}
	items := []Listed{
		{Repo: repo(1, "old", &old)},
		{Repo: repo(2, "new", &recent)},
	}
	if _, err := db.SavePage(ctx, "u1", Owner, "r1", 1, items); err != nil {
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
	if err := db.StartRun(ctx, "u1", Star, "r2"); err != nil {
		t.Fatal(err)
	}
	starred := []Listed{
		{Repo: repo(1, "old", &old), StarredAt: &recent},
		{Repo: repo(2, "new", &recent), StarredAt: &old},
	}
	if _, err := db.SavePage(ctx, "u1", Star, "r2", 1, starred); err != nil {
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
