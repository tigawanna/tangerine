import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import {
  useDeleteEmbeddingModel,
  type EmbeddingModelStatus,
} from "@/data-access-layer/embeddings/models";
import { Trash2 } from "lucide-react";
import { useState } from "react";
import { formatBytes } from "./format-bytes";

/**
 * Trash icon plus its confirmation. Models live in a folder shared with other
 * apps, so the dialog says who else loses it and how much space comes back.
 */
export function DeleteModelDialog({ model }: { model: EmbeddingModelStatus }) {
  const [open, setOpen] = useState(false);
  const remove = useDeleteEmbeddingModel();
  const others = model.sharedWith ?? [];
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Tooltip>
        <TooltipTrigger asChild>
          <DialogTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-8 text-base-content/60 hover:text-error"
              aria-label={`Delete ${model.name}`}
              data-test={`embeddings-delete-${model.id}`}
            >
              <Trash2 className="size-4" aria-hidden />
            </Button>
          </DialogTrigger>
        </TooltipTrigger>
        <TooltipContent>Delete from disk</TooltipContent>
      </Tooltip>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete {model.name}?</DialogTitle>
          <DialogDescription>
            Frees {formatBytes(model.onDiskBytes)}.{" "}
            {others.length > 0
              ? `${others.join(", ")} also use${others.length === 1 ? "s" : ""} this model and will need to download it again.`
              : "You can download it again any time."}{" "}
            {model.active ? "It is the model in use, so search stops until you download one." : ""}
          </DialogDescription>
        </DialogHeader>
        {remove.error ? (
          <p className="text-sm text-error">Could not delete: {String(remove.error)}</p>
        ) : null}
        <DialogFooter>
          <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
            Keep it
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => remove.mutate(model.id, { onSuccess: () => setOpen(false) })}
            data-test={`embeddings-delete-confirm-${model.id}`}
          >
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
