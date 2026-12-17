import type { SearchedRepo } from "@/data-access-layer/github/repos";
import { cn } from "@/lib/utils";
import { Loader2 } from "lucide-react";
import { RepoListItem } from "../RepoListItem";

type RepoSearchResultsProps = {
  hits: SearchedRepo[];
  isPending: boolean;
  /** A newer query is embedding; keep the previous hits visible meanwhile. */
  isFetching?: boolean;
  error: string | null;
  query: string;
  /** Row the palette's arrow keys point at; -1 when nothing is active. */
  activeIndex?: number;
  onActiveIndexChange?: (index: number) => void;
  onSelect: (hit: SearchedRepo) => void;
  className?: string;
};

/**
 * Ranked search hits, shared by the global palette, the Stars page and the
 * embeddings Search tab: semantic when the model has answered, text matches
 * while it runs (or when it cannot). Each row is the same RepoListItem as the
 * normal lists, with the match score on the right for semantic hits.
 */
export function RepoSearchResults({
  hits,
  isPending,
  isFetching = false,
  error,
  query,
  activeIndex = -1,
  onActiveIndexChange,
  onSelect,
  className,
}: RepoSearchResultsProps) {
  if (error) {
    return <p className="px-3 py-4 text-sm text-warning">{error}</p>;
  }
  // An empty query never reaches the model (Go returns early too): say what
  // to do instead of showing an "Embedding query…" spinner for nothing.
  if (query.trim() === "") {
    return (
      <p className="px-3 py-4 text-sm text-base-content/60">
        Type to search your repositories by meaning.
      </p>
    );
  }
  // keepPreviousData swaps in the last hits while the next query embeds, so
  // only show the spinner when there is nothing to keep.
  if ((isPending || isFetching) && hits.length === 0) {
    return (
      <p className="flex items-center gap-2 px-3 py-4 text-sm text-base-content/60" role="status">
        <Loader2 className="size-4 animate-spin" aria-hidden />
        Embedding query…
      </p>
    );
  }
  if (hits.length === 0) {
    return (
      <p className="px-3 py-4 text-sm text-base-content/60">
        No repositories match “{query.trim()}”.
      </p>
    );
  }
  return (
    <ul
      role="listbox"
      aria-label="Search results"
      aria-busy={isFetching}
      className={cn("flex flex-col", className)}
      data-test="repo-search-results"
    >
      {hits.map((hit, index) => (
        <li key={hit.repo.id} role="option" aria-selected={index === activeIndex}>
          <RepoListItem
            repo={hit.repo}
            // Text hits have no cosine score: a percentage would be made up.
            similarity={hit.match === "semantic" ? hit.similarity : undefined}
            active={index === activeIndex}
            onMouseMove={() => onActiveIndexChange?.(index)}
            onOpenDetails={() => onSelect(hit)}
            testId={`repo-search-hit-${hit.repo.id}`}
          />
        </li>
      ))}
    </ul>
  );
}
