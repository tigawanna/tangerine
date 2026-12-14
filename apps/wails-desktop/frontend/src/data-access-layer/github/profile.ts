import { keepPreviousData, queryOptions } from "@tanstack/react-query";
import type { ListedRepo } from "./repos";
import { githubRest, githubRestPage } from "./rest";

/** Rows per page for GitHub-backed lists (people, other users' repos). */
export const GithubPageSize = 30;

/** The fields of GitHub's user object the profile pages show (GET /user or /users/{login}). */
export type GithubUserProfile = {
  login: string;
  id: number;
  name: string | null;
  avatar_url: string;
  html_url: string;
  /** "User" or "Organization". */
  type: string;
  bio: string | null;
  company: string | null;
  location: string | null;
  blog: string | null;
  email: string | null;
  twitter_username: string | null;
  public_repos: number;
  public_gists: number;
  followers: number;
  following: number;
  created_at: string;
};

/**
 * A follower/following list item: GitHub's "simple user" object. Unlike the
 * GraphQL web version it has no name or bio, only the login, avatar and type.
 */
export type GithubUserSummary = {
  login: string;
  id: number;
  avatar_url: string;
  html_url: string;
  type: string;
};

/** The parts of GitHub's repository object a RepoCard needs. */
export type GithubRepoSummary = {
  id: number;
  name: string;
  full_name: string;
  owner: { login: string };
  description: string | null;
  html_url: string;
  language: string | null;
  topics?: string[] | null;
  stargazers_count: number;
  forks_count: number;
  private: boolean;
  fork: boolean;
  archived: boolean;
  pushed_at: string | null;
};

/**
 * The signed-in viewer's GitHub profile (login omitted) or another user's
 * (GET /users/{login}). The token comes from Go per call; it is never stored
 * in the WebView.
 */
export function githubUserProfileQueryOptions(login?: string) {
  return queryOptions({
    queryKey: ["github", "user-profile", login ?? null],
    queryFn: () =>
      githubRest<GithubUserProfile>(login ? `/users/${encodeURIComponent(login)}` : "/user"),
    // The QueryClient is in memory, so a fresh app launch always refetches once.
    // Within a session, keep the profile (and its token exchange) for 30 minutes.
    staleTime: 30 * 60 * 1000,
    gcTime: 60 * 60 * 1000,
  });
}

export type PeopleRelation = "followers" | "following";

/**
 * One page of the viewer's followers/following (login omitted) or another
 * user's. Followers and following are paged like any GitHub REST list.
 */
export function githubPeopleQueryOptions(
  relation: PeopleRelation,
  login: string | undefined,
  page: number,
) {
  return queryOptions({
    queryKey: ["github", "people", relation, login ?? null, page],
    queryFn: () =>
      githubRestPage<GithubUserSummary>(
        `${login ? `/users/${encodeURIComponent(login)}` : "/user"}/${relation}`,
        page,
        GithubPageSize,
      ),
    staleTime: 5 * 60 * 1000,
    placeholderData: keepPreviousData,
  });
}

export type UserRepoRelation = "repos" | "starred";

/**
 * One page of another user's public repos or stars. The viewer's own library
 * reads the local store instead (data-access-layer/github/repos.ts).
 */
export function githubUserRepoQueryOptions(
  relation: UserRepoRelation,
  login: string,
  page: number,
) {
  return queryOptions({
    queryKey: ["github", "user-repos", relation, login, page],
    queryFn: () =>
      githubRestPage<GithubRepoSummary>(
        `/users/${encodeURIComponent(login)}/${relation === "repos" ? "repos" : "starred"}`,
        page,
        GithubPageSize,
        relation === "repos" ? { sort: "pushed", direction: "desc" } : undefined,
      ),
    staleTime: 5 * 60 * 1000,
    placeholderData: keepPreviousData,
  });
}

/** GitHub REST repo as the local-store ListedRepo the shared RepoCard renders. */
export function githubRepoToListed(repo: GithubRepoSummary): ListedRepo {
  return {
    id: repo.id,
    fullName: repo.full_name,
    description: repo.description,
    htmlUrl: repo.html_url,
    language: repo.language,
    topics: repo.topics ?? [],
    stars: repo.stargazers_count,
    forks: repo.forks_count,
    private: repo.private,
    fork: repo.fork,
    archived: repo.archived,
    pushedAt: repo.pushed_at,
    // A REST repo has no local README/star row: only the GitHub card fields show.
    starredAt: null,
    hasReadme: false,
    viewerStarred: false,
    viewerOwns: false,
  };
}
