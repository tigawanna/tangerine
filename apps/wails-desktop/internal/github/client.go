// Package github is a small GitHub REST client for the repo sync: list the
// viewer's own and starred repositories, fetch READMEs, and stay inside
// GitHub's rate limits.
//
// Rate limits (https://docs.github.com/rest/using-the-rest-api/rate-limits-for-the-rest-api):
//   - Primary: 5,000 requests an hour per user token. Every response carries
//     x-ratelimit-remaining and x-ratelimit-reset (Unix seconds). When the
//     budget is spent GitHub answers 403 or 429 until the reset.
//   - Secondary (bursts, concurrency): 403 or 429, sometimes with a
//     retry-after header in seconds. With no header GitHub asks for at least
//     a minute, growing each time.
//
// The client waits exactly as long as GitHub says when it says (retry-after,
// then the reset time), and otherwise backs off 1, 2, 4… minutes up to 15.
// Requests run one at a time, as GitHub recommends. Waits up to
// MaxInlineWait are slept in place; longer ones return *RateLimitError so a
// queue job can give its message back and free the worker (worker.RetryIn).
package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TokenSource returns the viewer's GitHub OAuth token.
type TokenSource func(ctx context.Context) (string, error)

// RateLimitError means GitHub asked the client to wait until Until, longer
// than it is willing to sleep in place.
type RateLimitError struct {
	Until  time.Time
	Reason string
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("github: rate limited (%s) until %s", e.Reason, e.Until.Format(time.RFC3339))
}

// StatusError is a non-2xx answer that is not a rate limit.
type StatusError struct {
	Status int
	Body   string
	// OAuth scope headers, kept so callers can tell a missing scope
	// (NeedsScope) from a plain permission error.
	AcceptedScopes string
	GrantedScopes  string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("github: HTTP %d: %s", e.Status, e.Body)
}

// NeedsScope reports whether err is GitHub's 403 for a token that lacks
// scope. GitHub usually names the needed scope in X-Accepted-OAuth-Scopes and
// always lists granted ones in X-OAuth-Scopes; when the accepted header is
// missing (fine-grained tokens), any 403 on an owned repo is still a permission
// problem, and re-signing in with the scope is the fix.
func NeedsScope(err error, scope string) bool {
	var status *StatusError
	if !errors.As(err, &status) || status.Status != http.StatusForbidden {
		return false
	}
	if hasScope(status.GrantedScopes, scope) {
		return false
	}
	if status.AcceptedScopes != "" {
		return hasScope(status.AcceptedScopes, scope)
	}
	return true
}

// hasScope checks one name in GitHub's comma-separated scope header.
func hasScope(scopes, scope string) bool {
	for _, granted := range strings.Split(scopes, ",") {
		if strings.TrimSpace(granted) == scope {
			return true
		}
	}
	return false
}

// ErrNotFound is a 404 (or a 409 "repository is empty").
var ErrNotFound = errors.New("github: not found")

// Options tune a Client. Zero values take the defaults.
type Options struct {
	BaseURL string // default https://api.github.com
	HTTP    *http.Client
	Log     *slog.Logger
	// MaxInlineWait is the longest rate-limit wait slept inside a call:
	// 2 minutes by default. Keep it well under the queue's MaxRun (30m).
	MaxInlineWait time.Duration
	// BackoffBase is the first wait when GitHub gives no hint: 1 minute
	// (GitHub's minimum for secondary limits). It doubles up to BackoffMax.
	BackoffBase, BackoffMax time.Duration
	// Now and Sleep are for tests.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

// Client is safe for concurrent use; its requests run one at a time.
type Client struct {
	base   string
	http   *http.Client
	log    *slog.Logger
	tokens TokenSource
	opt    Options

	reqMu sync.Mutex // serializes requests

	mu      sync.Mutex
	token   string
	until   time.Time // no request before this
	reason  string
	strikes int // rate-limit answers in a row with no hint
}

// New makes a client that asks tokens for the viewer's token when it needs one.
func New(tokens TokenSource, opt Options) *Client {
	if opt.BaseURL == "" {
		opt.BaseURL = "https://api.github.com"
	}
	if opt.HTTP == nil {
		opt.HTTP = &http.Client{Timeout: 60 * time.Second}
	}
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	if opt.MaxInlineWait == 0 {
		opt.MaxInlineWait = 2 * time.Minute
	}
	if opt.BackoffBase == 0 {
		opt.BackoffBase = time.Minute
	}
	if opt.BackoffMax == 0 {
		opt.BackoffMax = 15 * time.Minute
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Sleep == nil {
		opt.Sleep = sleepCtx
	}
	return &Client{
		base:   strings.TrimRight(opt.BaseURL, "/"),
		http:   opt.HTTP,
		log:    opt.Log.With("component", "github"),
		tokens: tokens,
		opt:    opt,
	}
}

// BlockedUntil reports when the client may call GitHub again (zero if now).
func (c *Client) BlockedUntil() (time.Time, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.opt.Now().Before(c.until) {
		return c.until, c.reason
	}
	return time.Time{}, ""
}

// request is one GitHub call. method defaults to GET; the mutating repo
// actions (star, edit, delete) set PUT, PATCH or DELETE.
type request struct {
	method string
	path   string // with query
	accept string
	etag   string // If-None-Match
	body   []byte // JSON body for mutating calls
}

// response is a 2xx or 304 answer, body read.
type response struct {
	status int
	header http.Header
	body   []byte
}

// do runs req, waiting out rate limits, and retries once with a fresh
// token on 401.
func (c *Client) do(ctx context.Context, req request) (*response, error) {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()

	refreshed := false
	for {
		if err := c.waitGate(ctx); err != nil {
			return nil, err
		}
		token, err := c.currentToken(ctx)
		if err != nil {
			return nil, err
		}
		resp, err := c.send(ctx, req, token)
		if err != nil {
			return nil, err
		}
		c.noteBudget(resp.header)

		switch {
		case resp.status == http.StatusUnauthorized && !refreshed:
			c.dropToken()
			refreshed = true
			continue
		case isRateLimited(resp):
			c.block(resp)
			continue
		}

		c.mu.Lock()
		c.strikes = 0
		c.mu.Unlock()

		switch {
		case resp.status == http.StatusNotModified:
			return resp, nil
		case resp.status == http.StatusNotFound, resp.status == http.StatusConflict:
			// 409: "Git Repository is empty" on some repo endpoints.
			return nil, ErrNotFound
		case resp.status < 200 || resp.status >= 300:
			return nil, &StatusError{
				Status:         resp.status,
				Body:           snippet(resp.body),
				AcceptedScopes: resp.header.Get("X-Accepted-OAuth-Scopes"),
				GrantedScopes:  resp.header.Get("X-OAuth-Scopes"),
			}
		}
		return resp, nil
	}
}

// waitGate sleeps until the gate opens, or returns *RateLimitError when that
// is further off than MaxInlineWait.
func (c *Client) waitGate(ctx context.Context) error {
	c.mu.Lock()
	until, reason := c.until, c.reason
	c.mu.Unlock()
	wait := until.Sub(c.opt.Now())
	if wait <= 0 {
		return nil
	}
	if wait > c.opt.MaxInlineWait {
		return &RateLimitError{Until: until, Reason: reason}
	}
	c.log.Info("rate limited; sleeping", "for", wait.Round(time.Second), "reason", reason)
	return c.opt.Sleep(ctx, wait)
}

func (c *Client) send(ctx context.Context, req request, token string) (*response, error) {
	method := req.method
	if method == "" {
		method = http.MethodGet
	}
	var payload io.Reader
	if req.body != nil {
		payload = bytes.NewReader(req.body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, c.base+req.path, payload)
	if err != nil {
		return nil, err
	}
	if req.body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	accept := req.accept
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	httpReq.Header.Set("Accept", accept)
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	httpReq.Header.Set("User-Agent", "tangerine-desktop")
	if req.etag != "" {
		httpReq.Header.Set("If-None-Match", req.etag)
	}
	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(httpResp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	return &response{status: httpResp.StatusCode, header: httpResp.Header, body: body}, nil
}

// noteBudget closes the gate until the reset once the hourly budget is spent,
// so the next call waits instead of drawing a 403.
func (c *Client) noteBudget(h http.Header) {
	if h.Get("X-Ratelimit-Remaining") != "0" {
		return
	}
	reset, ok := unixHeader(h, "X-Ratelimit-Reset")
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if reset.After(c.until) {
		c.until, c.reason = reset.Add(time.Second), "hourly budget spent"
	}
}

// block closes the gate after a rate-limit answer: retry-after when given,
// else the reset time when the budget is spent, else incremental backoff.
func (c *Client) block(resp *response) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.opt.Now()
	var until time.Time
	reason := ""
	if secs, err := strconv.Atoi(strings.TrimSpace(resp.header.Get("Retry-After"))); err == nil && secs >= 0 {
		until, reason = now.Add(time.Duration(secs)*time.Second), "retry-after"
	} else if reset, ok := unixHeader(resp.header, "X-Ratelimit-Reset"); ok && resp.header.Get("X-Ratelimit-Remaining") == "0" {
		until, reason = reset.Add(time.Second), "hourly budget spent"
	} else {
		wait := c.opt.BackoffBase << c.strikes
		if wait > c.opt.BackoffMax || wait <= 0 {
			wait = c.opt.BackoffMax
		}
		c.strikes++
		until, reason = now.Add(wait), fmt.Sprintf("secondary limit, backoff #%d", c.strikes)
	}
	if until.After(c.until) {
		c.until, c.reason = until, reason
	}
	c.log.Warn("github rate limit", "status", resp.status, "until", c.until.Format(time.RFC3339), "reason", c.reason)
}

func (c *Client) currentToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	if token != "" {
		return token, nil
	}
	token, err := c.tokens(ctx)
	if err != nil {
		return "", fmt.Errorf("github: token: %w", err)
	}
	c.mu.Lock()
	c.token = token
	c.mu.Unlock()
	return token, nil
}

func (c *Client) dropToken() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}

// isRateLimited: 429 always; 403 only when GitHub says it is a rate limit
// (a plain 403 is a permission problem and must not loop).
func isRateLimited(resp *response) bool {
	if resp.status == http.StatusTooManyRequests {
		return true
	}
	if resp.status != http.StatusForbidden {
		return false
	}
	if resp.header.Get("Retry-After") != "" || resp.header.Get("X-Ratelimit-Remaining") == "0" {
		return true
	}
	return strings.Contains(strings.ToLower(string(resp.body)), "rate limit")
}

func unixHeader(h http.Header, name string) (time.Time, bool) {
	secs, err := strconv.ParseInt(strings.TrimSpace(h.Get(name)), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(secs, 0), true
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
