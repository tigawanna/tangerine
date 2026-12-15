import { Input } from "@/components/ui/input";
import { SearchPending } from "@/components/search-pending";
import { type SearchRelation, useSearchRepos } from "@/data-access-layer/github/repos";
import { useNavigate } from "@tanstack/react-router";
import { Search } from "lucide-react";
import type { ReactNode } from "react";
import { RelationFilter } from "../../-components/search/RelationFilter";
import { RepoSearchResults } from "../../-components/search/RepoSearchResults";
import { repoDetailTarget } from "../../-components/search/repo-detail-target";
import { useDebouncedValue } from "../../-components/search/use-debounced-value";

/**
 * Search the stored embeddings in plain language: the query is embedded
 * on-device and every stored repo is ranked by cosine similarity. Query and
 * filter come from the URL, so opening a repo and going back keeps them.
 * Lives in the Stored vectors tab: it searches exactly those vectors.
 *
 * `filters` (model select, include-vectors switch, purge) sit in the sticky
 * header with the search box, so the controls that scope the table stay
 * reachable while it scrolls. The result list is deliberately outside the
 * sticky area: it can be long, and pinning it would cover the table.
 */
export function EmbeddingsSearchSection({
  query,
  filter,
  onQueryChange,
  onFilterChange,
  filters,
}: {
  query: string;
  filter: SearchRelation;
  onQueryChange: (value: string) => void;
  onFilterChange: (value: SearchRelation) => void;
  filters?: ReactNode;
}) {
  const debouncedQuery = useDebouncedValue(query, 300);
  const results = useSearchRepos(debouncedQuery, filter, 50);
  const navigate = useNavigate();
  // Debounce or embedding still running: the shown hits may be one query old.
  const pending = query.trim() !== "" && (query !== debouncedQuery || results.isFetching);

  return (
    <>
      <div className="bg-base-100 sticky top-0 z-20 flex flex-col gap-2 py-2 before:absolute before:inset-x-0 before:-top-4 before:h-4 before:bg-base-100 before:content-[''] md:before:-top-6 md:before:h-6">
        {filters ? (
          <div className="flex flex-wrap items-center justify-end gap-2">{filters}</div>
        ) : null}
        <div className="flex items-center gap-2 rounded-lg border border-base-content/10 px-3">
          <Search className="size-4 shrink-0 text-base-content/40" aria-hidden />
          <Input
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder="Ask for a repo in plain English…"
            aria-label="Search stored embeddings"
            className="h-10 flex-1 border-0 bg-transparent px-0 shadow-none focus-visible:ring-0"
            data-test="embeddings-search-input"
          />
          <RelationFilter
            value={filter}
            onChange={onFilterChange}
            testId="embeddings-search-filter"
          />
          <SearchPending active={pending} />
        </div>
      </div>
      {/* An empty query would only render the "type to search" hint, which
          the input's placeholder already says. */}
      {query.trim() === "" ? null : (
        <RepoSearchResults
          hits={results.data ?? []}
          isPending={results.isPending}
          isFetching={results.isFetching}
          error={results.error ? String(results.error) : null}
          query={query}
          onSelect={(hit) => void navigate(repoDetailTarget(hit.repo))}
        />
      )}
    </>
  );
}
