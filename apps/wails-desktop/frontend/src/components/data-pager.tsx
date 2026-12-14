import { Button } from "@/components/ui/button";

type DataPagerBase = {
  /** Zero-based page; Go endpoints take limit/offset, so callers pass `page * pageSize`. */
  page: number;
  pageSize: number;
  onPageChange: (page: number) => void;
  /// Plural noun for the range line, e.g. "repositories".
  label: string;
  testId?: string;
};

/**
 * Either the exact total (local store lists) or just whether GitHub has a next
 * page: REST list endpoints advertise Link rel="next" but not a count.
 */
type DataPagerProps = DataPagerBase &
  ({ total: number; hasNext?: never } | { total?: never; hasNext: boolean });

/**
 * Shared prev/next pager for the WebView lists. Every list in the app pages at
 * a fixed size: DOM nodes are not virtualized, so an unbounded list is what
 * makes the app crawl.
 */
export function DataPager(props: DataPagerProps) {
  const { page, pageSize, onPageChange, label, testId } = props;

  let pageCount: number | null = null;
  let canGoNext: boolean;
  let summary: string;
  if (props.total === undefined) {
    canGoNext = props.hasNext;
    summary = `Page ${page + 1}`;
  } else {
    pageCount = Math.max(1, Math.ceil(props.total / pageSize));
    canGoNext = page + 1 < pageCount;
    summary =
      props.total === 0
        ? `No ${label}`
        : `${page * pageSize + 1}–${Math.min(props.total, (page + 1) * pageSize)} of ${props.total} ${label}`;
  }

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm" data-test={testId}>
      <span className="text-base-content/60 tabular-nums">{summary}</span>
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
          {pageCount === null ? null : `Page ${page + 1} of ${pageCount}`}
        </span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={!canGoNext}
          onClick={() => onPageChange(page + 1)}
          data-test={testId ? `${testId}-next` : undefined}
        >
          Next
        </Button>
      </div>
    </div>
  );
}
