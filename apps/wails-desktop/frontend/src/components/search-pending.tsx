import { cn } from "@/lib/utils";
import { Loader2 } from "lucide-react";

/**
 * Tiny spinner for the right edge of a search field while the query behind the
 * visible results is still running: the debounce is waiting, the first page is
 * loading, or a refetch is keeping the previous hits (placeholderData). It
 * tells the user "what you see may be one query old".
 */
export function SearchPending({ active, className }: { active: boolean; className?: string }) {
  if (!active) return null;
  return (
    <span
      role="status"
      className={cn("text-base-content/40 inline-flex shrink-0 items-center", className)}
      data-test="search-pending"
    >
      <Loader2 className="size-4 animate-spin" aria-hidden />
      <span className="sr-only">Searching…</span>
    </span>
  );
}

/**
 * One steady line for above a search field once results are already visible:
 * the text index answered and the on-device model is still ranking. A single
 * indicator that stays put, instead of re-dimming the list on every keystroke.
 */
export function SearchRefining({ active, className }: { active: boolean; className?: string }) {
  if (!active) return null;
  return (
    <p
      role="status"
      className={cn("text-base-content/50 flex items-center gap-2 text-xs", className)}
      data-test="search-refining"
    >
      <Loader2 className="size-3.5 animate-spin" aria-hidden />
      Fetching related results…
    </p>
  );
}
