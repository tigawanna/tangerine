import { Input } from "@/components/ui/input";
import { SearchPending } from "@/components/search-pending";
import {
  type SearchRelation,
  type SearchedRepo,
  useSearchRepos,
} from "@/data-access-layer/github/repos";
import { Search } from "lucide-react";
import { Activity, useState, type ReactNode } from "react";
import { RepoSearchResults } from "./RepoSearchResults";
import { useDebouncedValue } from "./use-debounced-value";

/**
 * Search box plus the content it filters, for the repo lists: while a query is
 * typed, the results panel shows and children are parked with Activity
 * (mounted, but hidden and no longer updating); clearing it brings them back
 * with their scroll and query state intact.
 */
export function RepoSearch({
  relation,
  placeholder,
  onSelect,
  header,
  actions,
  children,
}: {
  relation: SearchRelation;
  placeholder: string;
  onSelect: (hit: SearchedRepo) => void;
  /** Content above the input inside the sticky bar (ingest counts, errors). */
  header?: ReactNode;
  /** Controls shown at the right end of the search row (e.g. the select toggle). */
  actions?: ReactNode;
  children: ReactNode;
}) {
  const [query, setQuery] = useState("");
  const debouncedQuery = useDebouncedValue(query, 300);
  const results = useSearchRepos(debouncedQuery, relation);
  const searching = query.trim().length > 0;
  // Typed but not settled, or the backend is still ranking: the hits on screen
  // may belong to the previous query (keepPreviousData), so say so.
  const pending = searching && (query !== debouncedQuery || results.isFetching);

  return (
    <>
      {/* Sticky at the top of the scroll pane. Its ::before paints the same
          background over #app-scroll's top padding, which a sticky box cannot
          enter (the containing block starts below it) and where cards would
          otherwise peek out while scrolling. */}
      <div className="bg-base-100 sticky top-0 z-20 flex flex-col gap-2 py-2 before:absolute before:inset-x-0 before:-top-4 before:h-4 before:bg-base-100 before:content-[''] md:before:-top-6 md:before:h-6">
        {header}
        <div className="flex items-center gap-2">
          <div className="relative min-w-0 flex-1">
            <Search
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-base-content/40"
              aria-hidden
            />
            <Input
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder={placeholder}
              className="pr-9 pl-9"
              data-test="repos-search"
            />
            <SearchPending active={pending} className="absolute top-1/2 right-3 -translate-y-1/2" />
          </div>
          {actions}
        </div>
      </div>

      <Activity mode={searching ? "hidden" : "visible"}>{children}</Activity>

      <Activity mode={searching ? "visible" : "hidden"}>
        <div className="border-y border-base-content/10 py-2" data-test="repos-search-panel">
          <RepoSearchResults
            hits={results.data ?? []}
            isPending={results.isPending}
            isFetching={results.isFetching}
            error={results.error ? String(results.error) : null}
            query={query}
            onSelect={onSelect}
          />
        </div>
      </Activity>
    </>
  );
}
