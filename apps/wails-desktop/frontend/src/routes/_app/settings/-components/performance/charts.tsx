/* Two dependency-free SVG charts for Settings → Performance: a line/area over
   time and a vertical bar histogram. They stretch to the card's width and
   colour themselves from the theme (currentColor + DaisyUI tokens). */

type Series = { values: number[]; className: string; area?: boolean; dashed?: boolean };

const WIDTH = 600;

/** Lines over a shared x axis (index order) scaled to the largest value. */
export function TimeChart({
  series,
  height = 120,
  max,
  label,
  format,
}: {
  series: Series[];
  height?: number;
  /** Top of the y axis; defaults to the largest value (at least 1). */
  max?: number;
  label: string;
  format: (value: number) => string;
}) {
  const count = Math.max(...series.map((s) => s.values.length), 0);
  const top = max ?? Math.max(1, ...series.flatMap((s) => s.values));
  if (count < 2) {
    return <p className="text-sm text-muted-foreground">Not enough data yet.</p>;
  }
  const x = (index: number) => (index / (count - 1)) * WIDTH;
  const y = (value: number) => height - (Math.min(value, top) / top) * (height - 4) - 2;
  const points = (values: number[]) => values.map((v, i) => `${x(i)},${y(v)}`).join(" ");
  return (
    <figure className="flex flex-col gap-1" aria-label={label}>
      <div className="flex justify-between text-[11px] text-muted-foreground">
        <span>{label}</span>
        <span>max {format(top)}</span>
      </div>
      <svg
        viewBox={`0 0 ${WIDTH} ${height}`}
        preserveAspectRatio="none"
        className="h-28 w-full rounded border border-base-content/10"
        role="img"
      >
        {series.map((s) => (
          <g key={s.className} className={s.className}>
            {s.area ? (
              <polygon
                points={`0,${height} ${points(s.values)} ${x(s.values.length - 1)},${height}`}
                fill="currentColor"
                opacity={0.2}
              />
            ) : null}
            <polyline
              points={points(s.values)}
              fill="none"
              stroke="currentColor"
              strokeWidth={1.5}
              strokeDasharray={s.dashed ? "4 3" : undefined}
              vectorEffect="non-scaling-stroke"
            />
          </g>
        ))}
      </svg>
    </figure>
  );
}

/** Labelled bars, e.g. minutes per CPU band. */
export function BarChart({
  bars,
  label,
}: {
  bars: { label: string; value: number }[];
  label: string;
}) {
  const top = Math.max(1, ...bars.map((bar) => bar.value));
  return (
    <figure className="flex flex-col gap-1" aria-label={label}>
      <span className="text-[11px] text-muted-foreground">{label}</span>
      <div className="flex h-24 items-end gap-1">
        {bars.map((bar) => (
          <div
            key={bar.label}
            className="flex flex-1 flex-col items-center gap-1"
            title={`${bar.label}: ${bar.value}`}
          >
            <div
              className="w-full rounded-t bg-primary/70"
              style={{ height: `${(bar.value / top) * 100}%`, minHeight: bar.value > 0 ? 2 : 0 }}
            />
          </div>
        ))}
      </div>
      <div className="flex gap-1 text-[10px] text-muted-foreground">
        {bars.map((bar) => (
          <span key={bar.label} className="flex-1 truncate text-center">
            {bar.label}
          </span>
        ))}
      </div>
    </figure>
  );
}
