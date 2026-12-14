import {
  RepoIngestService,
  type EmbeddingRowFilter,
  type EmbeddingRowPage,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/repoingest";
import type { EmbeddingModelSummary } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/store";
import {
  keepPreviousData,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

export type { EmbeddingModelSummary, EmbeddingRowFilter, EmbeddingRowPage };

/** Page size every embeddings list uses; the Go store caps it at 50 anyway. */
export const EmbeddingPageSize = 50;

/** One row per model that has stored vectors, with its count. */
export const embeddingUsageQueryOptions = queryOptions({
  queryKey: ["embeddings", "usage"],
  queryFn: () => RepoIngestService.EmbeddingModels(),
  staleTime: 5_000,
});

/** One page of stored vectors; vectors only travel when asked for. */
export function embeddingRowsQueryOptions(filter: EmbeddingRowFilter) {
  return queryOptions({
    queryKey: [
      "embeddings",
      "rows",
      filter.model,
      filter.includeVectors,
      filter.limit,
      filter.offset,
    ],
    queryFn: () => RepoIngestService.ListEmbeddings(filter),
    staleTime: 5_000,
    // Keep the table on screen while a filter or page changes.
    placeholderData: keepPreviousData,
  });
}

export function useEmbeddingUsage() {
  return useQuery(embeddingUsageQueryOptions);
}

export function useEmbeddingRows(filter: EmbeddingRowFilter) {
  return useQuery(embeddingRowsQueryOptions(filter));
}

/** Deletes every vector of one model; repos stay and can be re-embedded. */
export function usePurgeEmbeddings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (model: string) => RepoIngestService.PurgeEmbeddings(model),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["embeddings"] }),
  });
}

/** Queues a re-embed for every repo missing a vector from the active model. */
export function useEmbedMissing() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => RepoIngestService.EmbedMissing(),
    onSuccess: () => queryClient.invalidateQueries(),
  });
}
