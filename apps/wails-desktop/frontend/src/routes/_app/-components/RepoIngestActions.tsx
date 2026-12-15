import { Button } from "@/components/ui/button";
import { RefreshCw } from "lucide-react";

/**
 * Ingest controls for a repo list header: a delta refresh and a full crawl.
 * Both are disabled while any ingest is in flight; what is running shows in
 * the status bar, not here.
 */
export function RepoIngestActions({
  busy,
  onRefresh,
  onIngest,
}: {
  busy: boolean;
  onRefresh: () => void;
  onIngest: () => void;
}) {
  return (
    <div className="flex items-center gap-2">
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
