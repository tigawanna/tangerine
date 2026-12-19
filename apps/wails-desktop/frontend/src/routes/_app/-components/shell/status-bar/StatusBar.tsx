/* The strip under the page, as in an editor: background work on the left
   (nothing at all when idle), the embedding model in use on the right.
   Clicking the work opens a popover with progress, Stop all and Pause, so
   list rows and refresh buttons don't have to carry spinners. */
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import {
  cancelModelDownload,
  useActiveEmbeddingModel,
} from "@/data-access-layer/embeddings/models";
import {
  subscribeToRuntimeProgress,
  type Progress as RuntimeProgress,
} from "@/data-access-layer/embeddings/runtime";
import { useIngestStatus } from "@/data-access-layer/github/repos";
import { useTelemetryLive } from "@/data-access-layer/telemetry/telemetry";
import { queueActivityQueryOptions } from "@/data-access-layer/worker/queue";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { CircleAlert, LoaderCircle, Pause, X } from "lucide-react";
import { useEffect, useState } from "react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { backgroundTasks, type BackgroundTask } from "./background-tasks";
import { PerfItem } from "./PerfItem";
import { QueueControls } from "./QueueControls";
import { VersionItem } from "./VersionItem";

const itemClass =
  "flex h-full items-center gap-1.5 px-2 text-xs text-base-content/70 hover:bg-base-content/10 hover:text-base-content";

function useRuntimeProgress() {
  const [progress, setProgress] = useState<RuntimeProgress | null>(null);
  useEffect(() => subscribeToRuntimeProgress(setProgress), []);
  return progress;
}

function TaskIcon({ task }: { task: BackgroundTask }) {
  if (task.state === "paused") return <Pause className="size-3" aria-hidden />;
  if (task.state === "waiting") return <CircleAlert className="size-3 text-warning" aria-hidden />;
  return <LoaderCircle className="size-3 motion-safe:animate-spin" aria-hidden />;
}

export function StatusBar() {
  // The status bar is always mounted, so it owns the one telemetry event
  // subscription that feeds the readout and Settings → Performance.
  useTelemetryLive();
  const progress = useRuntimeProgress();
  const { data: stats } = useQuery(queueActivityQueryOptions);
  const { data: status } = useIngestStatus();
  const { data: activeModel } = useActiveEmbeddingModel();
  const tasks = backgroundTasks({
    progress,
    stats,
    rateLimitedUntil: status?.rateLimitedUntil,
    rateLimitReason: status?.rateLimitReason,
  });
  const lead = tasks[0];

  return (
    <footer
      className="flex h-6 shrink-0 items-stretch justify-between border-t border-base-content/10 bg-base-200"
      data-test="status-bar"
    >
      {lead ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button type="button" className={itemClass} data-test="status-bar-tasks">
              <TaskIcon task={lead} />
              <span className="max-w-72 truncate">
                {lead.percent === undefined ? lead.title : `${lead.title} ${lead.percent}%`}
                {tasks.length > 1 ? ` +${tasks.length - 1}` : ""}
              </span>
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side="top"
            align="start"
            className="w-96 p-0"
            data-test="status-bar-popover"
          >
            <ul className="flex flex-col divide-y divide-base-content/10">
              {tasks.map((task) => (
                <TaskRow key={task.id} task={task} />
              ))}
            </ul>
            <div className="flex items-center justify-between gap-2 border-t border-base-content/10 px-3 py-2">
              <Link
                to="/embeddings"
                search={{ tab: "activity" }}
                className="text-xs text-base-content/60 hover:text-base-content"
              >
                Show activity
              </Link>
              <QueueControls size="xs" />
            </div>
          </DropdownMenuContent>
        </DropdownMenu>
      ) : (
        <span />
      )}
      <div className="flex items-stretch">
        <PerfItem itemClass={itemClass} />
        <Link
          to="/embeddings"
          search={{ tab: "models" }}
          className={itemClass}
          title="Embedding model in use"
        >
          {activeModel ? activeModel : "No embedding model"}
        </Link>
        <VersionItem itemClass={itemClass} />
      </div>
    </footer>
  );
}

function TaskRow({ task }: { task: BackgroundTask }) {
  return (
    <li className="flex flex-col gap-1.5 px-3 py-2.5">
      <div className="flex items-center justify-between gap-3 text-sm">
        <span className="truncate font-medium">{task.title}</span>
        <span className="flex shrink-0 items-center gap-1">
          {task.percent === undefined ? null : (
            <span className="text-xs tabular-nums text-base-content/60">{task.percent}%</span>
          )}
          {task.id === "download" && task.state === "running" ? (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-6"
              aria-label="Cancel download"
              title="Cancel download"
              onClick={() => void cancelModelDownload()}
            >
              <X className="size-3.5" aria-hidden />
            </Button>
          ) : null}
        </span>
      </div>
      <p className="truncate text-xs text-base-content/60">{task.detail}</p>
      {task.state === "running" ? (
        <Progress
          value={task.percent ?? 0}
          className={task.percent === undefined ? "h-1 motion-safe:animate-pulse" : "h-1"}
        />
      ) : null}
    </li>
  );
}
