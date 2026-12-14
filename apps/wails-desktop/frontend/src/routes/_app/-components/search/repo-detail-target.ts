import type { SearchedRepo } from "@/data-access-layer/github/repos";
import { splitRepoFullName } from "../repo-format";

/**
 * Router target for a search hit. The detail route lives under /stars, but it
 * reads any repo in the viewer's library by full name, owned or starred.
 */
export function repoDetailTarget(hit: SearchedRepo) {
  const { owner, name } = splitRepoFullName(hit.repo.fullName);
  return { to: "/stars/$owner/$repoName", params: { owner, repoName: name } } as const;
}
