/* The monitor's on/off switch, whether history is saved, for how long, and
   a way to clear it. Everything stays on this device. */
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import {
  telemetrySettingsQueryOptions,
  useClearTelemetryHistory,
  useSaveTelemetrySettings,
  type TelemetrySettings,
} from "@/data-access-layer/telemetry/telemetry";
import { useQuery } from "@tanstack/react-query";
import { SettingsCard } from "../SettingsCard";

const RETENTION = [1, 7, 14, 30];

export function DataCard() {
  const { data: settings } = useQuery(telemetrySettingsQueryOptions);
  const save = useSaveTelemetrySettings();
  const clear = useClearTelemetryHistory();
  if (!settings) return null;
  const update = (patch: Partial<TelemetrySettings>) => save.mutate({ ...settings, ...patch });
  return (
    <SettingsCard
      id="performance-data"
      title="Performance data"
      description="Saved on this device only, in the app's state folder. Nothing is sent anywhere."
    >
      <ToggleRow
        id="perf-monitor"
        title="Performance monitor"
        detail="Measures this app's CPU and memory every 2 seconds. Off: nothing is measured or recorded, and the status bar readout hides."
        checked={settings.monitor}
        onChange={(checked) => update({ monitor: checked })}
      />
      <ToggleRow
        id="perf-keep-history"
        title="Save performance history"
        detail="Off: the live view and this session's history only, gone when the app closes."
        checked={settings.keepHistory}
        disabled={!settings.monitor}
        onChange={(checked) => update({ keepHistory: checked })}
      />
      <div className="flex flex-wrap items-center justify-between gap-4 text-sm">
        <label htmlFor="perf-retention">Keep for</label>
        <select
          id="perf-retention"
          className="select select-sm"
          value={settings.retentionDays}
          onChange={(event) => update({ retentionDays: Number(event.target.value) })}
        >
          {RETENTION.map((days) => (
            <option key={days} value={days}>
              {days === 1 ? "1 day" : `${days} days`}
            </option>
          ))}
        </select>
      </div>
      <div>
        <Button
          variant="outline"
          size="sm"
          disabled={clear.isPending}
          onClick={() => clear.mutate()}
          data-test="perf-clear-history"
        >
          Clear performance history
        </Button>
      </div>
    </SettingsCard>
  );
}

function ToggleRow({
  id,
  title,
  detail,
  checked,
  disabled,
  onChange,
}: {
  id: string;
  title: string;
  detail: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-4">
      <label htmlFor={id} className="flex flex-col gap-0.5 text-sm">
        <span>{title}</span>
        <span className="text-xs text-muted-foreground">{detail}</span>
      </label>
      <Switch
        id={id}
        data-test={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
      />
    </div>
  );
}
