import { cn } from "@/lib/utils";
import type { SearchedRepo } from "@/data-access-layer/github/repos";
import { BookMarked, Loader2, Star } from "lucide-react";

type RepoSearchResultsProps = {
  hits: SearchedRepo[];
  isPending: boolean;
  error: string | null;
  query: string;
  /** Row the palette's arrow keys point at; -1 when nothing is active. */
  activeIndex?: number;
  onActiveIndexChange?: (index: number) => void;
  onSelect: (hit: SearchedRepo) => void;
  className?: string;
};

/**
 * Ranked semantic-search hits, shared by the global palette and the Stars page
 * search. Each row names the repo, why it matched (its description) and
 * whether it is owned or starred.
 */
export function RepoSearchResults({
  hits,
  isPending,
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
  if (isPending && hits.length === 0) {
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
      className={cn("flex flex-col", className)}
      data-test="repo-search-results"
    >
      {hits.map((hit, index) => (
        <li key={hit.repo.id} role="option" aria-selected={index === activeIndex}>
          <button
            type="button"
            onClick={() => onSelect(hit)}
            onMouseMove={() => onActiveIndexChange?.(index)}
            className={cn(
              "flex w-full items-start gap-3 px-3 py-2 text-left outline-none",
              index === activeIndex && "bg-base-content/5",
            )}
            data-test={`repo-search-hit-${hit.repo.id}`}
          >
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <div className="flex min-w-0 items-center gap-2">
                <span className="truncate text-sm font-medium">{hit.repo.fullName}</span>
                {hit.repo.private ? (
                  <span className="shrink-0 text-[10px] tracking-wide text-base-content/40 uppercase">
                    Private
                  </span>
                ) : null}
              </div>
              {hit.repo.description ? (
                <p className="line-clamp-1 text-xs text-base-content/60">{hit.repo.description}</p>
              ) : null}
              <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-base-content/45">
                <span className="inline-flex items-center gap-1">
                  {hit.repo.starredAt ? (
                    <Star className="size-3" aria-hidden />
                  ) : (
                    <BookMarked className="size-3" aria-hidden />
                  )}
                  {hit.repo.starredAt ? "Starred" : "Mine"}
                </span>
                {hit.repo.language ? <span>{hit.repo.language}</span> : null}
                <span>★ {hit.repo.stars}</span>
              </div>
            </div>
            <span className="shrink-0 text-xs text-base-content/40 tabular-nums">
              {Math.round(hit.similarity * 100)}%
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
