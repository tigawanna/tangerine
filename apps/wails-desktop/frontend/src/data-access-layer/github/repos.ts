import { ReposIngest } from "@bindings/events";
import {
  RepoIngestService,
  type IngestStatus,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/repoingest";
import type {
  ListedRepo,
  RelatedRepo,
  RepoDetail,
  SearchedRepo,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/store";
import {
  keepPreviousData,
  type QueryClient,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";

export type { IngestStatus, ListedRepo, RelatedRepo, RepoDetail, SearchedRepo };

/** The two relations the ingest crawls. Both are read from the local store. */
export type RepoRelation = "owner" | "star";

/** Search relation filter: "" searches everything, otherwise one relation. */
export type SearchRelation = "" | RepoRelation;

export const ingestStatusQueryOptions = queryOptions({
  queryKey: ["repos", "status"],
  queryFn: () => RepoIngestService.Status(),
  // Go emits repos:ingest while jobs run; between events this is cheap anyway.
  staleTime: 2_000,
});

/** Rows per page for every repo list; the DOM is not virtualized. */
export const RepoPageSize = 50;

/**
 * Stored repos for one relation, one page at a time. Never hits GitHub: the Go
 * client does that. `offset` is `page * RepoPageSize`.
 */
export function repoListQueryOptions(relation: RepoRelation, offset: number) {
  return queryOptions({
    queryKey: ["repos", "list", relation, offset],
    queryFn: () => RepoIngestService.List(relation, RepoPageSize, offset),
    // Navigating between tabs remounts the lists: three minutes keeps a
    // visited page on screen without a skeleton refetch, while an ingest
    // still invalidates ["repos"] the moment it writes.
    staleTime: 3 * 60_000,
    // Keep the current page on screen while the next one loads.
    placeholderData: keepPreviousData,
  });
}

/**
 * Go throttles repos:ingest to one event a second; refresh the status and both
 * lists when it arrives. This keeps the UI current during a crawl without
 * polling GitHub or the local store on a timer.
 */
export function subscribeToIngestProgress(queryClient: QueryClient): () => void {
  return Events.On(ReposIngest, () => {
    void queryClient.invalidateQueries({ queryKey: ["repos"] });
  });
}

/** Kick off a full crawl. Progress arrives through the repos:ingest subscription. */
export function useStartIngest() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => RepoIngestService.StartIngest(),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["repos"] }),
  });
}

/** Fetch the newest changes now, ignoring the once-a-day dedup. */
export function useRefreshLatest() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => RepoIngestService.StartLatestRefresh(true),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["repos"] }),
  });
}

/**
 * Star or unstar on GitHub; Go mirrors it into the local store, so
 * invalidating the repo queries brings back the new starred state and counts.
 */
export function useSetRepoStarred() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ fullName, starred }: { fullName: string; starred: boolean }) =>
      RepoIngestService.SetStarred(fullName, starred),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["repos"] }),
  });
}

/**
 * Delete one of the viewer's repos on GitHub and locally. The result says
 * whether the token was missing delete_repo (check needsDeleteRepoScope);
 * only a real delete invalidates the lists.
 */
export function useDeleteRepo() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (fullName: string) => RepoIngestService.DeleteRepo(fullName),
    onSuccess: (result) => {
      if (!result.deleted) return;
      void queryClient.invalidateQueries({ queryKey: ["repos"] });
    },
  });
}

/** Current ingest state, for progress and rate-limit messaging. */
export function useIngestStatus() {
  return useQuery(ingestStatusQueryOptions);
}

/** Stored repos for "owner" or "star", one page at a time. */
export function useRepoList(relation: RepoRelation, offset: number) {
  return useQuery(repoListQueryOptions(relation, offset));
}

/** One stored repo with its README, for the detail page. */
export function repoDetailQueryOptions(fullName: string) {
  return queryOptions({
    queryKey: ["repos", "detail", fullName],
    queryFn: () => RepoIngestService.Detail(fullName),
    staleTime: 30_000,
  });
}

/**
 * The viewer's other starred repos nearest to id in the current embedding
 * model's space. Empty until this repo and its neighbours are embedded.
 */
export function relatedReposQueryOptions(id: number, limit = 8) {
  return queryOptions({
    queryKey: ["repos", "related", id, limit],
    queryFn: () => RepoIngestService.Related(id, limit),
    staleTime: 60_000,
  });
}

/** Detail-page reads: the repo row and its embedding neighbours. */
export function useRepoDetail(fullName: string) {
  return useQuery(repoDetailQueryOptions(fullName));
}

export function useRelatedRepos(id: number, limit = 8) {
  return useQuery(relatedReposQueryOptions(id, limit));
}

/**
 * Semantic search: the query is embedded on-device in Go, then the store ranks
 * the viewer's repos by cosine similarity. Disabled on an empty query, and
 * keeps the previous hits while the next query embeds.
 */
export function searchReposQueryOptions(query: string, relation: SearchRelation, limit = 20) {
  return queryOptions({
    queryKey: ["repos", "search", query, relation, limit],
    queryFn: () => RepoIngestService.Search(query, relation, limit),
    enabled: query.trim().length > 0,
    staleTime: 60_000,
    placeholderData: keepPreviousData,
  });
}

export function useSearchRepos(query: string, relation: SearchRelation, limit = 20) {
  return useQuery(searchReposQueryOptions(query, relation, limit));
}
