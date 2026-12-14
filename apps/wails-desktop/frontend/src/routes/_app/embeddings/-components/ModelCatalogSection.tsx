import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { Switch } from "@/components/ui/switch";
import {
  useActiveEmbeddingModel,
  useDownloadEmbeddingModel,
  useEmbeddingModels,
  useSelectEmbeddingModel,
} from "@/data-access-layer/embeddings/models";
import { useRuntimeProgress } from "@/data-access-layer/embeddings/runtime";
import { useEmbedMissing } from "@/data-access-layer/embeddings/vectors";
import { cn } from "@/lib/utils";
import { Download, RefreshCw } from "lucide-react";
import { useState } from "react";

/** Human-readable file size for the model cards. */
export function formatBytes(bytes: number): string {
  if (bytes <= 0) return "unknown size";
  const megabytes = bytes / (1024 * 1024);
  return megabytes >= 1024 ? `${(megabytes / 1024).toFixed(2)} GB` : `${Math.round(megabytes)} MB`;
}

/**
 * Model catalog: download any model, pick the active one. The choice is
 * persisted in Go, so it applies to every later session and to the ingest.
 */
export function ModelCatalogSection() {
  const models = useEmbeddingModels();
  const activeModel = useActiveEmbeddingModel();
  const download = useDownloadEmbeddingModel();
  const select = useSelectEmbeddingModel();
  const embedMissing = useEmbedMissing();
  const progress = useRuntimeProgress();
  const [downloadingAll, setDownloadingAll] = useState(false);

  const catalog = models.data ?? [];
  const activeID = activeModel.data ?? "";
  const missing = catalog.filter((model) => !model.downloaded);
  const downloading =
    progress?.phase === "downloading" || progress?.phase === "checking" || download.isPending;
  const percent =
    progress?.phase === "downloading" && progress.total > 0
      ? Math.min(99, Math.round((progress.bytes / progress.total) * 100))
      : undefined;

  /** Downloads every missing model, one at a time: three at once would
      saturate the connection and make the progress bar meaningless. */
  async function downloadAll() {
    setDownloadingAll(true);
    try {
      for (const model of missing) {
        await download.mutateAsync(model.id);
      }
    } catch {
      // The mutation error is rendered below; stop the loop here.
    } finally {
      setDownloadingAll(false);
    }
  }

  return (
    <section className="flex flex-col gap-3" data-test="embeddings-models">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="font-medium text-lg">Models</h2>
          <p className="text-sm text-base-content/60">
            All EmbeddingGemma 2 bundles share one text tower, so their text vectors are
            interchangeable. Pick the smallest one you need.
          </p>
        </div>
        {missing.length > 1 ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={downloadingAll || downloading}
            onClick={() => void downloadAll()}
            data-test="embeddings-download-all"
          >
            <Download className="size-4" aria-hidden />
            Download all ({missing.length})
          </Button>
        ) : null}
      </div>

      {downloading ? (
        <div className="flex flex-col gap-1 rounded-lg border border-base-content/10 p-3">
          <span className="text-xs text-base-content/60" role="status">
            {progress?.file ? `Downloading ${progress.file}` : "Preparing local AI…"}
          </span>
          <Progress
            value={percent}
            className={percent === undefined ? "animate-pulse" : undefined}
          />
        </div>
      ) : null}

      <div className="flex flex-col gap-2">
        {catalog.map((model) => {
          const active = model.id === activeID;
          return (
            <article
              key={model.id}
              className={cn(
                "flex items-center gap-4 rounded-lg border p-4 transition-colors",
                active ? "border-primary/40 bg-primary/5" : "border-base-content/10",
              )}
              data-test={`embeddings-model-${model.id}`}
            >
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <div className="flex flex-wrap items-baseline gap-x-2">
                  <h3 className="text-sm font-semibold">{model.name}</h3>
                  <span className="text-xs text-base-content/50 tabular-nums">
                    {formatBytes(
                      model.downloaded ? model.onDiskBytes || model.approxBytes : model.approxBytes,
                    )}
                    {model.downloaded ? " on disk" : " to download"}
                  </span>
                </div>
                <p className="text-sm text-base-content/60">{model.description}</p>
              </div>
              <div className="flex shrink-0 items-center">
                {model.downloaded ? (
                  <Switch
                    checked={active}
                    disabled={select.isPending}
                    onCheckedChange={(checked) => {
                      // One model is always in use: turning the active one
                      // off is ignored, turning another on switches to it.
                      if (checked) select.mutate(model.id);
                    }}
                    aria-label={`Use ${model.name}`}
                    data-test={`embeddings-select-${model.id}`}
                  />
                ) : (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={download.isPending || downloadingAll}
                    onClick={() => download.mutate(model.id)}
                    data-test={`embeddings-download-${model.id}`}
                  >
                    <Download className="size-4" aria-hidden />
                    Download
                  </Button>
                )}
              </div>
            </article>
          );
        })}
        {models.isPending
          ? Array.from({ length: 3 }, (_, index) => (
              <div
                key={index}
                className="h-20 animate-pulse rounded-lg border border-base-content/10 bg-base-content/5"
              />
            ))
          : null}
      </div>

      {models.error ? (
        <p className="text-sm text-warning">
          Could not read the model catalog: {String(models.error)}
        </p>
      ) : null}
      {download.error ? (
        <p className="text-sm text-warning">Download failed: {String(download.error)}</p>
      ) : null}
      {select.error ? (
        <p className="text-sm text-warning">Could not switch models: {String(select.error)}</p>
      ) : null}

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-base-content/15 p-3">
        <p className="max-w-xl text-sm text-base-content/60">
          Vectors are stored per model. Switching to a model with a different embedding space hides
          the old vectors until the repositories are re-embedded.
        </p>
        <div className="flex items-center gap-2">
          {embedMissing.data !== undefined ? (
            <span className="text-xs text-base-content/60">Queued {embedMissing.data} repos.</span>
          ) : null}
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={embedMissing.isPending || !activeID}
            onClick={() => embedMissing.mutate()}
            data-test="embeddings-embed-missing"
          >
            <RefreshCw
              className={embedMissing.isPending ? "size-4 animate-spin" : "size-4"}
              aria-hidden
            />
            Re-embed missing
          </Button>
        </div>
      </div>
    </section>
  );
}
