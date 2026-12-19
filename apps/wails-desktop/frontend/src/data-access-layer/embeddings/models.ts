import {
  LiteRTService,
  type EmbeddingModelStatus,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/embeddings";
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

export type { EmbeddingModelStatus };

/** Catalog entries with download and active state (local file checks in Go). */
export const embeddingModelsQueryOptions = queryOptions({
  queryKey: ["embeddings", "models"],
  queryFn: () => LiteRTService.Models(),
  staleTime: 5_000,
});

/** The persisted active model id; every session uses it until changed. */
export const activeEmbeddingModelQueryOptions = queryOptions({
  queryKey: ["embeddings", "active"],
  queryFn: () => LiteRTService.ActiveModel(),
  staleTime: 5_000,
});

export function useEmbeddingModels() {
  return useQuery(embeddingModelsQueryOptions);
}

export function useActiveEmbeddingModel() {
  return useQuery(activeEmbeddingModelQueryOptions);
}

/** Downloads one model file; progress arrives through embeddings:runtime. */
export function useDownloadEmbeddingModel() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => LiteRTService.DownloadModel(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["embeddings"] }),
  });
}

/** Switches the active model and persists it for later sessions. */
export function useSelectEmbeddingModel() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => LiteRTService.SelectModel(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["embeddings"] }),
  });
}

/** Stages the active model's runtime (downloads the model if needed). */
export function usePrepareEmbeddingModel() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => LiteRTService.Prepare(),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["embeddings"] }),
  });
}

/** Deletes a downloaded model from the shared models folder (every app). */
export function useDeleteEmbeddingModel() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => LiteRTService.DeleteModel(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["embeddings"] }),
  });
}

/** Opens the file manager on a model (or on the shared folder for ""). */
export function revealEmbeddingModel(id: string) {
  return LiteRTService.RevealModel(id);
}

/** Stops the model download in flight. */
export function cancelModelDownload() {
  return LiteRTService.CancelDownload();
}
