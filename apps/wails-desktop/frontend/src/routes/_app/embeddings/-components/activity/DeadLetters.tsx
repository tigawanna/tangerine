import { Button } from "@/components/ui/button";
import { DataPager } from "@/components/data-pager";
import {
  QueuePageSize,
  useDeadJobs,
  useDeleteDead,
  useQueueActivity,
  useRequeueDead,
} from "@/data-access-layer/worker/queue";
import { RotateCcw, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";

/** Jobs that ran out of retries, with a way to retry or drop each one. */
export function DeadLetters() {
  const { data: stats } = useQueueActivity();
  const [deadPage, setDeadPage] = useState(0);
  const deadJobs = useDeadJobs(deadPage * QueuePageSize);
  const requeue = useRequeueDead();
  const remove = useDeleteDead();
  const dead = deadJobs.data ?? [];
  const deadTotal = stats?.dead ?? 0;

  // A page can empty out under the user as letters are retried or deleted.
  useEffect(() => {
    if (deadPage > 0 && deadPage * QueuePageSize >= deadTotal) {
      setDeadPage(Math.max(0, Math.ceil(deadTotal / QueuePageSize) - 1));
    }
  }, [deadPage, deadTotal]);

  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-xs font-medium tracking-wide text-base-content/50 uppercase">
        Dead letters
      </h3>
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
  );
}
