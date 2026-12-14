import { Loader2 } from "lucide-react";

/**
 * Router fallback while a route loader waits on React Query data. The list and
 * detail skeletons now only show for in-page fetches (pagination, search);
 * navigation gets this quiet spinner instead, and hover preloading usually
 * finishes the loader before the click.
 */
export function RoutePending() {
  return (
    <div className="flex min-h-40 items-center justify-center" role="status" aria-label="Loading">
      <Loader2 className="size-5 text-base-content/50 motion-safe:animate-spin" aria-hidden />
    </div>
  );
}
