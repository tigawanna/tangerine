import {
  JobQueueService,
  type DeadJob,
  type QueueJob,
  type Stats,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/worker";
import {
  keepPreviousData,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

export type { DeadJob, QueueJob, Stats };

/** Rows per page for the queue lists; the DOM is not virtualized. */
export const QueuePageSize = 10;

/**
 * Queue backlog. Polled every few seconds, but only while its tab is visible:
 * Activity unmounts effects of hidden panels, so a parked tab stops polling.
 */
export const queueActivityQueryOptions = queryOptions({
  queryKey: ["worker", "activity"],
  queryFn: () => JobQueueService.Activity(),
  refetchInterval: 5_000,
});

/** One page of live messages: running, waiting and delayed. */
export function queueJobsQueryOptions(offset: number, limit = QueuePageSize) {
  return queryOptions({
    queryKey: ["worker", "jobs", limit, offset],
    queryFn: () => JobQueueService.Jobs(limit, offset),
    refetchInterval: 5_000,
    // Keep the old page on screen while the next loads, or the list empties
    // for a beat and everything below it jumps.
    placeholderData: keepPreviousData,
  });
}

/** One page of dead letters: jobs that failed for good. */
export function deadJobsQueryOptions(offset: number, limit = QueuePageSize) {
  return queryOptions({
    queryKey: ["worker", "dead", limit, offset],
    queryFn: () => JobQueueService.DeadJobs(limit, offset),
    placeholderData: keepPreviousData,
  });
}

export function useQueueActivity() {
  return useQuery(queueActivityQueryOptions);
}

export function useQueueJobs(offset: number) {
  return useQuery(queueJobsQueryOptions(offset));
}

export function useDeadJobs(offset: number) {
  return useQuery(deadJobsQueryOptions(offset));
}

/** Makes a delayed message due now, without waiting out its backoff. */
export function useForceRunNow() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => JobQueueService.ForceRunNow(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
}

/** Stops a job: cancels it when running, drops it when only queued. */
export function useCancelJob() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => JobQueueService.CancelJob(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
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

/** Holds every job for `minutes`; running ones are handed back for later. */
export function usePauseQueue() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (minutes: number) => JobQueueService.Pause(minutes),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
}

/** Ends a pause and runs what it held back. */
export function useResumeQueue() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => JobQueueService.Resume(),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
}

/** Cancels running jobs and drops the backlog; the next sync re-queues. */
export function useStopAllJobs() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => JobQueueService.StopAll(),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["worker"] }),
  });
}
