import { Badge } from "@/components/ui/badge";
import { Progress } from "@/components/ui/progress";
import { Switch } from "@/components/ui/switch";
import {
  type Progress as RuntimeProgress,
  useEmbeddingsRuntime,
} from "@/data-access-layer/embeddings/runtime";
import { Box, Check, CircleAlert, Cpu } from "lucide-react";
import { SettingsCard } from "./SettingsCard";

/** One line of runtime state for the row's right side. */
function runtimeStatus({
  progress,
  preparing,
}: {
  progress: RuntimeProgress | null;
  preparing: boolean;
}): string {
  if (!progress) return preparing ? "Preparing…" : "Not downloaded yet";
  switch (progress.phase) {
    case "checking":
      return "Checking…";
    case "downloading":
      return progress.file ? `Downloading ${progress.file}` : "Downloading…";
    case "ready":
      return "Ready";
    case "failed":
      return "Download failed";
    default:
      return "Not downloaded yet";
  }
}

/**
 * Settings section for local AI: one switch gates everything below it. The
 * LiteRT runtime and the embedding model are downloaded on demand, and both
 * report progress through the same embeddings:runtime event.
 */
export function EmbeddingsCard() {
  const { enabled, enable, disable, progress, percent, preparing, error, model } =
    useEmbeddingsRuntime();
  const downloading =
    progress?.phase === "checking" || progress?.phase === "downloading" || preparing;

  return (
    <SettingsCard
      id="local-ai"
      title="Local AI"
      description="Small models run on this machine to make search smarter. Nothing leaves your device."
    >
      <div className="flex items-start justify-between gap-4 rounded-lg border border-base-content/10 p-3">
        <div className="flex flex-col gap-1">
          <strong className="text-sm">Enable local AI</strong>
          <p className="text-xs text-muted-foreground">
            Downloads a lightweight runtime once, then only the models you turn on. Turning it off
            stops every local model, background embedding included; search uses text only.
          </p>
        </div>
        <Switch
          checked={enabled}
          onCheckedChange={(checked) => (checked ? enable() : disable())}
          aria-label="Enable local AI"
          data-test="desktop-embeddings-enabled"
        />
      </div>

      <div
        className={`flex flex-col gap-2 transition-opacity md:max-w-xl ${
          enabled ? "opacity-100" : "pointer-events-none opacity-50"
        }`}
      >
        <div className="flex flex-col gap-2 rounded-lg border border-base-content/10 p-3">
          <div className="flex items-center justify-between gap-3">
            <span className="flex items-center gap-2 text-sm">
              <Cpu className="size-4 text-primary" aria-hidden />
              Local AI components
            </span>
            <span
              className="flex items-center gap-1.5 text-xs text-muted-foreground"
              role="status"
              data-test="desktop-embeddings-runtime-status"
            >
              {progress?.phase === "ready" ? (
                <Check className="size-3.5 text-primary" aria-hidden />
              ) : null}
              {progress?.phase === "failed" ? (
                <CircleAlert className="size-3.5 text-warning" aria-hidden />
              ) : null}
              {runtimeStatus({ progress, preparing })}
            </span>
          </div>
          {downloading ? (
            <Progress
              value={percent}
              className={!progress || progress.phase === "checking" ? "animate-pulse" : undefined}
              data-test="desktop-embeddings-progress"
            />
          ) : null}
          {error ? (
            <p className="text-xs text-warning">
              Could not download the runtime: {error}. Turn the switch off and on to retry.
            </p>
          ) : null}
        </div>

        <div className="flex items-center justify-between gap-3 rounded-lg border border-dashed border-base-content/15 p-3">
          <span className="flex items-center gap-2 text-sm">
            <Box className="size-4 text-muted-foreground" aria-hidden />
            Embedding model
          </span>
          {model?.configured ? (
            <Badge variant="secondary">{model.name}</Badge>
          ) : (
            <Badge variant="outline">Not configured yet</Badge>
          )}
        </div>
      </div>
    </SettingsCard>
  );
}
