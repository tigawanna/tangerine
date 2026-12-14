import type { IngestStatus } from "@/data-access-layer/github/repos";
import type { ReactNode } from "react";
import { formatRepoDate } from "./repo-format";

/**
 * Ingest state above a repo list: errors first, then a GitHub rate-limit wait,
 * otherwise the stored counts. Reads only the status query, no list data.
 */
export function RepoIngestBanner({
  status,
  error,
  ingestError,
}: {
  status: IngestStatus | undefined;
  error: string | null;
  ingestError: string | null;
}) {
  if (ingestError) {
    return (
      <Banner tone="error" testId="ingest-error">
        Could not start ingest: {ingestError}
      </Banner>
    );
  }
  if (error) {
    return (
      <Banner tone="error" testId="ingest-status-error">
        Could not load ingest status: {error}
      </Banner>
    );
  }
  if (!status) {
    return null;
  }
  if (status.rateLimitedUntil) {
    return (
      <Banner tone="warn" testId="ingest-rate-limited">
        GitHub rate limit ({status.rateLimitReason || "wait"}) — resuming after{" "}
        {formatRepoDate(status.rateLimitedUntil)}.
      </Banner>
    );
  }
  return (
    <p
      className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-base-content/50"
      data-test="ingest-summary"
    >
      <span>{status.counts.owned} owned</span>
      <span>{status.counts.starred} starred</span>
      <span>{status.counts.repos} stored</span>
      <span>{status.counts.embedded} embedded</span>
    </p>
  );
}

function Banner({
  tone,
  testId,
  children,
}: {
  tone: "error" | "warn" | "info";
  testId: string;
  children: ReactNode;
}) {
  const color =
    tone === "error"
      ? "border-error/40 text-error"
      : tone === "warn"
        ? "border-warning/40 text-warning"
        : "border-primary/30 text-primary";
  return (
    <div className={`rounded-box border px-3 py-2 text-sm ${color}`} data-test={testId}>
      {children}
    </div>
  );
}
