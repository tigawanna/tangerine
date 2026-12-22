/**
 * URL shape of the /repos and /stars lists. The search text lives in the URL,
 * not in component state, so opening a result and coming back (Back, or the
 * list's tab) lands on the same results instead of an empty box.
 */
export type RepoListSearch = {
  q?: string;
};

export function validateRepoListSearch(search: Record<string, unknown>): RepoListSearch {
  return {
    q: typeof search.q === "string" && search.q.trim() !== "" ? search.q : undefined,
  };
}
