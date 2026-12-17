import { Switch } from "@/components/ui/switch";
import {
  useEmbeddingCoolDown,
  useSetEmbeddingCoolDown,
} from "@/data-access-layer/embeddings/models";

/**
 * "Cool down between embeds": background embedding waits after each embed,
 * longer when the CPU runs hot, so a local model doesn't hold the processor
 * at full load (internal/embeddings/pacing.go). On by default.
 */
export function CoolDownSwitch() {
  const { data: on = true } = useEmbeddingCoolDown();
  const save = useSetEmbeddingCoolDown();
  const checked = save.isPending && save.variables !== undefined ? save.variables : on;
  return (
    <div className="flex items-start justify-between gap-4 rounded-lg border border-base-content/10 p-3">
      <label htmlFor="embeddings-cool-down" className="flex flex-col gap-0.5 text-sm">
        <span>Cool down between embeds</span>
        <span className="text-xs text-base-content/60">
          The model runs on your processor. With this on, background embedding pauses after each
          item, and pauses longer when the CPU runs hot, so the machine stays cool and quiet. Turn
          it off to embed faster, at full load.
        </span>
      </label>
      <Switch
        id="embeddings-cool-down"
        checked={checked}
        onCheckedChange={(next) => save.mutate(next)}
        data-test="embeddings-cool-down"
      />
    </div>
  );
}
