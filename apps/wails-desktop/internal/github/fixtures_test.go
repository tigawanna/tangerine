package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/github/testserver"
)

// capturedServer skips when the local capture is absent (it is git-ignored;
// regenerate with `pnpm github:fixtures`).
func capturedServer(t *testing.T) *testserver.Server {
	t.Helper()
	dir := filepath.Join("testdata", "capture")
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); errors.Is(err, os.ErrNotExist) {
		t.Skip("no capture present; run `pnpm github:fixtures`")
	}
	srv, err := testserver.Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return srv
}

func capturedClient(t *testing.T, tokens TokenSource) *Client {
	t.Helper()
	return New(tokens, Options{
		BaseURL: capturedServer(t).URL,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

type capturedReadme struct {
	FullName string `json:"fullName"`
	Status   int    `json:"status"`
	Headers  struct {
		ETag string `json:"etag"`
	} `json:"headers"`
}

type captureInfo struct {
	Owned   int              `json:"ownedRepos"`
	Starred int              `json:"starredRepos"`
	Readmes []capturedReadme `json:"readmes"`
}

func readCaptureInfo(t *testing.T) captureInfo {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "capture", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var info captureInfo
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatal(err)
	}
	return info
}

// The real client walks every captured page without network access.
func TestCapturedPaging(t *testing.T) {
	client := capturedClient(t, func(context.Context) (string, error) { return "tok", nil })
	info := readCaptureInfo(t)
	wantOwned, wantStarred := info.Owned, info.Starred
	ctx := context.Background()

	var owned, starred int
	for page := 1; page <= 100; page++ {
		p, err := client.ListOwned(ctx, page)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Items) > PageSize {
			t.Fatalf("page %d has %d items", page, len(p.Items))
		}
		owned += len(p.Items)
		if !p.HasNext {
			break
		}
	}
	for page := 1; page <= 100; page++ {
		p, err := client.ListStarred(ctx, page)
		if err != nil {
			t.Fatal(err)
		}
		starred += len(p.Items)
		if !p.HasNext {
			break
		}
	}

	if owned != wantOwned || starred != wantStarred {
		t.Fatalf("paged %d owned + %d starred, want %d + %d", owned, starred, wantOwned, wantStarred)
	}
}

// A long wait is handed back to the caller, exactly as repoingest expects.
func TestCapturedLongWaitIsHandedBack(t *testing.T) {
	srv := capturedServer(t)
	client := New(func(context.Context) (string, error) { return "tok", nil }, Options{
		BaseURL: srv.URL,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	srv.Replay.ForceRateLimit("3600")

	_, err := client.ListOwned(context.Background(), 1)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v, want *RateLimitError", err)
	}
	if until, _ := client.BlockedUntil(); until.IsZero() {
		t.Fatal("BlockedUntil should report the wait")
	}
}

// A 401 drops the cached token and asks the source once more.
func TestCapturedUnauthorizedRefreshesToken(t *testing.T) {
	srv := capturedServer(t)
	issued := 0
	client := New(func(context.Context) (string, error) {
		issued++
		return fmt.Sprintf("tok%d", issued), nil
	}, Options{
		BaseURL: srv.URL,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	srv.Replay.ForceUnauthorized()

	if _, err := client.ListOwned(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if issued != 2 {
		t.Fatalf("tokens issued = %d, want 2", issued)
	}
}

// A captured 200 README comes back as text + ETag; the second call is a free 304.
func TestCapturedReadmeAndConditionalGet(t *testing.T) {
	client := capturedClient(t, func(context.Context) (string, error) { return "tok", nil })
	var target *capturedReadme
	for _, r := range readCaptureInfo(t).Readmes {
		if r.Status == 200 && r.Headers.ETag != "" {
			target = &r
			break
		}
	}
	if target == nil {
		t.Skip("no 200 README with an ETag in the capture")
	}

	ctx := context.Background()
	first, err := client.GetReadme(ctx, target.FullName, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.Text == "" || first.ETag == "" || first.NotModified || first.Missing {
		t.Fatalf("fresh readme = %+v", first)
	}
	second, err := client.GetReadme(ctx, target.FullName, first.ETag)
	if err != nil {
		t.Fatal(err)
	}
	if !second.NotModified || second.Text != "" {
		t.Fatalf("conditional readme = %+v", second)
	}
}

// A captured 404/409 becomes Readme{Missing: true}, never an error.
func TestCapturedMissingReadme(t *testing.T) {
	client := capturedClient(t, func(context.Context) (string, error) { return "tok", nil })
	var target *capturedReadme
	for _, r := range readCaptureInfo(t).Readmes {
		if r.Status == 404 || r.Status == 409 {
			target = &r
			break
		}
	}
	if target == nil {
		t.Skip("no missing README in the capture")
	}

	readme, err := client.GetReadme(context.Background(), target.FullName, "")
	if err != nil {
		t.Fatal(err)
	}
	if !readme.Missing {
		t.Fatalf("missing readme = %+v", readme)
	}
}
