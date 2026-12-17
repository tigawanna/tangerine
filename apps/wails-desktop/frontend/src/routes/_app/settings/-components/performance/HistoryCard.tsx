/* Per-minute medians and p95 over a chosen range, and a histogram of minutes
   by median CPU: is the app usually quiet, and how often does it work hard? */
import {
  cpuHistogram,
  formatBytes,
  formatPercent,
  typicalCpu,
} from "@/data-access-layer/telemetry/format";
import { historyQueryOptions } from "@/data-access-layer/telemetry/telemetry";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { SettingsCard } from "../SettingsCard";
import { BarChart, TimeChart } from "./charts";

const RANGES = [
  { hours: 1, label: "Last hour" },
  { hours: 24, label: "Last 24 hours" },
  { hours: 24 * 7, label: "Last 7 days" },
];

export function HistoryCard() {
  const [hours, setHours] = useState(24);
  const { data: minutes = [] } = useQuery(historyQueryOptions({ hours }));
  const peakMemory = Math.max(0, ...minutes.map((m) => m.rssMax));
  return (
    <SettingsCard
      id="performance-history"
      title="History"
      description="Per-minute summaries. Turn saving off under Performance data to keep only this session."
    >
      <div className="flex flex-wrap items-center justify-between gap-3 text-sm">
        <span>
          Typical CPU {formatPercent({ value: typicalCpu({ minutes }) })} · peak memory{" "}
          {formatBytes({ bytes: peakMemory })} · {minutes.length} minutes
        </span>
        <select
          className="select select-sm"
          value={hours}
          onChange={(event) => setHours(Number(event.target.value))}
          data-test="perf-history-range"
        >
          {RANGES.map((range) => (
            <option key={range.hours} value={range.hours}>
              {range.label}
            </option>
          ))}
        </select>
      </div>
      <TimeChart
        label="CPU per minute · median (solid) and p95 (dashed)"
        format={(value) => formatPercent({ value })}
        series={[
          { values: minutes.map((m) => m.cpuMedian), className: "text-primary", area: true },
          { values: minutes.map((m) => m.cpuP95), className: "text-warning", dashed: true },
        ]}
      />
      <BarChart
        label="Minutes by median CPU"
        bars={cpuHistogram({ minutes }).map((bin) => ({ label: bin.label, value: bin.minutes }))}
      />
    </SettingsCard>
  );
}
