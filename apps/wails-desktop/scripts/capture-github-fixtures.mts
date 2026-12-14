/**
 * Capture real GitHub responses as offline fixtures for the desktop github
 * client / repoingest tests. One file per response, verbatim body plus a
 * manifest with the response headers the client cares about (Link, ETag,
 * rate-limit). A local httptest server can replay these without GitHub.
 *
 * Usage (from the repo root):
 *   pnpm github:fixtures
 * or:
 *   node apps/wails-desktop/scripts/capture-github-fixtures.mts
 *
 * Token: GITHUB_TOKEN if set, otherwise `gh auth token` (your logged-in gh
 * CLI). The token is never written to disk and never logged.
 *
 * Captures: all owned repos, 300 starred repos, and one README per unique
 * captured repo (200 with ETag, or 404/409 for missing/empty). Override with
 * GITHUB_README_LIMIT=N (0 = all) or GITHUB_SKIP_READMES=1.
 */

import { execFileSync } from "node:child_process";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const API = "https://api.github.com";
const PER_PAGE = 100; // github.PageSize
const STARRED_PAGES = 3; // 300 stars
const MAX_OWNED_PAGES = 100; // safety valve; REST lists cap at 10k items
const README_LIMIT = Number.parseInt(process.env.GITHUB_README_LIMIT ?? "0", 10) || 0;
const SKIP_READMES = process.env.GITHUB_SKIP_READMES === "1";

type Relation = "owned" | "starred";
type TokenSource = "GITHUB_TOKEN" | "gh auth token";

type CapturedPage = {
	relation: Relation;
	page: number;
	requestPath: string;
	status: number;
	headers: {
		link: string | null;
		etag: string | null;
		ratelimitRemaining: string | null;
		ratelimitReset: string | null;
	};
	file: string;
	items: number;
};

type CapturedReadme = {
	fullName: string;
	requestPath: string;
	status: number;
	headers: {
		etag: string | null;
		ratelimitRemaining: string | null;
		ratelimitReset: string | null;
	};
	file: string;
	bytes: number;
};

type Manifest = {
	capturedAt: string;
	tokenSource: TokenSource;
	ownedRepos: number;
	starredRepos: number;
	pages: CapturedPage[];
	readmes: CapturedReadme[];
};

/** Resolve a token without ever printing or persisting it. */
function resolveToken(): { value: string; source: TokenSource } {
	const fromEnv = process.env.GITHUB_TOKEN?.trim();
	if (fromEnv) {
		return { value: fromEnv, source: "GITHUB_TOKEN" };
	}
	try {
		const fromGh = execFileSync("gh", ["auth", "token"], {
			encoding: "utf8",
			stdio: ["ignore", "pipe", "pipe"],
		}).trim();
		if (fromGh) {
			return { value: fromGh, source: "gh auth token" };
		}
	} catch {
		// fall through to the actionable error below
	}
	throw new Error("No GitHub token found: set GITHUB_TOKEN or run `gh auth login`.");
}

/** Build the exact query the Go client uses for a relation and page. */
function requestPath(relation: Relation, page: number): string {
	const q = new URLSearchParams({ per_page: String(PER_PAGE), page: String(page) });
	if (relation === "owned") {
		q.set("affiliation", "owner");
		q.set("sort", "full_name"); // stable order, same as github.ListOwned
	} else {
		q.set("sort", "created");
		q.set("direction", "asc"); // new stars append; same as github.ListStarred
	}
	const endpoint = relation === "owned" ? "/user/repos" : "/user/starred";
	return `${endpoint}?${q.toString()}`;
}

/** Same escaping as github.escapeFullName. */
function readmePath(fullName: string): string {
	const slash = fullName.indexOf("/");
	const owner = slash === -1 ? fullName : fullName.slice(0, slash);
	const name = slash === -1 ? "" : fullName.slice(slash + 1);
	return `/repos/${encodeURIComponent(owner)}/${encodeURIComponent(name)}/readme`;
}

/** GitHub's Link header says rel="next" when another page follows. */
function hasNext(link: string | null, count: number): boolean {
	if (link) {
		return /\brel="next"/.test(link);
	}
	return count === PER_PAGE; // same fallback as github.hasNext
}

/** full_name from either a Repo or a starred wrapper. */
function listedFullName(item: unknown): string | null {
	if (typeof item !== "object" || item === null) {
		return null;
	}
	const obj = item as Record<string, unknown>;
	if (typeof obj.full_name === "string") {
		return obj.full_name;
	}
	if (typeof obj.repo === "object" && obj.repo !== null) {
		const name = (obj.repo as Record<string, unknown>).full_name;
		if (typeof name === "string") {
			return name;
		}
	}
	return null;
}

/** A rate-limit answer aborts the capture with an actionable message. */
function rateLimitError(status: number, reset: string | null): Error {
	const when = reset ? new Date(Number(reset) * 1000).toISOString() : "unknown";
	return new Error(`GitHub rate limited (${status}); reset at ${when}. Retry later.`);
}

const commonHeaders = (token: string) => ({
	Authorization: `Bearer ${token}`,
	"X-GitHub-Api-Version": "2022-11-28",
	"User-Agent": "tangerine-fixture-capture",
});

type PageResult = {
	body: string;
	fullNames: string[];
	items: number;
	next: boolean;
	status: number;
	headers: CapturedPage["headers"];
};

/** Fetch one page and keep the raw body + the headers we need for replay. */
async function fetchPage(relation: Relation, page: number, token: string): Promise<PageResult> {
	const target = requestPath(relation, page);
	const accept =
		relation === "owned" ? "application/vnd.github+json" : "application/vnd.github.star+json";

	const res = await fetch(API + target, {
		headers: { ...commonHeaders(token), Accept: accept },
	});

	if (res.status === 403 || res.status === 429) {
		throw rateLimitError(res.status, res.headers.get("x-ratelimit-reset"));
	}
	if (!res.ok) {
		const body = await res.text();
		throw new Error(`${target}: HTTP ${res.status}: ${body.slice(0, 300)}`);
	}

	const body = await res.text();
	const parsed: unknown = JSON.parse(body);
	if (!Array.isArray(parsed)) {
		throw new Error(`${target}: expected a JSON array, got ${typeof parsed}`);
	}

	return {
		body,
		fullNames: parsed.map(listedFullName).filter((n): n is string => n !== null),
		items: parsed.length,
		next: hasNext(res.headers.get("link"), parsed.length),
		status: res.status,
		headers: {
			link: res.headers.get("link"),
			etag: res.headers.get("etag"),
			ratelimitRemaining: res.headers.get("x-ratelimit-remaining"),
			ratelimitReset: res.headers.get("x-ratelimit-reset"),
		},
	};
}

type ReadmeResult = {
	body: string;
	status: number;
	etag: string | null;
	remaining: string | null;
	reset: string | null;
};

/** Fetch one README. Any non-rate-limit status is a successful capture. */
async function fetchReadme(fullName: string, token: string): Promise<ReadmeResult> {
	const target = readmePath(fullName);
	const res = await fetch(API + target, {
		headers: { ...commonHeaders(token), Accept: "application/vnd.github.raw+json" },
	});

	if (res.status === 403 || res.status === 429) {
		throw rateLimitError(res.status, res.headers.get("x-ratelimit-reset"));
	}
	// 404 (no README), 409 (empty repo) and 451 (blocked) are all real
	// outcomes the client has to handle, so keep them verbatim.
	if (res.status >= 500) {
		const body = await res.text();
		throw new Error(`${target}: HTTP ${res.status}: ${body.slice(0, 300)}`);
	}

	return {
		body: await res.text(),
		status: res.status,
		etag: res.headers.get("etag"),
		remaining: res.headers.get("x-ratelimit-remaining"),
		reset: res.headers.get("x-ratelimit-reset"),
	};
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

async function main(): Promise<void> {
	const { value: token, source } = resolveToken();
	const outDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../internal/github/testdata/capture");
	await mkdir(outDir, { recursive: true });

	// Written after every phase (and every 25 READMEs) so a rate limit partway
	// through still leaves a usable capture behind.
	const manifest: Manifest = {
		capturedAt: new Date().toISOString(),
		tokenSource: source,
		ownedRepos: 0,
		starredRepos: 0,
		pages: [],
		readmes: [],
	};
	const save = async () => {
		await writeFile(path.join(outDir, "manifest.json"), `${JSON.stringify(manifest, null, 2)}\n`);
	};

	const fullNames: string[] = [];
	for (const relation of ["owned", "starred"] as const) {
		const maxPages = relation === "owned" ? MAX_OWNED_PAGES : STARRED_PAGES;
		for (let page = 1; page <= maxPages; page++) {
			const result = await fetchPage(relation, page, token);
			const file = `${relation}-page-${String(page).padStart(3, "0")}.json`;
			await writeFile(path.join(outDir, file), result.body);

			manifest.pages.push({
				relation,
				page,
				requestPath: requestPath(relation, page),
				status: result.status,
				headers: result.headers,
				file,
				items: result.items,
			});
			if (relation === "owned") {
				manifest.ownedRepos += result.items;
			} else {
				manifest.starredRepos += result.items;
			}
			fullNames.push(...result.fullNames);
			await save();
			console.log(`${relation} page ${page}: ${result.items} repos`);

			if (!result.next) {
				break;
			}
		}
	}

	if (!SKIP_READMES) {
		const unique = [...new Set(fullNames)];
		const selected = README_LIMIT > 0 ? unique.slice(0, README_LIMIT) : unique;
		console.log(`\nCapturing READMEs for ${selected.length} repos (${unique.length} unique)`);
		for (const [i, fullName] of selected.entries()) {
			const result = await fetchReadme(fullName, token);
			const file = `readme-${String(i + 1).padStart(4, "0")}.txt`;
			await writeFile(path.join(outDir, file), result.body);
			manifest.readmes.push({
				fullName,
				requestPath: readmePath(fullName),
				status: result.status,
				headers: {
					etag: result.etag,
					ratelimitRemaining: result.remaining,
					ratelimitReset: result.reset,
				},
				file,
				bytes: Buffer.byteLength(result.body),
			});
			if ((i + 1) % 25 === 0 || i + 1 === selected.length) {
				await save();
				console.log(`  READMEs: ${i + 1}/${selected.length}`);
			}
			if (result.remaining === "0") {
				throw new Error("GitHub hourly budget spent; rerun later to finish the README capture.");
			}
			await sleep(25);
		}
	}

	await save();
	console.log(
		`\nCaptured ${manifest.ownedRepos} owned + ${manifest.starredRepos} starred repos and ${manifest.readmes.length} READMEs into ${outDir}`,
	);
}

main().catch((err: unknown) => {
	console.error(err instanceof Error ? err.message : err);
	process.exitCode = 1;
});
