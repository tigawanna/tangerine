import { Button } from "@/components/ui/button";

/**
 * Shared prev/next pager for the WebView lists. Pages are zero-based; Go
 * endpoints take limit/offset, so callers pass `page * pageSize` as offset.
 * Every list in the app pages at 50 rows: DOM nodes are not virtualized, so an
 * unbounded list is what makes the app crawl.
 */
export function DataPager({
  page,
  pageSize,
  total,
  onPageChange,
  label,
  testId,
}: {
  page: number;
  pageSize: number;
  total: number;
  onPageChange: (page: number) => void;
  /// Plural noun for the range line, e.g. "repositories".
  label: string;
  testId?: string;
}) {
  const pageCount = Math.max(1, Math.ceil(total / pageSize));
  const first = total === 0 ? 0 : page * pageSize + 1;
  const last = Math.min(total, (page + 1) * pageSize);
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm" data-test={testId}>
      <span className="text-base-content/60 tabular-nums">
        {total === 0 ? `No ${label}` : `${first}–${last} of ${total} ${label}`}
      </span>
      <div className="flex items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={page <= 0}
          onClick={() => onPageChange(page - 1)}
          data-test={testId ? `${testId}-previous` : undefined}
        >
          Previous
        </Button>
        <span className="text-base-content/60 tabular-nums">
          Page {page + 1} of {pageCount}
        </span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={page + 1 >= pageCount}
          onClick={() => onPageChange(page + 1)}
          data-test={testId ? `${testId}-next` : undefined}
        >
          Next
        </Button>
      </div>
    </div>
  );
}
