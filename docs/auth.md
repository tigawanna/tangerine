# Auth (web, API, desktop, Electron)

GitHub-only Better Auth. **Secrets and session issuance live on `apps/api`.** Frontends and desktop shells are clients.

Shared constants / helpers: [`packages/auth`](../packages/auth/AGENTS.md). Per-app wiring notes: [`apps/api`](../apps/api/AGENTS.md), [`apps/web`](../apps/web/AGENTS.md), [`apps/wails-desktop`](../apps/wails-desktop/AGENTS.md), [`apps/electron`](../apps/electron/AGENTS.md).

**Vercel / Turso / same-origin `/api` proxy (ops):** [`vercel-deploy.md`](./vercel-deploy.md).

---

## Architecture

Desktop sign-in **starts in the native app**. The webview only kicks off auth; the Wails Go auth service (or Electron main) owns PKCE, the system browser, and the session.

```
① Sign in clicked
┌─────────────────┐  bindings.requestAuth()  ┌─────────────────┐
│ Desktop UI      │ ───────────────────────► │ Go auth (Wails) │
│ (webview)       │                          │ (or Electron    │
│ no OAuth jar    │ ◄─────────────────────── │  main)          │
└─────────────────┘  session via bindings    └────────┬────────┘
         ▲                     │                      │
         │                     │ ② PKCE + open        │ ⑤ POST /electron/token
         │                     │    system browser    │    Origin + Bearer
         │                     ▼                      ▼
         │            ┌─────────────────┐    ┌──────────────────┐
         │            │ System browser  │    │ apps/api :5000   │
         │            │ apps/web /auth  │───►│ Better Auth      │
         │            │    (:3064)      │◄───│ electron()+bearer│
         │            └────────┬────────┘    └──────────────────┘
         │                     │ ③ GitHub OAuth
         │                     │    callback → web /api (proxy) → API
         │                     ▼
         │            ④ transferUser → fetch loopback ?token=
         │                     │
         └─────────────────────┘ ⑥ navigate /viewer + getSession
```

| Surface                          | Where session lives                                        | How it talks to API                                                           |
| -------------------------------- | ---------------------------------------------------------- | ----------------------------------------------------------------------------- |
| **Web** (`apps/web`)             | Browser cookies on the **web** origin (`/api` → API proxy) | `authClient` / `honoClient` → `VITE_APP_URL` + `credentials: "include"`       |
| **Wails** (`apps/wails-desktop`) | OS keychain via Go `auth/` (raw session token + user)      | Go `net/http` + `Authorization: Bearer` + `Origin: com.tigawanna.tangerine:/` |
| **Electron**                     | Main-process `@better-auth/electron` storage               | Official Electron client (sets Origin for you)                                |
| **Desktop UI webview**           | None for auth — UI only                                    | `bindings.*` when present                                                     |

Do **not** bake `GITHUB_CLIENT_SECRET` into web or desktop. GitHub callback is always the **web** origin (Nitro/Vercel proxy `/api` → `apps/api`):

`{BETTER_AUTH_URL}/api/auth/callback/github` → locally `http://localhost:3064/api/auth/callback/github`.

`BETTER_AUTH_URL` must be the public web URL (`VITE_APP_URL`), not the raw API hostname — otherwise OAuth state cookies are third-party on split `*.vercel.app` hosts and fail with `state_security_mismatch`.

---

## Local ports (dev)

| App        | Port    | Role                                                            |
| ---------- | ------- | --------------------------------------------------------------- |
| `apps/api` | `:5000` | Better Auth + Hono                                              |
| `apps/web` | `:3064` | Browser + **desktop browser-half** sign-in (`VITE_SIGN_IN_URL`) |

Desktop token exchange must hit **`:5000`**, never the WebView origin.

---

## Flows

### Web (browser)

1. `authClient.signIn.social({ provider: "github", callbackURL })` — client `baseURL` is `VITE_APP_URL`; Nitro/`vercel.json` proxies `/api/*` to `VITE_API_URL`.
2. `callbackURL` must be an **absolute** app URL (`VITE_APP_URL + path`). Relative paths resolve against `BETTER_AUTH_URL` (web).
3. Session cookies are first-party on the web origin; `trustedOrigins` must include that origin. Desktop/Electron still call the API host directly (Bearer / Electron plugin).

### Desktop (Wails: system browser + loopback)

The Go auth service in `apps/wails-desktop` owns the whole handshake; the React UI only calls bindings:

1. UI calls `Service.StartSignIn()`. Go makes PKCE (`state` + verifier, verifier never leaves Go) and opens `VITE_SIGN_IN_URL` (`apps/web` `/auth`) with `client_id=electron`, `state`, `code_challenge`, `loopback`.
2. The loopback on `127.0.0.1:17833` starts at app boot (a random port when busy; the advertised URL always has the bound port). It serves `/health`, `/callback?token=`, CORS and Private Network Access headers.
3. The user signs in on web against the API; web polls `transferUser` only after **Sign in** (sessionStorage gate), then **fetches** `loopback?token=` (JSON `Accept`). On success it navigates to `/auth/desktop-done` (“close this tab”).
4. Go decodes `{ identifier, state }` and `POST /api/auth/electron/token` with `{ token, state, code_verifier }`.
5. The session token and user go to the OS keychain (`zalando/go-keyring`), or memory only when no keychain exists. The UI is notified over the `auth:changed` event and the API is called with `Authorization: Bearer` + `Origin: com.tigawanna.tangerine:/`.
6. Fallback: paste the code the web page shows into the desktop auth screen (`Service.SignInWithToken`).

### Electron

Use `@better-auth/electron` in main (`electronClient` + `storage()`). Same web `/auth` half; return via protocol scheme when the OS delivers it.

---

## Env checklist

### `apps/api`

- `BETTER_AUTH_URL=http://localhost:3064` (public **web** origin; prod = web Vercel URL)
- `BETTER_AUTH_SECRET`, `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`
- `BETTER_AUTH_TRUSTED_ORIGINS` / list including:
  - `http://localhost:3064`
  - `com.tigawanna.tangerine:/` (also merged as `ELECTRON_TRUSTED_ORIGIN` in code)
- Auth tables exist: `pnpm --filter api db:push` (empty Turso → social sign-in 500s)

### `apps/web`

- `VITE_APP_URL=http://localhost:3064` (auth client + Hono client base)
- `VITE_API_URL=http://localhost:5000` (proxy upstream only)
- No GitHub secrets

---

## Gotchas (learned the hard way)

### 1. Relative `callbackURL` / wrong `BETTER_AUTH_URL`

Better Auth resolves relative callback URLs against `BETTER_AUTH_URL`. That value must be the **web** origin (proxy), not `:5000` / the API Vercel host. Wrong host → `state_security_mismatch` or landing on the API `/?error=state_mismatch`. Always pass absolute post-login URLs from `VITE_APP_URL`.

### 2. Loopback ports can be remapped

The desktop loopback prefers `17833`, but the OS may hand out another port. **Always advertise the port the listener actually bound**, not the preferred one. Keep a strong reference to the server so it is not garbage-collected, and start it at app boot, not only on Sign in.

### 3. Web toast ≠ desktop session

“Signed in — return to Tangerine Desktop” only means the loopback returned HTTP 200. The desktop UI can still sit on `/auth` if:

- the session was not persisted, or was cleared immediately after
- the `auth:changed` event never reached the webview
- `/auth` `beforeLoad` checked **browser/server** `getSession` instead of the desktop session

### 4. Raw session token ≠ signed cookie

`POST /electron/token` JSON `token` is the **DB session token**. Cookie `better-auth.session_token` is usually **signed**. Putting the raw token in the Cookie header makes `get-session` return empty.

**Do:**

- Prefer `Authorization: Bearer <raw token>` (API enables `bearer()`)
- Capture `Set-Cookie` / `set-auth-token` when present
- Do **not** `encodeURIComponent` cookie values from Set-Cookie

### 5. Do not wipe the stored session on soft failures

A `get-session` that returns no user because cookies were wrong used to clear the stored session right after a successful exchange. Only clear when the session is truly revoked / on sign-out. Prefer Bearer so validation matches the stored token.

### 6. Cookie-bearing POSTs need Origin

Better Auth CSRF: if the request has a `Cookie` header, missing/`null` Origin → `MISSING_OR_NULL_ORIGIN`.

Electron sets `Origin: com.tigawanna.tangerine:/`. The desktop native side must do the same on authenticated API calls (`get-access-token`, `list-accounts`, `sign-out`, …). Symptom after login: dashboard opens, then 403 on GitHub token.

### 7. `/get-access-token` wants account **row** id

Body is `{ accountId }` (Better Auth `account.id` for provider `github`), not GitHub’s numeric user id and not a free-form `providerId` alone. Resolve via `listAccounts` first.

### 8. The native side does not hot-reload

Go auth code and `--env-file` values are baked when the desktop process starts. After auth/env changes: **fully quit** the app and restart (or rebuild). WebView HMR only refreshes the UI bundle.

### 9. Desktop session ≠ webview cookies

Dashboard and auth guards must use the desktop session bindings (`Service.Session()` / `Service.GithubAccessToken()`) instead of request cookies. Server functions that read Start request cookies will always look logged-out inside the native shell.

### 10. Gate desktop handoff until Sign in — and do not race GitHub

Do not poll `transferUser` / fire loopback while the user is still picking scopes. Use a sessionStorage flag set on Sign in click (`tangerine:awaiting-desktop-handoff`).

If a **web session already exists**, only run the loopback handoff — do **not** also start `signIn.social`. Otherwise transfer succeeds and clears the flag, then GitHub redirects back to `/auth` and you look “stuck” on Sign in again.

### 11. Fragments never hit HTTP loopback

Return the token in the **query** (`?token=`), not `#token=`. The hash is not sent to the loopback server.

### 12. Empty DB

Fresh `local.db` without auth tables → opaque social / token 500s. Run `pnpm --filter api db:push` (and `auth:gen` when schema plugins change).

---

## Best practices

1. **One auth server** — `apps/api` only. Web and desktop never mount their own Better Auth for production flows.
2. **Absolute post-login URLs** everywhere social redirect is used.
3. **Desktop: trust bindings**, not the embedded browser cookie jar.
4. **Bearer + trusted Origin** for all desktop → API authenticated fetches.
5. **Keep PKCE in the native process** (Go memory in Wails, Electron main in Electron), never the webview; clear a state only after a successful token exchange.
6. **Idempotent exchange** — if PKCE is gone but the stored session is valid, treat it as already signed in.
7. **Notify UI redundantly** after auth: `auth:changed` event + optional poll of `Service.Session()` while “Waiting for browser…”.
8. **Fetch loopback from web**, don’t `location.assign` the loopback URL — keeps paste UI on failure and avoids CORS surprises (`Accept: application/json`). On success, leave `/auth` for `/auth/desktop-done`.
9. **Log without secrets** — `desktop.auth.*` / API paths in monorepo [`.evlog/logs/`](../.evlog/logs/). Never log tokens, verifiers, or full cookies.
10. **Restart desktop** after native or env edits before debugging “it still fails”.

---

## Debugging

Shared NDJSON: `.evlog/logs/YYYY-MM-DD.jsonl`

```bash
# Desktop OAuth runtime
rg '"service":"tangerine-desktop-runtime"|desktop\.auth' .evlog/logs/$(date -u +%Y-%m-%d).jsonl

# Token exchange + access token
rg 'electron/token|get-access-token|MISSING_OR_NULL_ORIGIN' .evlog/logs/$(date -u +%Y-%m-%d).jsonl

# Session lives in the OS keychain (memory when there is none): read the auth logs
rg 'desktop\.auth|auth:changed' .evlog/logs/$(date -u +%Y-%m-%d).jsonl
```

| Symptom                                 | Likely cause                                                                                              |
| --------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| Social 500 on first run                 | Auth tables missing — `db:push`                                                                           |
| `state_security_mismatch` on Vercel     | Missing web `/api` proxy or `BETTER_AUTH_URL` ≠ web origin — see [`vercel-deploy.md`](./vercel-deploy.md) |
| Lands on API `/?error=state_mismatch`   | Wrong `BETTER_AUTH_URL` / relative `callbackURL`                                                          |
| Lands on `:5000/viewer`                 | Relative `callbackURL`                                                                                    |
| Web success, desktop still on login     | Event drop / wrong `beforeLoad` / session cleared                                                         |
| Stored session missing after 200 token  | Cleared by failed `get-session` or wrong cookie encoding                                                  |
| Dashboard then `MISSING_OR_NULL_ORIGIN` | Desktop fetch missing `Origin: com.tigawanna.tangerine:/`                                                 |
| Loopback rejected / paste works         | Stale loopback port / orphan process / app not restarted                                                  |
| `get-access-token` 400                  | Wrong `accountId` (need row id from `list-accounts`)                                                      |

---

## Key files

| Area                                        | Path                                                                                    |
| ------------------------------------------- | --------------------------------------------------------------------------------------- |
| Vercel / Turso / `/api` proxy               | [`docs/vercel-deploy.md`](./vercel-deploy.md)                                           |
| Short redirect cheat sheet (other projects) | [`docs/auth-redirects.md`](./auth-redirects.md)                                         |
| API Better Auth                             | `apps/api/src/lib/auth.ts`                                                              |
| Web sign-in + loopback handoff              | `apps/web/src/routes/auth/-components/GitHubSignIn.tsx`                                 |
| Web “close this tab” after desktop handoff  | `apps/web/src/routes/auth/desktop-done/index.tsx`                                       |
| Wails PKCE / loopback / keychain            | `apps/wails-desktop/internal/auth/`                                                     |
| Wails UI session + auth events              | `apps/wails-desktop/frontend/src/data-access-layer/auth/session.ts`                     |
| Wails window + bound services               | `apps/wails-desktop/main.go`, `internal/repoingest/api.go`                              |
| Protocol constants                          | `packages/auth/src/electron.ts` (`ELECTRON_PROTOCOL_SCHEME`, `ELECTRON_TRUSTED_ORIGIN`) |
| Electron main client                        | `apps/electron/src/main/lib/auth-client.ts`                                             |
