import { BrandLoadingMark } from "@/components/brand-mark";

/**
 * Router fallback while a route loader waits on React Query data. The list and
 * detail skeletons now only show for in-page fetches (pagination, search);
 * navigation gets the brand mark instead, and hover preloading usually
 * finishes the loader before the click.
 *
 * `flex-1` fills the content pane (`#app-scroll` is a flex column, and so is
 * the root outlet) so the mark is centered in the page, not pinned to its top;
 * `min-h-40` keeps it visible when the parent has no height to share.
 */
export function RoutePending() {
  return (
    <div
      className="flex min-h-40 flex-1 items-center justify-center"
      role="status"
      aria-label="Loading"
    >
      <BrandLoadingMark />
    </div>
  );
}
