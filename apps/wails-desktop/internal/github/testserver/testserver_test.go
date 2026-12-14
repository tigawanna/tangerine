package testserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func writeCapture(t *testing.T, pages []capturedPageMeta, readmes []capturedReadmeMeta) string {
	t.Helper()
	dir := t.TempDir()
	for _, p := range pages {
		body := `[{"id":1,"full_name":"a/b"}]`
		if p.Relation == "starred" {
			body = `[{"starred_at":"2024-01-01T00:00:00Z","repo":{"id":1}}]`
		}
		if err := os.WriteFile(filepath.Join(dir, p.File), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range readmes {
		body := "# Hello\n"
		if r.Status != http.StatusOK {
			body = `{"message":"Not Found"}`
		}
		if err := os.WriteFile(filepath.Join(dir, r.File), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(manifest{Pages: pages, Readmes: readmes})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, manifestFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func request(t *testing.T, h http.Handler, path, etag string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestReplay(t *testing.T) {
	dir := writeCapture(t,
		[]capturedPageMeta{
			{
				Relation: "owned", Page: 1, Status: http.StatusOK,
				Headers: responseHeaders{
					Link:               `<https://api.github.com/user/repos?page=2>; rel="next"`,
					ETag:               `"v1"`,
					RatelimitRemaining: "4999",
					RatelimitReset:     "1797183623",
				},
				File: "owned-page-001.json", Items: 1,
			},
			{
				Relation: "starred", Page: 1, Status: http.StatusOK,
				File: "starred-page-001.json", Items: 1,
			},
		},
		[]capturedReadmeMeta{
			{
				FullName: "a/b", Status: http.StatusOK,
				Headers: responseHeaders{ETag: `"r1"`},
				File:    "readme-0001.txt",
			},
			{
				FullName: "a/empty", Status: http.StatusNotFound,
				File: "readme-0002.txt",
			},
		},
	)

	r, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Len() != 4 {
		t.Fatalf("Len = %d, want 4", r.Len())
	}
	h := r.Handler()

	t.Run("owned page replays body and headers", func(t *testing.T) {
		w := request(t, h, "/user/repos?per_page=100&page=1&affiliation=owner&sort=full_name", "")
		if w.Code != http.StatusOK || w.Body.String() != `[{"id":1,"full_name":"a/b"}]` {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		if got := w.Header().Get("Link"); got == "" {
			t.Fatal("Link header missing")
		}
		if got := w.Header().Get("ETag"); got != `"v1"` {
			t.Fatalf("ETag = %q", got)
		}
		if got := w.Header().Get("X-RateLimit-Remaining"); got != "4999" {
			t.Fatalf("remaining = %q", got)
		}
	})

	t.Run("default page is 1", func(t *testing.T) {
		if w := request(t, h, "/user/repos", ""); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
	})

	t.Run("star page", func(t *testing.T) {
		if w := request(t, h, "/user/starred?page=1", ""); w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
	})

	t.Run("uncaptured page ends pagination", func(t *testing.T) {
		w := request(t, h, "/user/repos?page=2", "")
		if w.Code != http.StatusOK || w.Body.String() != "[]" {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("conditional get is free", func(t *testing.T) {
		if w := request(t, h, "/user/repos?page=1", `"v1"`); w.Code != http.StatusNotModified {
			t.Fatalf("status = %d, want 304", w.Code)
		}
	})

	t.Run("readme body and etag", func(t *testing.T) {
		w := request(t, h, "/repos/a/b/readme", "")
		if w.Code != http.StatusOK || w.Body.String() != "# Hello\n" {
			t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
		}
		if got := w.Header().Get("ETag"); got != `"r1"` {
			t.Fatalf("ETag = %q", got)
		}
	})

	t.Run("readme conditional get is free", func(t *testing.T) {
		if w := request(t, h, "/repos/a/b/readme", `"r1"`); w.Code != http.StatusNotModified {
			t.Fatalf("status = %d, want 304", w.Code)
		}
	})

	t.Run("captured 404 stays a 404", func(t *testing.T) {
		if w := request(t, h, "/repos/a/empty/readme", ""); w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})

	t.Run("uncaptured readme is missing", func(t *testing.T) {
		if w := request(t, h, "/repos/x/y/readme", ""); w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})

	t.Run("one-shot rate limit then normal", func(t *testing.T) {
		r.ForceRateLimit("7")
		if w := request(t, h, "/user/repos?page=1", ""); w.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429", w.Code)
		} else if got := w.Header().Get("Retry-After"); got != "7" {
			t.Fatalf("Retry-After = %q", got)
		}
		if w := request(t, h, "/user/repos?page=1", ""); w.Code != http.StatusOK {
			t.Fatalf("next status = %d, want 200", w.Code)
		}
	})

	t.Run("one-shot unauthorized then normal", func(t *testing.T) {
		r.ForceUnauthorized()
		if w := request(t, h, "/user/repos?page=1", ""); w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
		if w := request(t, h, "/user/repos?page=1", ""); w.Code != http.StatusOK {
			t.Fatalf("next status = %d, want 200", w.Code)
		}
	})

	t.Run("bad page and unknown path", func(t *testing.T) {
		if w := request(t, h, "/user/repos?page=nope", ""); w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
		if w := request(t, h, "/nope", ""); w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})
}
