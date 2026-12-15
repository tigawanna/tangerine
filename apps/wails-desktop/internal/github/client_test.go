package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock advances only when the client sleeps.
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	slept []time.Duration
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slept = append(c.slept, d)
	c.now = c.now.Add(d)
	return nil
}

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *fakeClock) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0)}
	c := New(func(context.Context) (string, error) { return "tok", nil }, Options{
		BaseURL: srv.URL,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:     clock.Now,
		Sleep:   clock.Sleep,
	})
	return c, clock
}

func TestRetryAfterIsHonoured(t *testing.T) {
	calls := 0
	c, clock := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `[]`)
	})
	if _, err := c.ListOwned(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(clock.slept) != 1 || clock.slept[0] != 7*time.Second {
		t.Fatalf("calls=%d slept=%v, want 2 calls and one 7s sleep", calls, clock.slept)
	}
}

func TestSpentBudgetWaitsForReset(t *testing.T) {
	calls := 0
	var c *Client
	var clock *fakeClock
	c, clock = newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.Header().Set("X-Ratelimit-Reset", fmt.Sprint(clock.Now().Add(90*time.Second).Unix()))
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
			return
		}
		fmt.Fprint(w, `[]`)
	})
	if _, err := c.ListOwned(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if len(clock.slept) != 1 || clock.slept[0] != 91*time.Second {
		t.Fatalf("slept=%v, want 91s (reset + 1s)", clock.slept)
	}
}

func TestNoHintBacksOffIncrementally(t *testing.T) {
	calls := 0
	c, clock := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `[]`)
	})
	if _, err := c.ListOwned(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Minute, 2 * time.Minute}
	if fmt.Sprint(clock.slept) != fmt.Sprint(want) {
		t.Fatalf("slept=%v, want %v", clock.slept, want)
	}
	// A success resets the backoff.
	calls = 0
	clock.slept = nil
	if _, err := c.ListOwned(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if clock.slept[0] != time.Minute {
		t.Fatalf("after success slept=%v, want to start again at 1m", clock.slept)
	}
}

func TestLongWaitIsHandedBack(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, err := c.ListOwned(context.Background(), 1)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v, want *RateLimitError", err)
	}
	if until, _ := c.BlockedUntil(); until.IsZero() {
		t.Fatal("BlockedUntil should report the wait")
	}
}

func TestPlainForbiddenDoesNotLoop(t *testing.T) {
	calls := 0
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"Resource not accessible by integration"}`)
	})
	_, err := c.ListOwned(context.Background(), 1)
	var se *StatusError
	if !errors.As(err, &se) || calls != 1 {
		t.Fatalf("err=%v calls=%d, want one StatusError", err, calls)
	}
}

func TestUnauthorizedRefreshesTokenOnce(t *testing.T) {
	issued := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok2" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `[]`)
	}))
	defer srv.Close()
	c := New(func(context.Context) (string, error) {
		issued++
		return fmt.Sprintf("tok%d", issued), nil
	}, Options{BaseURL: srv.URL, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if _, err := c.ListOwned(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if issued != 2 {
		t.Fatalf("tokens issued = %d, want 2", issued)
	}
}

func TestPagingAndStars(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github.star+json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if r.URL.Query().Get("page") == "1" {
			w.Header().Set("Link", `<https://api.github.com/user/starred?page=2>; rel="next"`)
		}
		fmt.Fprint(w, `[{"starred_at":"2024-01-02T03:04:05Z","repo":{"id":9,"full_name":"a/b","owner":{"login":"a"}}}]`)
	})
	page, err := c.ListStarred(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !page.HasNext || len(page.Items) != 1 || page.Items[0].Repo.FullName != "a/b" || page.Items[0].StarredAt.Year() != 2024 {
		t.Fatalf("page 1 = %+v", page)
	}
	page, err = c.ListStarred(context.Background(), 2)
	if err != nil || page.HasNext {
		t.Fatalf("page 2 hasNext=%v err=%v", page.HasNext, err)
	}
}

func TestReadme(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/a/b/readme":
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			fmt.Fprint(w, "# Hello")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ctx := context.Background()
	got, err := c.GetReadme(ctx, "a/b", "")
	if err != nil || got.Text != "# Hello" || got.ETag != `"v1"` {
		t.Fatalf("fresh = %+v, %v", got, err)
	}
	if got, err = c.GetReadme(ctx, "a/b", `"v1"`); err != nil || !got.NotModified {
		t.Fatalf("cached = %+v, %v", got, err)
	}
	if got, err = c.GetReadme(ctx, "a/none", ""); err != nil || !got.Missing {
		t.Fatalf("missing = %+v, %v", got, err)
	}
}

func TestRepoActionsUseMethodAndPath(t *testing.T) {
	var calls []string
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/repos/o/private" {
			w.Header().Set("X-Accepted-OAuth-Scopes", "delete_repo")
			w.Header().Set("X-OAuth-Scopes", "repo, read:user")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Must have admin rights to Repository."}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	ctx := context.Background()
	if err := c.StarRepo(ctx, "o/a"); err != nil {
		t.Fatal(err)
	}
	if err := c.UnstarRepo(ctx, "o/a"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteRepo(ctx, "o/a"); err != nil {
		t.Fatal(err)
	}
	want := "PUT /user/starred/o/a, DELETE /user/starred/o/a, DELETE /repos/o/a"
	if got := strings.Join(calls, ", "); got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}

	// A 403 that names delete_repo but was not granted it is the sign-in-again case.
	err := c.DeleteRepo(ctx, "o/private")
	if err == nil || !NeedsScope(err, "delete_repo") {
		t.Fatalf("err = %v, want a delete_repo scope error", err)
	}
	if NeedsScope(err, "repo") {
		t.Fatal("repo was granted, NeedsScope(repo) must be false")
	}
	if NeedsScope(errors.New("plain"), "delete_repo") {
		t.Fatal("a non-StatusError must not report a missing scope")
	}
}

func TestUpdateRepoPatchesJSON(t *testing.T) {
	var method, path, contentType string
	var body map[string]any
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method, path, contentType = r.Method, r.URL.Path, r.Header.Get("Content-Type")
		body = nil // decode into a fresh map: Decode merges into a non-nil one
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
	})
	ctx := context.Background()
	err := c.UpdateRepo(ctx, "o/a", RepoUpdate{
		Description: "new description",
		Homepage:    "https://example.com",
		Topics:      []string{"go", "sqlite"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPatch || path != "/repos/o/a" || contentType != "application/json" {
		t.Fatalf("request = %s %s %s, want PATCH /repos/o/a application/json", method, path, contentType)
	}
	if body["description"] != "new description" || body["homepage"] != "https://example.com" {
		t.Fatalf("body = %v", body)
	}
	if topics, ok := body["topics"].([]any); !ok || len(topics) != 2 || topics[0] != "go" {
		t.Fatalf("topics = %v, want [go sqlite]", body["topics"])
	}

	// Clearing topics must send [] (not null): GitHub rejects null.
	if err := c.UpdateRepo(ctx, "o/a", RepoUpdate{}); err != nil {
		t.Fatal(err)
	}
	if topics, ok := body["topics"].([]any); !ok || len(topics) != 0 {
		t.Fatalf("cleared topics = %v, want []", body["topics"])
	}

	// A visibility change carries only private, or it would clear the rest.
	if err := c.SetRepoPrivate(ctx, "o/a", true); err != nil {
		t.Fatal(err)
	}
	if body["private"] != true {
		t.Fatalf("private = %v, want true", body["private"])
	}
	if _, ok := body["description"]; ok {
		t.Fatalf("visibility patch = %v, want only private", body)
	}
}
