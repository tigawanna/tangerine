import { Button } from "@/components/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { DataPager } from "@/components/data-pager";
import { cn } from "@/lib/utils";
import {
  QueuePageSize,
  useCancelJob,
  useForceRunNow,
  useQueueActivity,
  useQueueJobs,
  type QueueJob,
} from "@/data-access-layer/worker/queue";
import { Ban, ChevronRight, Play } from "lucide-react";
import { useEffect, useState } from "react";

/**
 * The worker, live: how many jobs are running, waiting or in retry backoff,
 * and the messages behind those counts (cancellable, forceable). The queries
 * poll every 5 s, so there is no refresh button. Dead letters are below, in
 * DeadLetters.
 *
 * Everything here keeps a fixed height while the numbers tick, because the
 * gauges and controls below would jump with it: the wait line always renders,
 * the job list is collapsed by default, rows are one fixed height, and once
 * opened the list always holds a full page of rows (padded with blank slots)
 * above a pager that is always there.
 */
export function QueueSection() {
  const activity = useQueueActivity();
  const stats = activity.data;
  const [livePage, setLivePage] = useState(0);
  const [listOpen, setListOpen] = useState(false);
  const jobs = useQueueJobs(livePage * QueuePageSize);
  const forceRunNow = useForceRunNow();
  const cancelJob = useCancelJob();
  const live = jobs.data ?? [];
  const liveTotal = stats ? stats.running + stats.waiting + stats.delayed : 0;
  const showEmpty = !jobs.isPending && live.length === 0;
  // Blank slots that pad the open list to a full page; the empty message takes one.
  const fillerRows = Math.max(0, QueuePageSize - live.length - (showEmpty ? 1 : 0));

  // A page can empty out under the user as jobs finish or are cancelled.
  useEffect(() => {
    if (livePage > 0 && livePage * QueuePageSize >= liveTotal) {
      setLivePage(Math.max(0, Math.ceil(liveTotal / QueuePageSize) - 1));
    }
  }, [livePage, liveTotal]);

  function cancel(id: number, kind: string) {
    const confirmed = window.confirm(
      `Cancel ${kind} #${id}? A running job is stopped; a queued one is dropped.`,
    );
    if (confirmed) cancelJob.mutate(id);
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4" data-test="embeddings-activity-stats">
        <Stat label="Running" value={stats?.running} hint="held by a worker now" />
        <Stat label="Waiting" value={stats?.waiting} hint="ready to run" />
        <Stat label="Delayed" value={stats?.delayed} hint="retry backoff" />
        <Stat label="Dead" value={stats?.dead} hint="gave up" />
      </div>

      <p className="text-xs text-base-content/50 tabular-nums" data-test="queue-oldest-wait">
        {oldestWaitLine(stats)}
      </p>
      {activity.error ? (
        <p className="text-sm text-warning">Could not read the queue: {String(activity.error)}</p>
      ) : null}

      <Collapsible open={listOpen} onOpenChange={setListOpen} className="flex flex-col gap-2">
        <CollapsibleTrigger asChild>
          <button
            type="button"
            className="group flex w-fit items-center gap-1 text-xs font-medium tracking-wide text-base-content/50 uppercase hover:text-base-content"
            data-test="queue-jobs-toggle"
          >
            <ChevronRight
              className="size-3.5 transition-transform group-data-[state=open]:rotate-90"
              aria-hidden
            />
            In the queue
            <span className="tabular-nums normal-case">({liveTotal})</span>
          </button>
        </CollapsibleTrigger>
        <CollapsibleContent className="flex flex-col gap-2" data-test="queue-jobs-list">
          {jobs.error ? (
            <p className="text-sm text-warning">Could not read the queue: {String(jobs.error)}</p>
          ) : null}
          {showEmpty ? (
            <p className={cn("flex items-center text-sm text-base-content/60", queueRowHeight)}>
              Nothing queued. The worker is idle.
            </p>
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
          {/* Always a full page tall, so jobs arriving or finishing never move
              the pager or anything below the list. */}
          {Array.from({ length: fillerRows }, (_, index) => (
            <div key={`filler-${index}`} className={queueRowHeight} aria-hidden />
          ))}
          {forceRunNow.error || cancelJob.error ? (
            <p className="text-sm text-warning">
              Could not update the job: {String(forceRunNow.error ?? cancelJob.error)}
            </p>
          ) : null}
          <DataPager
            page={livePage}
            pageSize={QueuePageSize}
            total={liveTotal}
            onPageChange={setLivePage}
            label="jobs"
            testId="queue-jobs-pager"
          />
        </CollapsibleContent>
      </Collapsible>
    </div>
  );
}

/** The line under the counts; always one line tall, so it never pushes the list. */
function oldestWaitLine(stats: { oldestWaitMs: number } | undefined): string {
  if (!stats || stats.oldestWaitMs <= 0) return "No job is waiting.";
  return `The oldest due job has waited ${formatWait(stats.oldestWaitMs)}.`;
}

/** Every queue row is this tall, error or not, so rows never change height. */
const queueRowHeight = "h-14";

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
      className={cn(
        "flex items-center gap-3 overflow-hidden rounded-lg border border-base-content/10 px-3",
        queueRowHeight,
      )}
      data-test={`queue-job-${job.id}`}
    >
      <span className={cn("size-2 shrink-0 rounded-full", stateDot(job.state))} aria-hidden />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex min-w-0 items-baseline gap-x-2 whitespace-nowrap">
          <span className="font-mono text-xs font-medium">{job.kind}</span>
          <span className="text-xs text-base-content/40 tabular-nums">#{job.id}</span>
          {job.attempt > 0 ? (
            <span className="text-xs text-base-content/40">attempt {job.attempt}</span>
          ) : null}
          {job.error ? (
            <span className="min-w-0 truncate text-xs text-warning" title={job.error}>
              {job.error}
            </span>
          ) : null}
        </div>
        <p className="truncate font-mono text-[10px] text-base-content/40" title={job.payload}>
          {job.payload}
        </p>
      </div>
      <div className="flex shrink-0 flex-col items-end gap-1">
        <span className="text-xs text-base-content/50 tabular-nums">{jobTiming(job)}</span>
        <div className="flex items-center gap-0.5">
          {/* Hidden, not removed, while running: the column keeps its width. */}
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            title="Run now"
            aria-label={`Run ${job.kind} #${job.id} now`}
            aria-hidden={job.state === "running"}
            tabIndex={job.state === "running" ? -1 : undefined}
            className={job.state === "running" ? "invisible" : undefined}
            disabled={busy || job.state === "running"}
            onClick={onRunNow}
            data-test={`queue-job-run-${job.id}`}
          >
            <Play className="size-3.5" aria-hidden />
          </Button>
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
