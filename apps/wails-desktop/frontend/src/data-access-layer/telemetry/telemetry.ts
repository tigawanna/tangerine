/* Typed access to Go's performance monitor (internal/telemetry): live CPU and
   memory samples, per-minute history, spikes (including unclean exits) and
   settings. Null slices from Go become []. */
import { TelemetrySample, TelemetrySpike } from "@bindings/events";
import type {
  GPULoad,
  MachineLoad,
  MinuteStats,
  Sample,
  Settings,
  Spike,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/telemetry";
import * as Telemetry from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/telemetry/service";
import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";
import { useEffect } from "react";
import { appendSample } from "./format";

export type { GPULoad, MachineLoad, MinuteStats, Sample, Settings as TelemetrySettings, Spike };

export const TelemetryRecentKey = ["telemetry", "recent"];
export const TelemetrySettingsKey = ["telemetry", "settings"];
export const TelemetrySpikesKey = ["telemetry", "spikes"];
export const TelemetryHistoryKey = ["telemetry", "history"];

/** The last 10 minutes of 2 s samples; useTelemetryLive appends to this cache. */
export const recentSamplesQueryOptions = queryOptions({
  queryKey: TelemetryRecentKey,
  queryFn: async () => (await Telemetry.Recent()) ?? [],
  staleTime: Number.POSITIVE_INFINITY,
});

export const telemetrySettingsQueryOptions = queryOptions({
  queryKey: TelemetrySettingsKey,
  queryFn: () => Telemetry.Settings(),
});

export const spikesQueryOptions = queryOptions({
  queryKey: TelemetrySpikesKey,
  queryFn: async () => (await Telemetry.Spikes(50)) ?? [],
});

/** Whole-machine CPU, RAM and GPU for the Embeddings widgets and Settings →
    Performance; polled only while a component using it is mounted. */
export const machineLoadQueryOptions = queryOptions({
  queryKey: ["telemetry", "machine"],
  queryFn: () => Telemetry.Machine(),
  refetchInterval: 2_000,
});

/** Per-minute stats for the last `hours`. */
export function historyQueryOptions({ hours }: { hours: number }) {
  return queryOptions({
    queryKey: [...TelemetryHistoryKey, hours],
    queryFn: async () => (await Telemetry.History(hours)) ?? [],
    refetchInterval: 60_000,
  });
}

/** One subscription to Go's sample and spike events, mounted by the status bar. */
export function useTelemetryLive() {
  const queryClient = useQueryClient();
  useEffect(() => {
    const offSample = Events.On(TelemetrySample, (event: { data: Sample }) => {
      queryClient.setQueryData<Sample[]>(TelemetryRecentKey, (samples) =>
        appendSample({ samples: samples ?? [], sample: event.data }),
      );
    });
    const offSpike = Events.On(TelemetrySpike, () => {
      void queryClient.invalidateQueries({ queryKey: TelemetrySpikesKey });
    });
    return () => {
      offSample();
      offSpike();
    };
  }, [queryClient]);
}

/** Save settings, then refresh everything they change. */
export function useSaveTelemetrySettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (settings: Settings) => Telemetry.SetSettings(settings),
    onSettled: () => {
      for (const queryKey of [
        TelemetrySettingsKey,
        TelemetryRecentKey,
        TelemetryHistoryKey,
        TelemetrySpikesKey,
      ]) {
        void queryClient.invalidateQueries({ queryKey });
      }
    },
  });
}

/** Delete saved and in-memory history. */
export function useClearTelemetryHistory() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => Telemetry.ClearHistory(),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: TelemetryHistoryKey });
      void queryClient.invalidateQueries({ queryKey: TelemetrySpikesKey });
    },
  });
}
