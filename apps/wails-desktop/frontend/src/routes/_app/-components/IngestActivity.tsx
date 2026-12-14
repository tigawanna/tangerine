import { Button } from "@/components/ui/button";
import type { IngestStatus } from "@/data-access-layer/github/repos";
import { useNavigate } from "@tanstack/react-router";
import { LoaderCircle } from "lucide-react";

/**
 * Compact "the worker is busy" chip: queue counts, linking to the embeddings
 * activity tab. It replaces the old always-on "Ingesting repositories…"
 * banner, which kept claiming a crawl was running while jobs were only
 * sitting in retry backoff.
 */
export function IngestActivity({ status }: { status: IngestStatus | undefined }) {
  const navigate = useNavigate();
  if (!status?.running) return null;
  const queued = status.queue.waiting + status.queue.delayed + status.queue.running;
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      onClick={() => void navigate({ to: "/embeddings", search: { tab: "activity" } })}
      title="View queue activity"
      data-test="ingest-activity"
    >
      <LoaderCircle className="size-4 motion-safe:animate-spin" aria-hidden />
      {queued > 0 ? `${queued} queued` : "Working"}
    </Button>
  );
}
