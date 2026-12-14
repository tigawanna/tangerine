import { ReposIngest } from "@bindings/events";
import {
  RepoIngestService,
  type IngestStatus,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/repoingest";
import type { ListedRepo } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/store";
import {
  keepPreviousData,
  type QueryClient,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";

export type { IngestStatus, ListedRepo };

/** The two relations the ingest crawls. Both are read from the local store. */
export type RepoRelation = "owner" | "star";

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
    staleTime: 30_000,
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

/** Current ingest state, for progress and rate-limit messaging. */
export function useIngestStatus() {
  return useQuery(ingestStatusQueryOptions);
}

/** Stored repos for "owner" or "star", one page at a time. */
export function useRepoList(relation: RepoRelation, offset: number) {
  return useQuery(repoListQueryOptions(relation, offset));
}
