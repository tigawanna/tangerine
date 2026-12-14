import { Button } from "@/components/ui/button";
import type { IngestStatus } from "@/data-access-layer/github/repos";
import { RefreshCw } from "lucide-react";
import { IngestActivity } from "./IngestActivity";

/**
 * Ingest controls for a repo list header: the live queue chip, a delta refresh
 * and a full crawl. Both buttons are disabled while any ingest is in flight.
 */
export function RepoIngestActions({
  status,
  busy,
  onRefresh,
  onIngest,
}: {
  status: IngestStatus | undefined;
  busy: boolean;
  onRefresh: () => void;
  onIngest: () => void;
}) {
  return (
    <div className="flex items-center gap-2">
      <IngestActivity status={status} />
      <Button type="button" size="sm" disabled={busy} onClick={onRefresh} data-test="repos-refresh">
        <RefreshCw className={busy ? "size-4 motion-safe:animate-spin" : "size-4"} aria-hidden />
        Refresh
      </Button>
      <Button
        type="button"
        variant="outline"
        size="sm"
        disabled={busy}
        onClick={onIngest}
        data-test="repos-ingest"
        title="Walk every page and prune unstarred or deleted repos"
      >
        Full ingest
      </Button>
    </div>
  );
}
