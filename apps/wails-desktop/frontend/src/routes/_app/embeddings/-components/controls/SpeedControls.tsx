/* How hard embedding may work: the cool-down switch and the core mode, with
   the automatic cool-down explained under them. Shown on Embeddings →
   Activity (next to the work it affects) and in Settings → Embeddings. */
import { Switch } from "@/components/ui/switch";
import { CoreMode, useEmbeddingSettings } from "@/data-access-layer/embeddings/settings";
import { cn } from "@/lib/utils";
import { Flame, Gauge, ShieldCheck } from "lucide-react";

export function SpeedControls({ disabled = false }: { disabled?: boolean }) {
  const { settings, update, balancedThreads, allThreads } = useEmbeddingSettings();
  const turbo = settings.cores === CoreMode.CoresAll;
  const options = [
    {
      mode: CoreMode.CoresBalanced,
      icon: Gauge,
      label: "Balanced",
      detail: `${balancedThreads} of ${allThreads} threads. Leaves most of the processor for you.`,
    },
    {
      mode: CoreMode.CoresAll,
      icon: Flame,
      label: "Turbo",
      detail: `All ${allThreads} threads. Finishes sooner on a machine with many cores.`,
    },
  ];
  return (
    <div
      className={cn("flex flex-col gap-3", disabled && "pointer-events-none opacity-50")}
      data-test="embedding-speed"
    >
      <div className="flex items-start justify-between gap-4 rounded-lg border border-base-content/10 p-3">
        <label htmlFor="embedding-cool-down" className="flex flex-col gap-0.5 text-sm">
          <span>Cool down between embeds</span>
          <span className="text-xs text-muted-foreground">
            Background embedding rests after each item, and rests longer as the CPU heats up, so the
            machine stays cool and quiet. Off embeds faster, at full load.
          </span>
        </label>
        <Switch
          id="embedding-cool-down"
          checked={settings.coolDown}
          onCheckedChange={(coolDown) => update({ coolDown })}
          data-test="embedding-cool-down"
        />
      </div>
      <div role="radiogroup" aria-label="Processor use" className="grid gap-2 sm:grid-cols-2">
        {options.map((option) => (
          <button
            key={option.mode}
            type="button"
            role="radio"
            aria-checked={settings.cores === option.mode}
            onClick={() => update({ cores: option.mode })}
            className={cn(
              "flex items-start gap-2.5 rounded-lg border p-3 text-left text-sm transition-colors",
              settings.cores === option.mode
                ? "border-primary bg-primary/5"
                : "border-base-content/10 hover:border-base-content/25",
            )}
            data-test={`embedding-cores-${option.mode}`}
          >
            <option.icon className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
            <span className="flex flex-col gap-0.5">
              <span className="font-medium">{option.label}</span>
              <span className="text-xs text-muted-foreground">{option.detail}</span>
            </span>
          </button>
        ))}
      </div>
      {turbo ? (
        <p
          className="flex items-start gap-2 rounded-lg border border-warning/40 bg-warning/5 p-3 text-xs"
          role="note"
          data-test="embedding-turbo-warning"
        >
          <Flame className="mt-0.5 size-3.5 shrink-0 text-warning" aria-hidden />
          Turbo keeps every core busy while it embeds. Expect more fan noise and heat, and a laptop
          on battery will drain faster.
        </p>
      ) : null}
      <p className="flex items-start gap-2 text-xs text-muted-foreground">
        <ShieldCheck className="mt-0.5 size-3.5 shrink-0" aria-hidden />
        Whatever you pick, embedding backs off on its own when the computer is under heavy load (CPU
        near 90 °C, other programs using half the processor, or memory almost full). It rests longer
        between items but keeps the same number of cores, so the app keeps working without slowing
        everything else down.
      </p>
    </div>
  );
}
