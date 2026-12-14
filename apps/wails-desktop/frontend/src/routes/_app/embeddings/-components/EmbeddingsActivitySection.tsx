import { Button } from "@/components/ui/button";
import {
  useDeadJobs,
  useDeleteDead,
  useQueueActivity,
  useRequeueDead,
} from "@/data-access-layer/worker/queue";
import { RefreshCw, RotateCcw, Trash2 } from "lucide-react";

/**
 * Queue and worker view: how many jobs are running, waiting or in retry
 * backoff, and the dead letters with a way to retry or drop them.
 */
export function EmbeddingsActivitySection() {
  const activity = useQueueActivity();
  const deadJobs = useDeadJobs();
  const requeue = useRequeueDead();
  const remove = useDeleteDead();
  const stats = activity.data;
  const dead = deadJobs.data ?? [];

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-medium">Worker activity</h2>
          <p className="text-sm text-base-content/60">
            What the ingest and embedding jobs are doing right now. Dead letters are jobs that
            failed for good and stopped moving.
          </p>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={activity.isFetching}
          onClick={() => {
            void activity.refetch();
            void deadJobs.refetch();
          }}
          data-test="embeddings-activity-refresh"
        >
          <RefreshCw
            className={activity.isFetching ? "size-4 animate-spin" : "size-4"}
            aria-hidden
          />
          Refresh
        </Button>
      </div>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4" data-test="embeddings-activity-stats">
        <Stat label="Running" value={stats?.running} hint="held by a worker now" />
        <Stat label="Waiting" value={stats?.waiting} hint="ready to run" />
        <Stat label="Delayed" value={stats?.delayed} hint="retry backoff" />
        <Stat label="Dead" value={stats?.dead} hint="gave up" />
      </div>

      {stats && stats.oldestWaitMs > 0 ? (
        <p className="text-xs text-base-content/50">
          The oldest due job has waited {formatWait(stats.oldestWaitMs)}.
        </p>
      ) : null}
      {activity.error ? (
        <p className="text-sm text-warning">Could not read the queue: {String(activity.error)}</p>
      ) : null}

      <div className="flex flex-col gap-2">
        <h3 className="text-sm font-medium">Dead letters</h3>
        {deadJobs.isPending ? (
          <p className="text-sm text-base-content/60">Loading dead letters…</p>
        ) : null}
        {deadJobs.error ? (
          <p className="text-sm text-warning">
            Could not read dead letters: {String(deadJobs.error)}
          </p>
        ) : null}
        {!deadJobs.isPending && dead.length === 0 ? (
          <p className="text-sm text-base-content/60">
            Nothing dead. Jobs that run out of retries land here.
          </p>
        ) : null}
        {dead.map((job) => (
          <article
            key={job.id}
            className="flex flex-wrap items-start justify-between gap-3 rounded-lg border border-base-content/10 p-3"
            data-test={`dead-job-${job.id}`}
          >
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <div className="flex flex-wrap items-baseline gap-x-2">
                <span className="font-mono text-xs font-medium">{job.kind}</span>
                <span className="text-xs text-base-content/40 tabular-nums">#{job.id}</span>
                {job.deadAt ? (
                  <span className="text-xs text-base-content/40">
                    {new Date(job.deadAt).toLocaleString()}
                  </span>
                ) : null}
              </div>
              <p className="line-clamp-2 text-xs text-warning">{job.error}</p>
              <p className="truncate font-mono text-[10px] text-base-content/40">{job.payload}</p>
            </div>
            <div className="flex shrink-0 items-center gap-1">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={requeue.isPending}
                onClick={() => requeue.mutate([job.id])}
                data-test={`dead-job-retry-${job.id}`}
              >
                <RotateCcw className="size-3.5" aria-hidden />
                Retry
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={remove.isPending}
                onClick={() => remove.mutate([job.id])}
                data-test={`dead-job-delete-${job.id}`}
              >
                <Trash2 className="size-3.5" aria-hidden />
                Delete
              </Button>
            </div>
          </article>
        ))}
      </div>
    </div>
  );
}

/** One queue count with its label: the numbers are the point, so they lead. */
function Stat({ label, value, hint }: { label: string; value?: number; hint?: string }) {
  return (
    <div className="flex flex-col rounded-lg border border-base-content/10 p-3">
      <span className="text-2xl leading-none font-semibold tabular-nums">{value ?? "–"}</span>
      <span className="mt-1 text-xs font-medium">{label}</span>
      {hint ? <span className="text-[10px] text-base-content/40">{hint}</span> : null}
    </div>
  );
}

/** Milliseconds as a short human wait: 12s, 4m, 2h. */
function formatWait(milliseconds: number): string {
  const seconds = Math.round(milliseconds / 1000);
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  return `${Math.round(minutes / 60)}h`;
}
