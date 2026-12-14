import { ReposIngest } from "@bindings/events";
import {
  RepoIngestService,
  type IngestStatus,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/repoingest";
import type { ListedRepo } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/store";
import {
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

/** Stored repos for one relation. Never hits GitHub: the Go client does that. */
export function repoListQueryOptions(relation: RepoRelation) {
  return queryOptions({
    queryKey: ["repos", "list", relation],
    queryFn: () => RepoIngestService.List(relation, 500),
    staleTime: 30_000,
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

/** Stored repos for "owner" or "star". */
export function useRepoList(relation: RepoRelation) {
  return useQuery(repoListQueryOptions(relation));
}
