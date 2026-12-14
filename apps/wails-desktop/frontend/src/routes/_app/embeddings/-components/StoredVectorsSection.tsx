import { DataPager } from "@/components/data-pager";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import {
  EmbeddingPageSize,
  useEmbeddingRows,
  useEmbeddingUsage,
  usePurgeEmbeddings,
} from "@/data-access-layer/embeddings/vectors";
import type { SearchRelation } from "@/data-access-layer/github/repos";
import { Copy, Trash2 } from "lucide-react";
import { useState } from "react";
import { EmbeddingsSearchSection } from "./EmbeddingsSearchSection";

/**
 * Stored vectors: search them by meaning, filter by model, page through them,
 * optionally carry the float32 values so one can be copied out, and purge a
 * model's storage. The search lives here because it ranks these vectors.
 */
export function StoredVectorsSection({
  query,
  filter,
  onQueryChange,
  onFilterChange,
}: {
  query: string;
  filter: SearchRelation;
  onQueryChange: (value: string) => void;
  onFilterChange: (value: SearchRelation) => void;
}) {
  const [model, setModel] = useState("");
  const [includeVectors, setIncludeVectors] = useState(false);
  const [page, setPage] = useState(0);

  const usage = useEmbeddingUsage();
  const rows = useEmbeddingRows({
    model,
    includeVectors,
    limit: EmbeddingPageSize,
    offset: page * EmbeddingPageSize,
  });
  const purge = usePurgeEmbeddings();

  const summaries = usage.data ?? [];
  const filtered = model === "" ? null : summaries.find((summary) => summary.model === model);
  const total = rows.data?.total ?? 0;

  function changeModel(next: string) {
    setModel(next === "all" ? "" : next);
    setPage(0);
  }

  function purgeModel() {
    if (!filtered) return;
    const confirmed = window.confirm(
      `Delete ${filtered.rows} stored vectors for ${filtered.model}? Repositories stay and can be re-embedded.`,
    );
    if (!confirmed) return;
    purge.mutate(filtered.model, {
      onSuccess: () => {
        setPage(0);
        setModel("");
      },
    });
  }

  return (
    <section className="flex flex-col gap-3" data-test="embeddings-vectors">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="font-medium text-lg">Stored vectors</h2>
          <p className="text-sm text-base-content/60">
            What the embedding models have written to the local database.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select value={model === "" ? "all" : model} onValueChange={changeModel}>
            <SelectTrigger className="w-64" data-test="embeddings-filter-model">
              <SelectValue placeholder="All models" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All models</SelectItem>
              {summaries.map((summary) => (
                <SelectItem key={summary.model} value={summary.model}>
                  {summary.model} ({summary.rows})
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <label className="flex items-center gap-2 text-sm text-base-content/60">
            <Switch
              checked={includeVectors}
              onCheckedChange={(checked) => {
                setIncludeVectors(checked);
                setPage(0);
              }}
              aria-label="Include embedding vectors"
              data-test="embeddings-include-vectors"
            />
            Include vectors
          </label>
          {filtered ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={purge.isPending}
              onClick={purgeModel}
              data-test="embeddings-purge-model"
            >
              <Trash2 className="size-4" aria-hidden />
              Purge {filtered.model}
            </Button>
          ) : null}
        </div>
      </div>

      <EmbeddingsSearchSection
        query={query}
        filter={filter}
        onQueryChange={onQueryChange}
        onFilterChange={onFilterChange}
      />

      <div className="overflow-x-auto rounded-lg border border-base-content/10">
        <table className="w-full text-left text-sm">
          <thead className="bg-base-content/5 text-xs tracking-wide text-base-content/60 uppercase">
            <tr>
              <th className="px-3 py-2 font-medium">Repository</th>
              <th className="px-3 py-2 font-medium">Model</th>
              <th className="px-3 py-2 font-medium">Chunk</th>
              <th className="px-3 py-2 font-medium">Dims</th>
              <th className="px-3 py-2 font-medium">Embedded at</th>
              {includeVectors ? <th className="px-3 py-2 font-medium">Vector</th> : null}
            </tr>
          </thead>
          <tbody>
            {(rows.data?.rows ?? []).map((row) => (
              <tr
                key={`${row.repoId}:${row.model}:${row.chunk}`}
                className="border-t border-base-content/5 align-top"
              >
                <td className="px-3 py-2">{row.repoFullName}</td>
                <td className="px-3 py-2">
                  <Badge variant="secondary">{row.model}</Badge>
                </td>
                <td className="px-3 py-2 tabular-nums">{row.chunk}</td>
                <td className="px-3 py-2 tabular-nums">{row.dimensions}</td>
                <td className="px-3 py-2 text-base-content/60">{row.embeddedAt}</td>
                {includeVectors ? (
                  <td className="px-3 py-2">
                    <VectorCell vector={row.vector} />
                  </td>
                ) : null}
              </tr>
            ))}
            {rows.isPending ? (
              <tr>
                <td className="px-3 py-6 text-base-content/60" colSpan={includeVectors ? 6 : 5}>
                  Loading stored vectors…
                </td>
              </tr>
            ) : null}
            {!rows.isPending && total === 0 ? (
              <tr>
                <td className="px-3 py-6 text-base-content/60" colSpan={includeVectors ? 6 : 5}>
                  Nothing stored for this filter yet. Re-embed repositories to fill it.
                </td>
              </tr>
            ) : null}
          </tbody>
        </table>
      </div>

      {rows.error ? (
        <p className="text-sm text-warning">Could not read stored vectors: {String(rows.error)}</p>
      ) : null}
      {purge.error ? (
        <p className="text-sm text-warning">Purge failed: {String(purge.error)}</p>
      ) : null}

      <DataPager
        page={page}
        pageSize={EmbeddingPageSize}
        total={total}
        onPageChange={setPage}
        label="vectors"
        testId="embeddings-vectors-pager"
      />
    </section>
  );
}

/** One row's vector: collapsed to a preview, expandable, copyable as JSON. */
function VectorCell({ vector }: { vector: number[] | null | undefined }) {
  const [copied, setCopied] = useState(false);
  if (!vector) {
    return <span className="text-base-content/40">–</span>;
  }
  const json = JSON.stringify(vector);
  const preview = vector
    .slice(0, 4)
    .map((value) => value.toFixed(3))
    .join(", ");

  async function copy() {
    await navigator.clipboard.writeText(json);
    setCopied(true);
  }

  return (
    <details className="max-w-md">
      <summary className="cursor-pointer font-mono text-xs text-base-content/60">
        [{preview}…] ({vector.length}d)
      </summary>
      <div className="mt-1 flex flex-col gap-1">
        <Button type="button" variant="outline" size="sm" onClick={() => void copy()}>
          <Copy className="size-3.5" aria-hidden />
          {copied ? "Copied" : "Copy JSON"}
        </Button>
        <pre className="max-h-40 overflow-auto rounded bg-base-content/5 p-2 font-mono text-[10px] whitespace-pre-wrap break-all text-base-content/60">
          {json}
        </pre>
      </div>
    </details>
  );
}
