/* The last 10 minutes, one point per 2 s sample: CPU split between the Go
   process and the page's WebView, and memory. */
import { formatBytes, formatPercent } from "@/data-access-layer/telemetry/format";
import {
  recentSamplesQueryOptions,
  telemetrySettingsQueryOptions,
} from "@/data-access-layer/telemetry/telemetry";
import { useQuery } from "@tanstack/react-query";
import { SettingsCard } from "../SettingsCard";
import { TimeChart } from "./charts";

export function LiveCard() {
  const { data: samples = [] } = useQuery(recentSamplesQueryOptions);
  const { data: settings } = useQuery(telemetrySettingsQueryOptions);
  const latest = samples.at(-1);
  return (
    <SettingsCard
      id="performance"
      title="Live"
      description="This app's share of your CPU (all cores = 100%) and its memory, sampled every 2 seconds."
    >
      {latest ? (
        <dl className="grid grid-cols-2 gap-3 text-sm sm:grid-cols-4" data-test="perf-live-stats">
          <Stat label="CPU" value={formatPercent({ value: latest.cpuPercent })} />
          <Stat label="Memory" value={formatBytes({ bytes: latest.rssBytes })} />
          <Stat label="Go heap" value={formatBytes({ bytes: latest.goHeapBytes })} />
          <Stat label="Processes" value={String(latest.processes)} />
        </dl>
      ) : (
        <p className="text-sm text-muted-foreground">
          {settings?.monitor === false
            ? "The performance monitor is off. Turn it on under Performance data below."
            : "Waiting for the first sample…"}
        </p>
      )}
      {latest?.activities?.length ? (
        <p className="text-xs text-muted-foreground">Running: {latest.activities.join(", ")}</p>
      ) : null}
      <TimeChart
        label="CPU · app (solid) and page (dashed)"
        format={(value) => formatPercent({ value })}
        series={[
          { values: samples.map((s) => s.appCpuPercent), className: "text-primary", area: true },
          {
            values: samples.map((s) => s.webviewCpuPercent),
            className: "text-secondary",
            dashed: true,
          },
        ]}
      />
      <TimeChart
        label="Memory"
        format={(bytes) => formatBytes({ bytes })}
        series={[{ values: samples.map((s) => s.rssBytes), className: "text-accent" }]}
      />
    </SettingsCard>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex flex-col">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-lg tabular-nums">{value}</dd>
    </div>
  );
}
