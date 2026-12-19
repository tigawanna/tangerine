import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { useEmbedMissing, useEmbeddingUsage } from "@/data-access-layer/embeddings/vectors";
import { useIngestStatus, useStartIngest } from "@/data-access-layer/github/repos";
import {
  queueActivityQueryOptions,
  useResumeQueue,
  useStopAllJobs,
} from "@/data-access-layer/worker/queue";
import { useQuery } from "@tanstack/react-query";
import { Play, RotateCcw } from "lucide-react";
import { QueueControls } from "../../../-components/shell/status-bar/QueueControls";

/**
 * The top of Activity: how many repositories are searchable, with Stop, Pause,
 * Resume and Restart beside it, since this is where someone looks when
 * indexing gets in the way. Further down (IndexCoverage): how far each stage
 * of the pipeline has got and the vectors stored per model.
 */
export function IndexControls() {
  const { data: status } = useIngestStatus();
  const { data: stats } = useQuery(queueActivityQueryOptions);
  const startIngest = useStartIngest();
  const embedMissing = useEmbedMissing();
  const resumeQueue = useResumeQueue();
  const stopAll = useStopAllJobs();
  const counts = status?.counts;
  const repos = counts?.repos ?? 0;
  const paused = (stats?.pausedUntil ?? 0) > Date.now();
  // An unfinished crawl resumes from its last page; a finished one would start
  // over, so Resume only re-crawls when Go still has a run open.
  const crawlOpen = (status?.runs ?? []).some((run) => run.finishedAt == null);
  const resuming = resumeQueue.isPending || startIngest.isPending || embedMissing.isPending;
  const restarting = stopAll.isPending || resuming;
  const actionError = resumeQueue.error ?? startIngest.error ?? embedMissing.error ?? stopAll.error;

  /** Ends a pause, resumes an open crawl and queues every repo still missing
      a vector. Go dedups the jobs, so a repeated click does not pile them up. */
  async function resumeIndexing() {
    await resumeQueue.mutateAsync();
    if (crawlOpen) await startIngest.mutateAsync();
    await embedMissing.mutateAsync();
  }

  /** Drops what is queued (e.g. a job stuck on a bad payload), then resumes. */
  async function restartIndexing() {
    await stopAll.mutateAsync();
    await resumeIndexing();
  }

  /** The mutation keeps its error for the message below; this only stops an
      unhandled rejection when a Go call fails. */
  function run(action: () => Promise<void>) {
    void action().catch(() => {});
  }

  return (
    <section className="flex flex-col gap-5" data-test="embeddings-indexes">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="min-w-64 flex-1 text-sm text-base-content/60">
          <span className="text-base-content tabular-nums">{counts?.embedded ?? 0}</span> of{" "}
          <span className="tabular-nums">{repos}</span> repositories are searchable by meaning.
        </p>
        <div className="flex flex-wrap items-center gap-1">
          <QueueControls />
          {/* While paused, QueueControls already offers Resume. */}
          {paused ? null : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={resuming}
              onClick={() => run(resumeIndexing)}
              title="Continue the crawl and embed every repository still missing a vector"
              data-test="embeddings-resume-indexing"
            >
              <Play className="size-3.5" aria-hidden />
              Resume
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={restarting}
            onClick={() => run(restartIndexing)}
            title="Stop running jobs and queue indexing again from where it stopped"
            data-test="embeddings-restart-indexing"
          >
            <RotateCcw
              className={restarting ? "size-3.5 motion-safe:animate-spin" : "size-3.5"}
              aria-hidden
            />
            Restart
          </Button>
        </div>
      </div>

      {actionError ? (
        <p className="text-sm text-warning">Could not resume indexing: {String(actionError)}</p>
      ) : null}
    </section>
  );
}

/** How far each pipeline stage has got, and every model with vectors stored. */
export function IndexCoverage() {
  const { data: status } = useIngestStatus();
  const usage = useEmbeddingUsage();
  const counts = status?.counts;
  const repos = counts?.repos ?? 0;
  const stages = [
    {
      label: "Repositories fetched",
      value: repos,
      hint: `${counts?.owned ?? 0} owned, ${counts?.starred ?? 0} starred`,
    },
    { label: "READMEs read", value: counts?.enriched ?? 0, hint: "Text the model embeds" },
    {
      label: "Embedded",
      value: counts?.embedded ?? 0,
      hint: status?.embeddingModel || "No model in use",
    },
  ];
  return (
    <section className="flex flex-col gap-5" data-test="embeddings-index-coverage">
      <table className="w-full text-sm" data-test="embeddings-index-stages">
        <thead className="text-xs text-base-content/50">
          <tr className="border-b border-base-content/10">
            <th className="py-1.5 text-left font-normal">Stage</th>
            <th className="w-1/3 py-1.5 font-normal" aria-label="Coverage" />
            <th className="py-1.5 text-right font-normal">Repositories</th>
          </tr>
        </thead>
        <tbody>
          {stages.map((stage) => (
            <tr key={stage.label} className="border-b border-base-content/5 last:border-b-0">
              <td className="py-2">
                <div>{stage.label}</div>
                <div className="text-xs text-base-content/50">{stage.hint}</div>
              </td>
              <td className="py-2 pr-4">
                <Progress value={repos > 0 ? (stage.value / repos) * 100 : 0} className="h-1" />
              </td>
              <td className="py-2 text-right tabular-nums text-base-content/60">
                {stage.value} / {repos}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      <div className="flex flex-col gap-2">
        <h3 className="text-xs font-medium tracking-wide text-base-content/50 uppercase">
          Vectors stored per model
        </h3>
        {(usage.data ?? []).length === 0 ? (
          <p className="text-sm text-base-content/60">No vectors stored yet.</p>
        ) : (
          <ul className="flex flex-col divide-y divide-base-content/10 rounded-lg border border-base-content/10">
            {(usage.data ?? []).map((row) => (
              <li key={row.model} className="flex items-center justify-between px-3 py-2 text-sm">
                <span className="font-mono text-xs">{row.model}</span>
                <span className="tabular-nums text-base-content/60">{row.rows} vectors</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
