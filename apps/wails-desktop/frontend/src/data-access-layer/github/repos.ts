import { ReposSync } from "@bindings/events";
import {
  RepoSyncService,
  type RepoSyncStatus,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/reposync";
import type { ListedRepo } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/store";
import {
  type QueryClient,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";

export type { ListedRepo, RepoSyncStatus };

/** The two relations the sync crawls. Both are read from the local store. */
export type RepoRelation = "owner" | "star";

export const syncStatusQueryOptions = queryOptions({
  queryKey: ["repos", "status"],
  queryFn: () => RepoSyncService.Status(),
  // Go emits repos:sync while jobs run; between events this is cheap anyway.
  staleTime: 2_000,
});

/** Stored repos for one relation. Never hits GitHub: the Go client does that. */
export function repoListQueryOptions(relation: RepoRelation) {
  return queryOptions({
    queryKey: ["repos", "list", relation],
    queryFn: () => RepoSyncService.List(relation, 500),
    staleTime: 30_000,
  });
}

/**
 * Go throttles repos:sync to one event a second; refresh the status and both
 * lists when it arrives. This is what keeps the UI current during a crawl
 * without polling GitHub or the local store on a timer.
 */
export function subscribeToRepoSync(queryClient: QueryClient): () => void {
  return Events.On(ReposSync, () => {
    void queryClient.invalidateQueries({ queryKey: ["repos"] });
  });
}

/** Kick off a crawl. Progress arrives through the repos:sync subscription. */
export function useSyncRepos() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => RepoSyncService.Start(),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["repos"] }),
  });
}

/** Current sync state, for progress and rate-limit messaging. */
export function useSyncStatus() {
  return useQuery(syncStatusQueryOptions);
}

/** Stored repos for "owner" or "star". */
export function useRepoList(relation: RepoRelation) {
  return useQuery(repoListQueryOptions(relation));
}
