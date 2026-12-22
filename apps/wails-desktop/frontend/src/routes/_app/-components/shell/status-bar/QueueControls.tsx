import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  queueActivityQueryOptions,
  usePauseQueue,
  useResumeQueue,
  useStopAllJobs,
} from "@/data-access-layer/worker/queue";
import { useQuery } from "@tanstack/react-query";
import { ChevronDown, Pause, Play, Square } from "lucide-react";
import { formatUntil } from "./background-tasks";

/** Offered pause lengths; Go caps a pause at 8 hours (worker.MaxPause). */
const PauseChoices = [
  { minutes: 15, label: "15 minutes" },
  { minutes: 30, label: "30 minutes" },
  { minutes: 60, label: "1 hour" },
  { minutes: 240, label: "4 hours" },
] as const;

/**
 * Stop all, pause for a while, or resume the job queue (GitHub crawls,
 * README fetches, embeds). Shared by the status bar popover and the
 * embeddings Index tab, so both offer the same choices.
 */
export function QueueControls({ size = "sm" }: { size?: "sm" | "xs" }) {
  const { data: stats } = useQuery(queueActivityQueryOptions);
  const pause = usePauseQueue();
  const resume = useResumeQueue();
  const stopAll = useStopAllJobs();
  const pausedUntil = stats?.pausedUntil ?? 0;
  const busy = (stats?.running ?? 0) + (stats?.waiting ?? 0) + (stats?.delayed ?? 0) > 0;
  const buttonSize = size === "xs" ? "h-6 gap-1 px-2 text-xs" : undefined;

  if (pausedUntil > Date.now()) {
    return (
      <div className="flex items-center gap-2">
        <span className="text-xs text-base-content/60">
          Paused until {formatUntil({ ms: pausedUntil })}
        </span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className={buttonSize}
          onClick={() => resume.mutate()}
          data-test="queue-resume"
        >
          <Play className="size-3.5" aria-hidden />
          Resume
        </Button>
      </div>
    );
  }
  return (
    <div className="flex items-center gap-1">
      {/* Always rendered (disabled when idle) so the row does not reflow
          every time the queue drains or fills. */}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className={buttonSize}
        disabled={!busy || stopAll.isPending}
        onClick={() => stopAll.mutate()}
        title="Cancel running jobs and clear the queue. The next sync queues what is still needed."
        data-test="queue-stop-all"
      >
        <Square className="size-3.5" aria-hidden />
        Stop all
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className={buttonSize}
            data-test="queue-pause"
          >
            <Pause className="size-3.5" aria-hidden />
            Pause
            <ChevronDown className="size-3 opacity-60" aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuLabel className="text-xs font-normal text-base-content/60">
            Hold background work for
          </DropdownMenuLabel>
          {PauseChoices.map((choice) => (
            <DropdownMenuItem key={choice.minutes} onSelect={() => pause.mutate(choice.minutes)}>
              {choice.label}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}
