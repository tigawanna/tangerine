# GitHub client

Part of the Wails desktop app: shared rules in [`../../AGENTS.md`](../../AGENTS.md).

**Rate limits** ([`internal/github/client.go`](client.go)): requests run one at a time. On a 429 (or a 403 that says rate limit) it waits for `retry-after`, else until `x-ratelimit-reset` when the hourly budget is spent, else backs off 1, 2, 4… minutes (max 15); success resets it. It also stops before a request once `x-ratelimit-remaining` hits 0. Waits ≤ 2 min sleep in the job; longer ones return `*RateLimitError` → `worker.RetryIn`. 5,000 requests/hour means a first ingest of 10k repos takes ~2 hours (one README each); later runs re-fetch only list pages plus READMEs of pushed repos.

**Offline fixtures:** `pnpm github:fixtures` captures all owned repos + 300 starred + one README per unique repo into `internal/github/testdata/capture/` (git-ignored; real, possibly private repo names). `internal/github/testserver` replays them with their `Link`/`ETag`/rate-limit headers and 304s: `testserver.New(t, dir)` in Go tests, `pnpm github:mock` for a standalone server at `:9080`. `TANGERINE_GITHUB_BASE_URL` points the app's client at the mock (sets `github.Options.BaseURL` in `main.go`).
