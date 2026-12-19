/* Local AI and embedding settings, read and saved in Go
   (internal/embeddings/settings.go): the two on/off switches, cool-down and
   core mode. Settings → AI, Settings → Embeddings and Embeddings → Activity all
   use this one hook, so they never disagree. */
import {
  CoreMode,
  LiteRTService,
  type EmbeddingSettings,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/embeddings";
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

export { CoreMode, type EmbeddingSettings };

const Defaults: EmbeddingSettings = {
  localAI: true,
  enabled: true,
  coolDown: true,
  cores: CoreMode.CoresBalanced,
};

export const embeddingSettingsQueryOptions = queryOptions({
  queryKey: ["embeddings", "settings"],
  queryFn: () => LiteRTService.Settings(),
});

const coreThreadsQueryOptions = queryOptions({
  queryKey: ["embeddings", "core-threads"],
  queryFn: async () => (await LiteRTService.CoreThreads()) ?? {},
  staleTime: Number.POSITIVE_INFINITY,
});

/** Whether embedding is resting longer on its own because the machine is busy. */
export const embeddingThrottledQueryOptions = queryOptions({
  queryKey: ["embeddings", "throttled"],
  queryFn: () => LiteRTService.Throttled(),
  refetchInterval: 3_000,
});

export function useEmbeddingSettings() {
  const queryClient = useQueryClient();
  const { data = Defaults } = useQuery(embeddingSettingsQueryOptions);
  const { data: threads } = useQuery(coreThreadsQueryOptions);
  const save = useMutation({
    mutationFn: (next: EmbeddingSettings) => LiteRTService.SetSettings(next),
    onSuccess: (saved) => queryClient.setQueryData(embeddingSettingsQueryOptions.queryKey, saved),
  });
  // Show the value being saved straight away, not after the round trip.
  const settings = save.isPending && save.variables ? save.variables : data;
  return {
    settings,
    /** Background embedding may run: local AI and embedding are both on. */
    active: settings.localAI && settings.enabled,
    balancedThreads: threads?.[CoreMode.CoresBalanced] ?? 1,
    allThreads: threads?.[CoreMode.CoresAll] ?? 1,
    update: (change: Partial<EmbeddingSettings>) => save.mutate({ ...settings, ...change }),
    error: save.error,
  };
}

/** Where older versions kept "Enable local AI": in the WebView only, so Go
    never saw it and background embedding ran regardless. */
const LegacyLocalAIKey = "tangerine-desktop-embeddings-enabled";

/** Carries an old WebView-only switch over to Go once, then forgets it.
    Called from main.tsx before the app renders. */
export async function migrateLegacyLocalAISwitch(): Promise<void> {
  const value = localStorage.getItem(LegacyLocalAIKey);
  if (value === null) return;
  const current = await LiteRTService.Settings();
  await LiteRTService.SetSettings({ ...current, localAI: value === "true" });
  localStorage.removeItem(LegacyLocalAIKey);
}
