/* The one switch for all background embedding. Off: embed jobs stop at their
   next chunk and search uses text only; repos left without a vector are
   queued again when it comes back on (internal/embeddings/pacing.go). */
import { Switch } from "@/components/ui/switch";
import { useEmbeddingSettings } from "@/data-access-layer/embeddings/settings";

export function EmbeddingSwitch() {
  const { settings, update } = useEmbeddingSettings();
  const localAIOff = !settings.localAI;
  return (
    <div className="flex items-start justify-between gap-4 rounded-lg border border-base-content/10 p-3">
      <label htmlFor="embedding-enabled" className="flex flex-col gap-0.5 text-sm">
        <span>Search by meaning</span>
        <span className="text-xs text-muted-foreground">
          A small model on this computer turns repositories into vectors so search finds related
          ideas, not just the same words. Turn it off to stop all embedding at once: running jobs
          stop, search uses text only, and repositories missed meanwhile are queued again when you
          turn it back on.
          {localAIOff ? " Local AI is off in Settings → AI, so nothing runs either way." : ""}
        </span>
      </label>
      <Switch
        id="embedding-enabled"
        checked={settings.enabled}
        onCheckedChange={(enabled) => update({ enabled })}
        data-test="embedding-enabled"
      />
    </div>
  );
}
