import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  revealEmbeddingModel,
  type EmbeddingModelStatus,
} from "@/data-access-layer/embeddings/models";
import { cn } from "@/lib/utils";
import { Download, FolderOpen } from "lucide-react";
import { DeleteModelDialog } from "./DeleteModelDialog";
import { formatBytes } from "./format-bytes";

/** Solid primary for the model in use, a raised card for one on disk, a
    dashed outline for one still to download; every card lifts on hover. */
function cardLook({ active, downloaded }: { active: boolean; downloaded: boolean }) {
  if (active) return "border-primary/70 bg-primary/10 hover:border-primary";
  if (downloaded) {
    return "border-base-content/15 bg-base-200/60 hover:border-base-content/35 hover:bg-base-200";
  }
  return "border-dashed border-base-content/20 hover:border-base-content/40 hover:bg-base-200/40";
}

/**
 * One catalog model. Downloaded: show in folder, delete, and a switch (or a
 * click anywhere on the card) to make it the one in use. Not downloaded: a
 * Download button.
 */
export function ModelCard({
  model,
  active,
  busy,
  onSelect,
  onDownload,
}: {
  model: EmbeddingModelStatus;
  active: boolean;
  busy: boolean;
  onSelect: () => void;
  onDownload: () => void;
}) {
  const switchable = model.downloaded && !active && !busy;
  const others = model.sharedWith ?? [];
  return (
    <article
      className={cn(
        "flex items-center gap-4 rounded-lg border p-4 transition-colors",
        cardLook({ active, downloaded: model.downloaded }),
        switchable && "cursor-pointer",
      )}
      onClick={switchable ? onSelect : undefined}
      data-active={active}
      data-test={`embeddings-model-${model.id}`}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <h3 className="text-sm font-semibold">{model.name}</h3>
          {active ? (
            <span className="rounded-sm bg-primary/15 px-1.5 py-px text-[10px] font-medium tracking-wide text-primary uppercase">
              In use
            </span>
          ) : null}
          <span className="text-xs text-base-content/50 tabular-nums">
            {formatBytes(
              model.downloaded ? model.onDiskBytes || model.approxBytes : model.approxBytes,
            )}
            {model.downloaded ? " on disk" : " to download"}
          </span>
        </div>
        <p className="text-sm text-base-content/60">{model.description}</p>
        {others.length > 0 ? (
          <p className="text-xs text-base-content/50">Also used by {others.join(", ")}</p>
        ) : null}
      </div>
      {/* Clicks on the controls stay theirs: without stopPropagation a click
          on Delete would bubble up to the card and switch models too. */}
      <div
        className="flex shrink-0 items-center gap-1"
        onClick={(event) => event.stopPropagation()}
      >
        {model.downloaded ? (
          <>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-8 text-base-content/60"
                  aria-label="Show in folder"
                  onClick={() => void revealEmbeddingModel(model.id)}
                  data-test={`embeddings-reveal-${model.id}`}
                >
                  <FolderOpen className="size-4" aria-hidden />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Show in folder</TooltipContent>
            </Tooltip>
            {model.removable ? <DeleteModelDialog model={model} /> : null}
            <Switch
              className="ml-2"
              checked={active}
              disabled={busy}
              onCheckedChange={(checked) => {
                // One model is always in use: turning the active one off is
                // ignored, turning another on switches to it.
                if (checked) onSelect();
              }}
              aria-label={`Use ${model.name}`}
              data-test={`embeddings-select-${model.id}`}
            />
          </>
        ) : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={onDownload}
            data-test={`embeddings-download-${model.id}`}
          >
            <Download className="size-4" aria-hidden />
            Download
          </Button>
        )}
      </div>
    </article>
  );
}
