import {
  JobQueueService,
  type DeadJob,
  type Stats,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker";
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

export type { DeadJob, Stats };

/**
 * Queue backlog. Polled every few seconds, but only while its tab is visible:
 * Activity unmounts effects of hidden panels, so a parked tab stops polling.
 */
export const queueActivityQueryOptions = queryOptions({
  queryKey: ["worker", "activity"],
  queryFn: () => JobQueueService.Activity(),
  refetchInterval: 5_000,
});

/** Dead letters: jobs that failed for good. */
export const deadJobsQueryOptions = queryOptions({
  queryKey: ["worker", "dead"],
  queryFn: () => JobQueueService.DeadJobs(50),
});

export function useQueueActivity() {
  return useQuery(queueActivityQueryOptions);
}

export function useDeadJobs() {
  return useQuery(deadJobsQueryOptions);
}

/** Puts dead letters back in the queue (e.g. after a model download). */
export function useRequeueDead() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (ids: number[]) => JobQueueService.RequeueDead(ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
}

/** Drops dead letters for good. */
export function useDeleteDead() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (ids: number[]) => JobQueueService.DeleteDead(ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
}
