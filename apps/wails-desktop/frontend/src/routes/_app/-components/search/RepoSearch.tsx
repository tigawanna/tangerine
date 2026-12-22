import { Input } from "@/components/ui/input";
import { SearchRefining } from "@/components/search-pending";
import type { SearchRelation, SearchedRepo } from "@/data-access-layer/github/repos";
import { Search } from "lucide-react";
import { Activity, type ReactNode } from "react";
import { RepoSearchResults } from "./RepoSearchResults";
import { useRepoSearch } from "./use-repo-search";

/**
 * Search box plus the content it filters, for the repo lists: while a query is
 * typed, the results panel shows and children are parked with Activity
 * (mounted, but hidden and no longer updating); clearing it brings them back
 * with their scroll and query state intact. The query is controlled by the
 * caller (the route keeps it in the URL), so it survives leaving the page.
 */
export function RepoSearch({
  relation,
  query,
  onQueryChange,
  placeholder,
  onSelect,
  header,
  actions,
  children,
}: {
  relation: SearchRelation;
  query: string;
  onQueryChange: (query: string) => void;
  placeholder: string;
  onSelect: (hit: SearchedRepo) => void;
  /** Content above the input inside the sticky bar (ingest counts, errors). */
  header?: ReactNode;
  /** Controls shown at the right end of the search row (e.g. the select toggle). */
  actions?: ReactNode;
  children: ReactNode;
}) {
  // Text hits first, semantic ones when the model is done; the hook keeps one
  // stable list in between and says when it is refining it.
  const { hits, searching, refining, isPending, isFetching, error } = useRepoSearch(
    query,
    relation,
  );

  return (
    <>
      {/* Sticky at the top of the scroll pane. Its ::before paints the same
          background over #app-scroll's top padding, which a sticky box cannot
          enter (the containing block starts below it) and where cards would
          otherwise peek out while scrolling. */}
      <div className="bg-base-100 sticky top-0 z-20 flex flex-col gap-2 py-2 before:absolute before:inset-x-0 before:-top-4 before:h-4 before:bg-base-100 before:content-[''] md:before:-top-6 md:before:h-6">
        {header}
        {/* Fixed height even when idle, so the bar never jumps when the
            semantic half starts or finishes. */}
        <div className="flex h-4 items-center">
          <SearchRefining active={refining} />
        </div>
        <div className="flex items-center gap-2">
          <div className="relative min-w-0 flex-1">
            <Search
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-base-content/40"
              aria-hidden
            />
            <Input
              type="search"
              value={query}
              onChange={(event) => onQueryChange(event.target.value)}
              placeholder={placeholder}
              className="pl-9"
              data-test="repos-search"
            />
          </div>
          {actions}
        </div>
      </div>

      <Activity mode={searching ? "hidden" : "visible"}>{children}</Activity>

      <Activity mode={searching ? "visible" : "hidden"}>
        <div className="border-y border-base-content/10 py-2" data-test="repos-search-panel">
          <RepoSearchResults
            hits={hits}
            isPending={isPending}
            isFetching={isFetching}
            error={error}
            query={query}
            onSelect={onSelect}
          />
        </div>
      </Activity>
    </>
  );
}
