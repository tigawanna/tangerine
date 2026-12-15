/* The status bar's view of background work, reduced to one shape from the
   model download progress, the job queue and GitHub's rate limit. Pure, so
   the wording can be tested without Wails. */
import type { Progress } from "@/data-access-layer/embeddings/runtime";
import type { Stats } from "@/data-access-layer/worker/queue";

export type BackgroundTask = {
  id: "download" | "queue" | "paused" | "rate-limit";
  title: string;
  detail: string;
  percent?: number;
  state: "running" | "paused" | "waiting";
};

/** "15:40", or "Tue 09:00" when it is not today. */
export function formatUntil({ ms, now = Date.now() }: { ms: number; now?: number }) {
  const until = new Date(ms);
  const time = until.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  const sameDay = until.toDateString() === new Date(now).toDateString();
  return sameDay ? time : `${until.toLocaleDateString(undefined, { weekday: "short" })} ${time}`;
}

function downloadTask({ progress }: { progress: Progress | null }): BackgroundTask | null {
  if (progress?.phase === "checking") {
    return {
      id: "download",
      title: "Preparing local AI",
      detail: "LiteRT runtime",
      state: "running",
    };
  }
  if (progress?.phase !== "downloading") return null;
  const percent =
    progress.total > 0 ? Math.round((progress.bytes / progress.total) * 100) : undefined;
  const megabytes = (bytes: number) => `${Math.round(bytes / (1024 * 1024))} MB`;
  return {
    id: "download",
    title: `Downloading ${progress.file ?? "model"}`,
    detail:
      progress.total > 0
        ? `${megabytes(progress.bytes)} of ${megabytes(progress.total)}`
        : megabytes(progress.bytes),
    percent,
    state: "running",
  };
}

function queueTask({
  stats,
  now,
}: {
  stats: Stats | undefined;
  now: number;
}): BackgroundTask | null {
  if (!stats) return null;
  if ((stats.pausedUntil ?? 0) > now) {
    const held = stats.waiting + stats.delayed;
    return {
      id: "paused",
      title: "Background work paused",
      detail: `${held > 0 ? `${held} jobs wait` : "Nothing waiting"} until ${formatUntil({ ms: stats.pausedUntil ?? 0, now })}`,
      state: "paused",
    };
  }
  if (stats.running + stats.waiting === 0) return null;
  const parts = [`${stats.running} running`];
  if (stats.waiting > 0) parts.push(`${stats.waiting} waiting`);
  if (stats.delayed > 0) parts.push(`${stats.delayed} retrying later`);
  return {
    id: "queue",
    title: "Indexing repositories",
    detail: parts.join(", "),
    state: "running",
  };
}

function rateLimitTask({
  until,
  reason,
  now,
}: {
  until: string | null | undefined;
  reason: string;
  now: number;
}): BackgroundTask | null {
  if (!until) return null;
  const ms = Date.parse(until);
  if (!(ms > now)) return null;
  return {
    id: "rate-limit",
    title: "GitHub asked us to wait",
    detail: `${reason || "Rate limited"}; resumes at ${formatUntil({ ms, now })}`,
    state: "waiting",
  };
}

/** Everything worth a glance right now, moving work first. */
export function backgroundTasks({
  progress,
  stats,
  rateLimitedUntil,
  rateLimitReason = "",
  now = Date.now(),
}: {
  progress: Progress | null;
  stats: Stats | undefined;
  rateLimitedUntil?: string | null;
  rateLimitReason?: string;
  now?: number;
}): BackgroundTask[] {
  const order = { running: 0, paused: 1, waiting: 2 };
  return [
    downloadTask({ progress }),
    queueTask({ stats, now }),
    rateLimitTask({ until: rateLimitedUntil, reason: rateLimitReason, now }),
  ]
    .filter((task): task is BackgroundTask => task !== null)
    .sort((a, b) => order[a.state] - order[b.state]);
}
