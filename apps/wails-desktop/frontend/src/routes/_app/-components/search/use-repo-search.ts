import {
  type SearchRelation,
  type SearchedRepo,
  useSearchRepos,
  useSearchReposText,
} from "@/data-access-layer/github/repos";
import { useDebouncedValue } from "./use-debounced-value";

/**
 * Two-phase repo search. The local text index answers first (milliseconds),
 * then the on-device embedding model refines it (seconds on a cold model). We
 * keep the text hits on screen while the model runs instead of swapping
 * between empty, stale and fresh result sets, which is what used to blink.
 *
 * `refining` is true only once something is already visible and the semantic
 * half is still running: surfaces render one steady indicator for it rather
 * than re-dimming the list on every keystroke.
 */
export function useRepoSearch(query: string, relation: SearchRelation, limit = 20) {
  const debouncedQuery = useDebouncedValue(query, 300);
  const text = useSearchReposText(debouncedQuery, relation, limit);
  const semantic = useSearchRepos(debouncedQuery, relation, limit);

  // keepPreviousData hands us the previous query's answer while the next one
  // runs. Prefer, in order: fresh semantic hits, fresh text hits, then the
  // last semantic list (kept while typing so the panel does not swap to a
  // different stale list on every keystroke). An empty fresh semantic result
  // (nothing embedded yet) leaves the text matches standing.
  const semanticHits = semantic.data ?? [];
  const textHits = text.data ?? [];
  const semanticFresh = semantic.data !== undefined && !semantic.isPlaceholderData;
  const textFresh = text.data !== undefined && !text.isPlaceholderData;
  let hits: SearchedRepo[];
  if (semanticFresh && semanticHits.length > 0) {
    hits = semanticHits;
  } else if (textFresh) {
    hits = textHits;
  } else if (semanticHits.length > 0) {
    hits = semanticHits;
  } else {
    hits = textHits;
  }

  const searching = query.trim().length > 0;
  // Typed but not settled, or Go is still ranking: what is on screen may be
  // one query old, or text-only for now.
  const busy = searching && (query !== debouncedQuery || semantic.isFetching);
  const refining = busy && hits.length > 0;

  return {
    hits,
    searching,
    debouncedQuery,
    busy,
    refining,
    // Nothing to keep: show the single "Embedding query…" placeholder.
    isPending: semantic.isPending && textHits.length === 0,
    isFetching: semantic.isFetching,
    // An error only matters when it left us with nothing to show; text hits
    // are a valid answer even if the semantic half failed.
    error: hits.length === 0 && semantic.error ? String(semantic.error) : null,
  };
}
