import { Button } from "@/components/ui/button";
import { DataPager } from "@/components/data-pager";
import { cn } from "@/lib/utils";
import {
  QueuePageSize,
  useCancelJob,
  useDeadJobs,
  useDeleteDead,
  useForceRunNow,
  useQueueActivity,
  useQueueJobs,
  useRequeueDead,
  type QueueJob,
} from "@/data-access-layer/worker/queue";
import { Ban, Play, RefreshCw, RotateCcw, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";

/**
 * Queue and worker view: how many jobs are running, waiting or in retry
 * backoff, the live messages behind those counts (cancellable, forceable),
 * and the dead letters with a way to retry or drop them.
 */
export function EmbeddingsActivitySection() {
  const activity = useQueueActivity();
  const stats = activity.data;
  const [livePage, setLivePage] = useState(0);
  const [deadPage, setDeadPage] = useState(0);
  const jobs = useQueueJobs(livePage * QueuePageSize);
  const deadJobs = useDeadJobs(deadPage * QueuePageSize);
  const forceRunNow = useForceRunNow();
  const cancelJob = useCancelJob();
  const requeue = useRequeueDead();
  const remove = useDeleteDead();
  const live = jobs.data ?? [];
  const dead = deadJobs.data ?? [];
  const liveTotal = stats ? stats.running + stats.waiting + stats.delayed : 0;
  const deadTotal = stats?.dead ?? 0;

  // A page can empty out under the user as jobs finish or are cancelled.
  useEffect(() => {
    if (livePage > 0 && livePage * QueuePageSize >= liveTotal) {
      setLivePage(Math.max(0, Math.ceil(liveTotal / QueuePageSize) - 1));
    }
  }, [livePage, liveTotal]);
  useEffect(() => {
    if (deadPage > 0 && deadPage * QueuePageSize >= deadTotal) {
      setDeadPage(Math.max(0, Math.ceil(deadTotal / QueuePageSize) - 1));
    }
  }, [deadPage, deadTotal]);

  function cancel(id: number, kind: string) {
    const confirmed = window.confirm(
      `Cancel ${kind} #${id}? A running job is stopped; a queued one is dropped.`,
    );
    if (confirmed) cancelJob.mutate(id);
  }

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
            void jobs.refetch();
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
        <h3 className="text-sm font-medium">In the queue</h3>
        {jobs.error ? (
          <p className="text-sm text-warning">Could not read the queue: {String(jobs.error)}</p>
        ) : null}
        {!jobs.isPending && live.length === 0 ? (
          <p className="text-sm text-base-content/60">Nothing queued. The worker is idle.</p>
        ) : null}
        {live.map((job) => (
          <QueueJobRow
            key={job.id}
            job={job}
            busy={forceRunNow.isPending || cancelJob.isPending}
            onRunNow={() => forceRunNow.mutate(job.id)}
            onCancel={() => cancel(job.id, job.kind)}
          />
        ))}
        {forceRunNow.error || cancelJob.error ? (
          <p className="text-sm text-warning">
            Could not update the job: {String(forceRunNow.error ?? cancelJob.error)}
          </p>
        ) : null}
        {liveTotal > 0 ? (
          <DataPager
            page={livePage}
            pageSize={QueuePageSize}
            total={liveTotal}
            onPageChange={setLivePage}
            label="jobs"
            testId="queue-jobs-pager"
          />
        ) : null}
      </div>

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
        {deadTotal > 0 ? (
          <DataPager
            page={deadPage}
            pageSize={QueuePageSize}
            total={deadTotal}
            onPageChange={setDeadPage}
            label="dead letters"
            testId="queue-dead-pager"
          />
        ) : null}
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

/** One live message: kind, state, the repo it works on, and its last error. */
function QueueJobRow({
  job,
  busy,
  onRunNow,
  onCancel,
}: {
  job: QueueJob;
  busy: boolean;
  onRunNow: () => void;
  onCancel: () => void;
}) {
  return (
    <article
      className="flex items-start gap-3 rounded-lg border border-base-content/10 px-3 py-2"
      data-test={`queue-job-${job.id}`}
    >
      <span
        className={cn("mt-1.5 size-2 shrink-0 rounded-full", stateDot(job.state))}
        aria-hidden
      />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <span className="font-mono text-xs font-medium">{job.kind}</span>
          <span className="text-xs text-base-content/40 tabular-nums">#{job.id}</span>
          {job.attempt > 0 ? (
            <span className="text-xs text-base-content/40">attempt {job.attempt}</span>
          ) : null}
        </div>
        <p className="truncate font-mono text-[10px] text-base-content/40">{job.payload}</p>
        {job.error ? <p className="line-clamp-1 text-xs text-warning">{job.error}</p> : null}
      </div>
      <div className="flex shrink-0 flex-col items-end gap-1">
        <span className="text-xs text-base-content/50 tabular-nums">{jobTiming(job)}</span>
        <div className="flex items-center gap-0.5">
          {job.state === "running" ? null : (
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              title="Run now"
              aria-label={`Run ${job.kind} #${job.id} now`}
              disabled={busy}
              onClick={onRunNow}
              data-test={`queue-job-run-${job.id}`}
            >
              <Play className="size-3.5" aria-hidden />
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            title="Cancel"
            aria-label={`Cancel ${job.kind} #${job.id}`}
            disabled={busy}
            onClick={onCancel}
            data-test={`queue-job-cancel-${job.id}`}
          >
            <Ban className="size-3.5" aria-hidden />
          </Button>
        </div>
      </div>
    </article>
  );
}

function stateDot(state: QueueJob["state"]): string {
  if (state === "running") return "bg-success";
  if (state === "delayed") return "bg-warning";
  return "bg-base-content/30";
}

/** What the row's right edge says: running now, retrying in Nm, or ready. */
function jobTiming(job: QueueJob): string {
  if (job.state === "running") return "running";
  if (job.state === "delayed") {
    const wait = new Date(job.runAt).getTime() - Date.now();
    return wait > 0 ? `retry in ${formatWait(wait)}` : "retrying";
  }
  return "ready";
}

/** Milliseconds as a short human wait: 12s, 4m, 2h. */
function formatWait(milliseconds: number): string {
  const seconds = Math.round(milliseconds / 1000);
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  return `${Math.round(minutes / 60)}h`;
}
