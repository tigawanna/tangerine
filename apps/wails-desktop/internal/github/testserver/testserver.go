// Package testserver replays captured GitHub responses over HTTP so the
// github client and repoingest can be tested without touching the network.
//
// The capture in internal/github/testdata/capture is produced by
// apps/wails-desktop/scripts/capture-github-fixtures.mts. Point the client at
// the replay with github.Options{BaseURL: srv.URL}; that is the only change
// needed — every request path is identical to the real GitHub REST calls.
package testserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	manifestFile = "manifest.json"
	defaultPage  = 1
)

// responseHeaders are the captured headers the client actually reads.
type responseHeaders struct {
	Link               string `json:"link"`
	ETag               string `json:"etag"`
	RatelimitRemaining string `json:"ratelimitRemaining"`
	RatelimitReset     string `json:"ratelimitReset"`
}

// capturedPageMeta is one entry of the capture's manifest.json.
type capturedPageMeta struct {
	Relation string          `json:"relation"`
	Page     int             `json:"page"`
	Status   int             `json:"status"`
	Headers  responseHeaders `json:"headers"`
	File     string          `json:"file"`
	Items    int             `json:"items"`
}

// capturedReadmeMeta is one README entry of the capture's manifest.json.
type capturedReadmeMeta struct {
	FullName string          `json:"fullName"`
	Status   int             `json:"status"`
	Headers  responseHeaders `json:"headers"`
	File     string          `json:"file"`
}

type manifest struct {
	Pages   []capturedPageMeta   `json:"pages"`
	Readmes []capturedReadmeMeta `json:"readmes"`
}

type capturedPage struct {
	body []byte
	meta capturedPageMeta
}

type capturedReadme struct {
	body []byte
	meta capturedReadmeMeta
}

// Replay holds a capture in memory. It is safe for concurrent use; requests
// are served one at a time by net/http anyway, but the one-shot controls may
// be set from a test goroutine.
type Replay struct {
	mu       sync.Mutex
	pages    map[string]capturedPage   // "owned:1", "starred:2", …
	readmes  map[string]capturedReadme // "owner/name" -> README response
	rateNext string                    // non-empty => next request is a 429
	authNext bool                      // next request is a 401
}

// Load reads a capture directory (manifest.json plus its page bodies).
func Load(dir string) (*Replay, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		return nil, fmt.Errorf("testserver: manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("testserver: decode manifest: %w", err)
	}

	r := &Replay{
		pages:   make(map[string]capturedPage, len(m.Pages)),
		readmes: make(map[string]capturedReadme, len(m.Readmes)),
	}
	for _, meta := range m.Pages {
		body, err := os.ReadFile(filepath.Join(dir, meta.File))
		if err != nil {
			return nil, fmt.Errorf("testserver: %s: %w", meta.File, err)
		}
		if meta.Status == 0 {
			meta.Status = http.StatusOK
		}
		r.pages[key(meta.Relation, meta.Page)] = capturedPage{body: body, meta: meta}
	}
	for _, meta := range m.Readmes {
		body, err := os.ReadFile(filepath.Join(dir, meta.File))
		if err != nil {
			return nil, fmt.Errorf("testserver: %s: %w", meta.File, err)
		}
		if meta.Status == 0 {
			meta.Status = http.StatusOK
		}
		r.readmes[meta.FullName] = capturedReadme{body: body, meta: meta}
	}
	return r, nil
}

// Len is how many captured responses the directory contains.
func (r *Replay) Len() int {
	return len(r.pages) + len(r.readmes)
}

func key(relation string, page int) string {
	return fmt.Sprintf("%s:%d", relation, page)
}

// ForceRateLimit makes the next request answer 429. retryAfter may be empty
// to make the client fall back to its own backoff.
func (r *Replay) ForceRateLimit(retryAfter string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rateNext, r.authNext = retryAfter, false
}

// ForceUnauthorized makes the next request answer 401, exercising the
// client's one-shot token refresh.
func (r *Replay) ForceUnauthorized() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rateNext, r.authNext = "", true
}

// Handler serves the captured pages. It answers GET /user/repos and
// GET /user/starred, keyed by the page query param, replaying the captured
// Link/ETag/rate-limit headers. A page that was not captured returns an empty
// array, which ends pagination in the client.
func (r *Replay) Handler() http.Handler {
	return http.HandlerFunc(r.serve)
}

func (r *Replay) serve(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.mu.Lock()
	retryAfter, rateNext := r.rateNext, r.rateNext != ""
	authNext := r.authNext
	r.rateNext, r.authNext = "", false
	r.mu.Unlock()

	if rateNext {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if authNext {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	// READMEs are raw text (or a 404/409 error body). A conditional GET that
	// matches the captured ETag is free, just like GitHub's 304.
	if fullName, ok := readmeFullName(req.URL.Path); ok {
		captured, ok := r.readmes[fullName]
		if !ok {
			http.NotFound(w, req) // github.ErrNotFound -> Readme{Missing: true}
			return
		}
		setHeaders(w, captured.meta.Headers)
		if match := req.Header.Get("If-None-Match"); match != "" && match == captured.meta.Headers.ETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.WriteHeader(captured.meta.Status)
		_, _ = w.Write(captured.body)
		return
	}

	relation, ok := relationFor(req.URL.Path)
	if !ok {
		http.NotFound(w, req)
		return
	}
	page, err := pageNumber(req.URL.Query().Get("page"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	captured, ok := r.pages[key(relation, page)]
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
		return
	}

	h := captured.meta.Headers
	w.Header().Set("Content-Type", "application/json")
	setHeaders(w, h)
	if match := req.Header.Get("If-None-Match"); match != "" && match == h.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.WriteHeader(captured.meta.Status)
	_, _ = w.Write(captured.body)
}

func setHeaders(w http.ResponseWriter, h responseHeaders) {
	if h.Link != "" {
		w.Header().Set("Link", h.Link)
	}
	if h.ETag != "" {
		w.Header().Set("ETag", h.ETag)
	}
	if h.RatelimitRemaining != "" {
		w.Header().Set("X-RateLimit-Remaining", h.RatelimitRemaining)
	}
	if h.RatelimitReset != "" {
		w.Header().Set("X-RateLimit-Reset", h.RatelimitReset)
	}
}

// readmeFullName extracts "owner/name" from "/repos/owner/name/readme".
func readmeFullName(p string) (string, bool) {
	const prefix, suffix = "/repos/", "/readme"
	if !strings.HasPrefix(p, prefix) || !strings.HasSuffix(p, suffix) {
		return "", false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(p, prefix), suffix)
	return name, name != ""
}

func relationFor(p string) (string, bool) {
	switch p {
	case "/user/repos":
		return "owned", true
	case "/user/starred":
		return "starred", true
	}
	return "", false
}

func pageNumber(raw string) (int, error) {
	if raw == "" {
		return defaultPage, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, errors.New("testserver: invalid page")
	}
	return n, nil
}

// Server is a running replay.
type Server struct {
	*httptest.Server
	Replay *Replay
}

// Start spins up a replay on a local port. Call Close when done.
func Start(dir string) (*Server, error) {
	replay, err := Load(dir)
	if err != nil {
		return nil, err
	}
	srv := httptest.NewServer(replay.Handler())
	return &Server{Server: srv, Replay: replay}, nil
}

// New starts a replay and registers its cleanup with t.
func New(t *testing.T, dir string) *Server {
	t.Helper()
	srv, err := Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return srv
}
