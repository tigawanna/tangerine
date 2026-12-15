package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PageSize is GitHub's maximum per_page for repo lists.
const PageSize = 100

// Repo is the part of GitHub's repository object the sync keeps.
type Repo struct {
	ID              int64      `json:"id"`
	NodeID          string     `json:"node_id"`
	Name            string     `json:"name"`
	FullName        string     `json:"full_name"`
	Owner           Owner      `json:"owner"`
	Description     *string    `json:"description"`
	HTMLURL         string     `json:"html_url"`
	Homepage        *string    `json:"homepage"`
	Language        *string    `json:"language"`
	Topics          []string   `json:"topics"`
	StargazersCount int        `json:"stargazers_count"`
	ForksCount      int        `json:"forks_count"`
	Private         bool       `json:"private"`
	Fork            bool       `json:"fork"`
	Archived        bool       `json:"archived"`
	DefaultBranch   string     `json:"default_branch"`
	License         *License   `json:"license"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	PushedAt        *time.Time `json:"pushed_at"`
}

// Owner is a repo's owning user or org.
type Owner struct {
	Login string `json:"login"`
}

// License is a repo's detected license.
type License struct {
	SPDXID string `json:"spdx_id"`
}

// StarredRepo is a starred repo with when the viewer starred it.
type StarredRepo struct {
	StarredAt time.Time `json:"starred_at"`
	Repo      Repo      `json:"repo"`
}

// Page is one page of a list and whether another follows.
type Page[T any] struct {
	Items   []T
	HasNext bool
}

// ListOwned returns page (1-based) of the repos the viewer owns, private ones
// included, in a stable order.
func (c *Client) ListOwned(ctx context.Context, page int) (Page[Repo], error) {
	q := url.Values{
		"affiliation": {"owner"},
		"sort":        {"full_name"},
		"per_page":    {fmt.Sprint(PageSize)},
		"page":        {fmt.Sprint(page)},
	}
	resp, err := c.do(ctx, request{path: "/user/repos?" + q.Encode()})
	if err != nil {
		return Page[Repo]{}, err
	}
	var items []Repo
	if err := json.Unmarshal(resp.body, &items); err != nil {
		return Page[Repo]{}, fmt.Errorf("github: decode repos: %w", err)
	}
	return Page[Repo]{Items: items, HasNext: hasNext(resp.header, len(items))}, nil
}

// ListStarred returns page (1-based) of the viewer's stars, oldest first so
// new stars land on later pages instead of shifting earlier ones.
func (c *Client) ListStarred(ctx context.Context, page int) (Page[StarredRepo], error) {
	q := url.Values{
		"sort":      {"created"},
		"direction": {"asc"},
		"per_page":  {fmt.Sprint(PageSize)},
		"page":      {fmt.Sprint(page)},
	}
	// star+json wraps each repo with starred_at.
	resp, err := c.do(ctx, request{path: "/user/starred?" + q.Encode(), accept: "application/vnd.github.star+json"})
	if err != nil {
		return Page[StarredRepo]{}, err
	}
	var items []StarredRepo
	if err := json.Unmarshal(resp.body, &items); err != nil {
		return Page[StarredRepo]{}, fmt.Errorf("github: decode stars: %w", err)
	}
	return Page[StarredRepo]{Items: items, HasNext: hasNext(resp.header, len(items))}, nil
}

// ListOwnedSince returns page (1-based) of owned repos updated since, most
// recently pushed first. GitHub filters on updated time, so this is the cheap
// delta for an owned-repo refresh: only repos that changed come back.
func (c *Client) ListOwnedSince(ctx context.Context, since time.Time, page int) (Page[Repo], error) {
	q := url.Values{
		"affiliation": {"owner"},
		"sort":        {"pushed"},
		"direction":   {"desc"},
		"since":       {since.UTC().Format(time.RFC3339)},
		"per_page":    {fmt.Sprint(PageSize)},
		"page":        {fmt.Sprint(page)},
	}
	resp, err := c.do(ctx, request{path: "/user/repos?" + q.Encode()})
	if err != nil {
		return Page[Repo]{}, err
	}
	var items []Repo
	if err := json.Unmarshal(resp.body, &items); err != nil {
		return Page[Repo]{}, fmt.Errorf("github: decode repos: %w", err)
	}
	return Page[Repo]{Items: items, HasNext: hasNext(resp.header, len(items))}, nil
}

// ListStarredLatest returns page (1-based) of stars, newest first. Unlike
// /user/repos, /user/starred has no since filter: walk from page 1 and stop
// once StarredAt is older than the last full crawl.
func (c *Client) ListStarredLatest(ctx context.Context, page int) (Page[StarredRepo], error) {
	q := url.Values{
		"sort":      {"created"},
		"direction": {"desc"},
		"per_page":  {fmt.Sprint(PageSize)},
		"page":      {fmt.Sprint(page)},
	}
	resp, err := c.do(ctx, request{path: "/user/starred?" + q.Encode(), accept: "application/vnd.github.star+json"})
	if err != nil {
		return Page[StarredRepo]{}, err
	}
	var items []StarredRepo
	if err := json.Unmarshal(resp.body, &items); err != nil {
		return Page[StarredRepo]{}, fmt.Errorf("github: decode stars: %w", err)
	}
	return Page[StarredRepo]{Items: items, HasNext: hasNext(resp.header, len(items))}, nil
}

// Readme is a repo's README as raw text.
type Readme struct {
	Text string
	ETag string
	// NotModified is true when etag matched: Text is empty, keep the old one.
	// GitHub does not count 304s against the rate limit.
	NotModified bool
	// Missing is true when the repo has no README (or is empty).
	Missing bool
}

// MaxReadmeBytes caps what is kept of a README.
const MaxReadmeBytes = 64 << 10

// GetReadme fetches fullName's README. Pass the etag from the last fetch to
// skip unchanged ones for free.
func (c *Client) GetReadme(ctx context.Context, fullName, etag string) (Readme, error) {
	resp, err := c.do(ctx, request{
		path:   "/repos/" + escapeFullName(fullName) + "/readme",
		accept: "application/vnd.github.raw+json",
		etag:   etag,
	})
	if errors.Is(err, ErrNotFound) {
		return Readme{Missing: true}, nil
	}
	// 451 is a DMCA-blocked repo: it answers the same forever, so treat it
	// like a missing README instead of retrying the job until it dies.
	var status *StatusError
	if errors.As(err, &status) && status.Status == http.StatusUnavailableForLegalReasons {
		return Readme{Missing: true}, nil
	}
	if err != nil {
		return Readme{}, err
	}
	if resp.status == http.StatusNotModified {
		return Readme{NotModified: true, ETag: etag}, nil
	}
	text := string(resp.body)
	if len(text) > MaxReadmeBytes {
		text = text[:MaxReadmeBytes]
	}
	return Readme{Text: text, ETag: resp.header.Get("ETag")}, nil
}

// hasNext reads the Link header; a short page also means the end.
func hasNext(h http.Header, n int) bool {
	if link := h.Get("Link"); link != "" {
		return strings.Contains(link, `rel="next"`)
	}
	return n == PageSize
}

func escapeFullName(fullName string) string {
	owner, name, _ := strings.Cut(fullName, "/")
	return url.PathEscape(owner) + "/" + url.PathEscape(name)
}

// StarRepo stars fullName for the viewer (PUT is idempotent: already starred is
// still 204).
func (c *Client) StarRepo(ctx context.Context, fullName string) error {
	_, err := c.do(ctx, request{
		method: http.MethodPut,
		path:   "/user/starred/" + escapeFullName(fullName),
	})
	return err
}

// UnstarRepo removes the viewer's star from fullName.
func (c *Client) UnstarRepo(ctx context.Context, fullName string) error {
	_, err := c.do(ctx, request{
		method: http.MethodDelete,
		path:   "/user/starred/" + escapeFullName(fullName),
	})
	return err
}

// DeleteRepo deletes fullName on GitHub. ErrNotFound means it was already gone,
// which the caller can treat as deleted.
func (c *Client) DeleteRepo(ctx context.Context, fullName string) error {
	_, err := c.do(ctx, request{
		method: http.MethodDelete,
		path:   "/repos/" + escapeFullName(fullName),
	})
	return err
}

// RepoUpdate is the editable repository metadata (PATCH /repos/{owner}/{repo}).
type RepoUpdate struct {
	Description string   `json:"description"`
	Homepage    string   `json:"homepage"`
	Topics      []string `json:"topics"`
}

// UpdateRepo changes fullName's description, homepage and topics. The viewer
// needs push access (their own repos). Topics are sent whole, so an empty slice
// clears them.
func (c *Client) UpdateRepo(ctx context.Context, fullName string, update RepoUpdate) error {
	if update.Topics == nil {
		update.Topics = []string{}
	}
	return c.patchRepo(ctx, fullName, update)
}

// SetRepoPrivate flips fullName's visibility. Needs admin rights on the repo.
func (c *Client) SetRepoPrivate(ctx context.Context, fullName string, private bool) error {
	// Only the changed field: a PATCH carrying empty description/topics would
	// clear those instead.
	return c.patchRepo(ctx, fullName, struct {
		Private bool `json:"private"`
	}{Private: private})
}

// patchRepo sends a JSON payload to PATCH /repos/{owner}/{repo}.
func (c *Client) patchRepo(ctx context.Context, fullName string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, request{
		method: http.MethodPatch,
		path:   "/repos/" + escapeFullName(fullName),
		body:   body,
	})
	return err
}
