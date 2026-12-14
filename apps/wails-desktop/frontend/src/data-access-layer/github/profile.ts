import { Service as AuthService } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/auth";
import { queryOptions } from "@tanstack/react-query";

/** The fields of GitHub's `GET /user` the profile page shows. */
export type GithubProfile = {
  login: string;
  name: string | null;
  avatar_url: string;
  html_url: string;
  bio: string | null;
  company: string | null;
  location: string | null;
  blog: string | null;
  twitter_username: string | null;
  public_repos: number;
  public_gists: number;
  followers: number;
  following: number;
  created_at: string;
};

/**
 * Signed-in user's GitHub profile. The GitHub token comes from Go
 * (apps/api `get-access-token`) per call; it is never stored in the WebView.
 */
export const githubProfileQueryOptions = queryOptions({
  queryKey: ["github", "viewer-profile"],
  queryFn: async (): Promise<GithubProfile> => {
    const token = await AuthService.GithubAccessToken();
    const res = await fetch("https://api.github.com/user", {
      headers: {
        accept: "application/vnd.github+json",
        authorization: `Bearer ${token}`,
        "x-github-api-version": "2022-11-28",
      },
    });
    if (!res.ok) {
      throw new Error(`GitHub /user failed (${res.status})`);
    }
    return (await res.json()) as GithubProfile;
  },
  // The QueryClient is in memory, so a fresh app launch always refetches once.
  // Within a session, keep the profile (and its token exchange) for 30 minutes.
  staleTime: 30 * 60 * 1000,
  gcTime: 60 * 60 * 1000,
});
