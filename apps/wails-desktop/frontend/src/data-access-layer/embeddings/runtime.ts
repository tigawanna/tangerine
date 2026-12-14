import { EmbeddingsRuntime } from "@bindings/events";
import {
  LiteRTService,
  type Progress,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/embeddings";
import { Events } from "@wailsio/runtime";
import { useEffect, useState } from "react";

export type { Progress };

/** localStorage key; same "tangerine-desktop-*" family as appearance settings. */
const EnabledKey = "tangerine-desktop-embeddings-enabled";

/** Whether the user turned local AI on. Read once as the hook's initial state. */
export function readEmbeddingsEnabled(): boolean {
  return localStorage.getItem(EnabledKey) === "true";
}

function writeEmbeddingsEnabled({ enabled }: { enabled: boolean }): void {
  localStorage.setItem(EnabledKey, String(enabled));
}

/**
 * 0-100 for the runtime progress bar. Go reports one file at a time, so a raw
 * percentage would jump back to 0 when the next library starts. Keeping the
 * highest value seen gives the user one bar that only ever climbs; 100 is held
 * back until Go says "ready", so a tick always means the runtime is usable.
 */
export function nextPercent({ progress, seen }: { progress: Progress; seen: number }): number {
  if (progress.phase === "ready") return 100;
  if (progress.phase !== "downloading" || progress.total <= 0) return seen;
  const raw = Math.round((progress.bytes / progress.total) * 100);
  return Math.max(seen, Math.min(99, raw));
}

/** Subscribes to embeddings:runtime; returns the unsubscribe function. */
export function subscribeToRuntimeProgress(onProgress: (progress: Progress) => void): () => void {
  return Events.On(EmbeddingsRuntime, (event: { data: Progress }) => onProgress(event.data));
}

/**
 * Switch state, live download progress and the prepare call in one place.
 * Enabling persists the choice and starts the (idempotent) runtime download;
 * progress arrives as events, so the promise never has to be awaited for UI.
 */
export function useEmbeddingsRuntime() {
  const [enabled, setEnabled] = useState(readEmbeddingsEnabled);
  const [progress, setProgress] = useState<Progress | null>(null);
  const [highWater, setHighWater] = useState(0);
  const [preparing, setPreparing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [model, setModel] = useState<{ configured: boolean; name: string } | null>(null);

  useEffect(() => {
    return subscribeToRuntimeProgress((next) => {
      setProgress(next);
      setHighWater((seen) => nextPercent({ progress: next, seen }));
    });
  }, []);

  // Model info is static for the process; read it once.
  useEffect(() => {
    let cancelled = false;
    void Promise.all([LiteRTService.ModelConfigured(), LiteRTService.ModelName()]).then(
      ([configured, name]) => {
        if (!cancelled) setModel({ configured, name });
      },
    );
    return () => {
      cancelled = true;
    };
  }, []);

  // On mount, and whenever the switch flips on: check whether a previous run
  // already staged the runtime, otherwise download it. The effect's cleanup
  // stops late results from touching state after unmount.
  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    setPreparing(true);
    setError(null);
    void (async () => {
      try {
        const latest = await LiteRTService.Status();
        if (cancelled) return;
        // Re-seed from the last update: reopening settings mid-download
        // otherwise restarts the bar at 0 even though bytes already arrived.
        if (latest.phase) {
          setProgress(latest);
          setHighWater((seen) => nextPercent({ progress: latest, seen }));
        }
        if (latest.phase === "ready") return;
        await LiteRTService.Prepare();
      } catch (cause) {
        if (!cancelled) setError(cause instanceof Error ? cause.message : String(cause));
      } finally {
        if (!cancelled) setPreparing(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [enabled]);

  function enable(): void {
    writeEmbeddingsEnabled({ enabled: true });
    setEnabled(true);
  }

  function disable(): void {
    writeEmbeddingsEnabled({ enabled: false });
    setEnabled(false);
  }

  const percent = progress?.phase === "ready" ? 100 : highWater;
  return { enabled, enable, disable, progress, percent, preparing, error, model };
}

/** Latest embeddings:runtime event, for pages that do not own the enable switch. */
export function useRuntimeProgress(): Progress | null {
  const [progress, setProgress] = useState<Progress | null>(null);
  useEffect(() => subscribeToRuntimeProgress(setProgress), []);
  return progress;
}
