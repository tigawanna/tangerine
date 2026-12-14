import { Service as AuthService } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/auth";

const GithubApiOrigin = "https://api.github.com";

/** A non-2xx GitHub answer, with the status kept so callers can tell 404 from 403. */
export class GithubRestError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "GithubRestError";
    this.status = status;
  }
}

/**
 * One authenticated GitHub REST call from the WebView. The token is requested
 * from Go (AuthService.GithubAccessToken) for every call and never kept here:
 * Go owns the session and the GitHub account row.
 */
export async function githubRest<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await githubRestResponse(path, init);
  return (await res.json()) as T;
}

/** One page of a GitHub REST list plus whether the Link header has a next one. */
export type GithubRestPage<T> = {
  items: T[];
  hasNext: boolean;
};

/**
 * One page of a GitHub REST list endpoint. GitHub pages with `per_page`/`page`
 * and advertises the next page in the Link header, so no total count is needed.
 */
export async function githubRestPage<T>(
  path: string,
  page: number,
  perPage: number,
  params?: Record<string, string>,
): Promise<GithubRestPage<T>> {
  const url = new URL(path, GithubApiOrigin);
  for (const [key, value] of Object.entries(params ?? {})) {
    url.searchParams.set(key, value);
  }
  url.searchParams.set("per_page", String(perPage));
  url.searchParams.set("page", String(page));

  const res = await githubRestResponse(url.toString());
  const items = (await res.json()) as T[];
  return { items, hasNext: (res.headers.get("link") ?? "").includes('rel="next"') };
}

/** The raw response, for callers that need headers (pagination) or the body. */
async function githubRestResponse(path: string, init?: RequestInit): Promise<Response> {
  const token = await AuthService.GithubAccessToken();
  // Headers normalizes the three possible HeaderInit shapes and keeps any the
  // caller passed: defaults are only filled in when missing.
  const headers = new Headers(init?.headers);
  if (!headers.has("accept")) headers.set("accept", "application/vnd.github+json");
  if (!headers.has("authorization")) headers.set("authorization", `Bearer ${token}`);
  if (!headers.has("x-github-api-version")) headers.set("x-github-api-version", "2022-11-28");
  const res = await fetch(path.startsWith("http") ? path : `${GithubApiOrigin}${path}`, {
    ...init,
    headers,
  });
  if (!res.ok) {
    // GitHub sends {"message": "..."} for errors; keep it instead of the status.
    const body = await res.text();
    let message = `GitHub request failed (${res.status})`;
    try {
      const parsed = JSON.parse(body) as { message?: unknown };
      if (typeof parsed.message === "string") message = parsed.message;
    } catch {
      // Not JSON: keep the status-based message.
    }
    throw new GithubRestError(res.status, message);
  }
  return res;
}
