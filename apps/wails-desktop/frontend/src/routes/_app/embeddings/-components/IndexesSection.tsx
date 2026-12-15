import { Progress } from "@/components/ui/progress";
import { useEmbeddingUsage } from "@/data-access-layer/embeddings/vectors";
import { useIngestStatus } from "@/data-access-layer/github/repos";
import { QueueControls } from "../../-components/shell/status-bar/QueueControls";

/**
 * What is indexed, at a glance: how far each stage of the pipeline has got
 * (fetched from GitHub, README read, embedded with the model in use), then
 * every model that has vectors stored. Stop and pause sit at the top, since
 * this is where someone looks when indexing gets in the way.
 */
export function IndexesSection() {
  const { data: status } = useIngestStatus();
  const usage = useEmbeddingUsage();
  const counts = status?.counts;
  const repos = counts?.repos ?? 0;
  const stages = [
    {
      label: "Repositories fetched",
      value: repos,
      hint: `${counts?.owned ?? 0} owned, ${counts?.starred ?? 0} starred`,
    },
    { label: "READMEs read", value: counts?.enriched ?? 0, hint: "Text the model embeds" },
    {
      label: "Embedded",
      value: counts?.embedded ?? 0,
      hint: status?.embeddingModel || "No model in use",
    },
  ];

  return (
    <section className="flex flex-col gap-5" data-test="embeddings-indexes">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="min-w-64 flex-1 text-sm text-base-content/60">
          <span className="text-base-content tabular-nums">{counts?.embedded ?? 0}</span> of{" "}
          <span className="tabular-nums">{repos}</span> repositories are searchable by meaning.
        </p>
        <QueueControls />
      </div>

      <table className="w-full text-sm" data-test="embeddings-index-stages">
        <thead className="text-xs text-base-content/50">
          <tr className="border-b border-base-content/10">
            <th className="py-1.5 text-left font-normal">Stage</th>
            <th className="w-1/3 py-1.5 font-normal" aria-label="Coverage" />
            <th className="py-1.5 text-right font-normal">Repositories</th>
          </tr>
        </thead>
        <tbody>
          {stages.map((stage) => (
            <tr key={stage.label} className="border-b border-base-content/5 last:border-b-0">
              <td className="py-2">
                <div>{stage.label}</div>
                <div className="text-xs text-base-content/50">{stage.hint}</div>
              </td>
              <td className="py-2 pr-4">
                <Progress value={repos > 0 ? (stage.value / repos) * 100 : 0} className="h-1" />
              </td>
              <td className="py-2 text-right tabular-nums text-base-content/60">
                {stage.value} / {repos}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      <div className="flex flex-col gap-2">
        <h3 className="text-xs font-medium tracking-wide text-base-content/50 uppercase">
          Vectors stored per model
        </h3>
        {(usage.data ?? []).length === 0 ? (
          <p className="text-sm text-base-content/60">No vectors stored yet.</p>
        ) : (
          <ul className="flex flex-col divide-y divide-base-content/10 rounded-lg border border-base-content/10">
            {(usage.data ?? []).map((row) => (
              <li key={row.model} className="flex items-center justify-between px-3 py-2 text-sm">
                <span className="font-mono text-xs">{row.model}</span>
                <span className="tabular-nums text-base-content/60">{row.rows} vectors</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
