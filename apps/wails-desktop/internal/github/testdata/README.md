# GitHub capture fixtures

Offline samples of real GitHub API responses, captured with
[`capture-github-fixtures.mts`](../../../scripts/capture-github-fixtures.mts):

```sh
pnpm github:fixtures
```

The script uses `GITHUB_TOKEN` if set, otherwise `gh auth token`. It never
writes the token to disk. It fetches **all** owned repos (`/user/repos`,
`affiliation=owner`, sorted by `full_name`), the first **300** starred repos
(`/user/starred`, 3 pages, sorted oldest-first), and one README per unique
captured repo (`application/vnd.github.raw+json`). Those are the same requests
`github.Client` makes.

`GITHUB_README_LIMIT=N` caps the README capture (default: all unique repos);
`GITHUB_SKIP_READMES=1` skips it entirely. A 404/409/451 README is captured as
a normal outcome, not an error.

## Layout

`capture/` is generated and git-ignored (it may contain private repo names).
Regenerate it whenever you want a fresh sample.

- `capture/owned-page-001.json`, … — verbatim response bodies (arrays of
  `github.Repo` / `github.StarredRepo`).
- `capture/readme-0001.txt`, … — raw README bytes (or the 404/409/451 error
  body), one per unique repo.
- `capture/manifest.json` — one entry per page and per README: `requestPath`,
  `status`, the headers the client actually reads (`link`, `etag`,
  `x-ratelimit-*`), and the body filename.

## Replaying

`internal/github/testserver` already does the serving. Pages are matched on
`r.URL.Path` + `r.URL.Query().Get("page")`; READMEs on
`/repos/{owner}/{repo}/readme`. It replays each response's `Link`, `ETag` and
`X-RateLimit-*` headers from the manifest, so pagination, conditional GETs,
304s and rate-limit handling are exercised for real. A conditional GET with a
matching `If-None-Match` returns a free 304 even though only the original 200
was captured.

**In a Go test** (from `apps/wails-desktop/internal/github` or `repoingest`):

```go
srv := testserver.New(t, "testdata/capture") // httptest server, auto-closed
client := github.New(tokens, github.Options{BaseURL: srv.URL})
// srv.Replay.ForceRateLimit("7")  -> next call is a 429 (one shot)
// srv.Replay.ForceUnauthorized()  -> next call is a 401 (one shot)
```

**As a standalone mock** for manual testing or the running app:

```sh
pnpm github:mock                      # http://127.0.0.1:9080
TANGERINE_GITHUB_BASE_URL=http://127.0.0.1:9080 pnpm wails:dev
```

`main.go` reads `TANGERINE_GITHUB_BASE_URL` and sets `github.Options.BaseURL`.
That single swap is all that is needed: the client builds the exact same
request paths and sends a token, which the mock ignores. Uncaptured pages
return `[]`, which ends pagination cleanly; uncaptured READMEs return 404
(`Readme{Missing: true}`).

Note: the replayed `Link` URLs still point at `api.github.com`; only the
`rel="next"` marker matters to the client.

## Current capture

288 owned repos, 300 starred repos, 587 READMEs (570 with content + ETag,
16 "no README", 1 DMCA-blocked). Embeddings are still stubbed and not captured.
