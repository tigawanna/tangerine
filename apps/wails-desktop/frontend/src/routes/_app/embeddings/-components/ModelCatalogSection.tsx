import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import {
  cancelModelDownload,
  useActiveEmbeddingModel,
  useDownloadEmbeddingModel,
  useEmbeddingModels,
  useSelectEmbeddingModel,
} from "@/data-access-layer/embeddings/models";
import { useRuntimeProgress } from "@/data-access-layer/embeddings/runtime";
import { useEmbedMissing } from "@/data-access-layer/embeddings/vectors";
import { Download, RefreshCw } from "lucide-react";
import { useState } from "react";
import { CoolDownSwitch } from "./models/CoolDownSwitch";
import { ModelCard } from "./models/ModelCard";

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
            interchangeable. Pick the smallest one you need. Models are shared with other apps on
            this computer, so each one downloads once.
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

      <CoolDownSwitch />

      {downloading ? (
        <div className="flex flex-col gap-1 rounded-lg border border-base-content/10 p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs text-base-content/60" role="status">
              {progress?.file ? `Downloading ${progress.file}` : "Preparing local AI…"}
            </span>
            {progress?.phase === "downloading" ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => void cancelModelDownload()}
                data-test="embeddings-cancel-download"
              >
                Cancel
              </Button>
            ) : null}
          </div>
          <Progress
            value={percent}
            className={percent === undefined ? "animate-pulse" : undefined}
          />
        </div>
      ) : null}

      <div className="flex flex-col gap-2">
        {catalog.map((model) => (
          <ModelCard
            key={model.id}
            model={model}
            active={model.id === activeID}
            busy={select.isPending || download.isPending || downloadingAll}
            onSelect={() => select.mutate(model.id)}
            onDownload={() => download.mutate(model.id)}
          />
        ))}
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
