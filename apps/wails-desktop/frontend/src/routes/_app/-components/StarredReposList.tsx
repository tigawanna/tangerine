import { DataPager } from "@/components/data-pager";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  RepoPageSize,
  repoListQueryOptions,
  useIngestStatus,
  useRefreshLatest,
  useStartIngest,
  type IngestStatus,
  type ListedRepo,
} from "@/data-access-layer/github/repos";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { RefreshCw } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { IngestActivity } from "./IngestActivity";
import { RepoListItem } from "./RepoListItem";
import { RepoSearch } from "./search/RepoSearch";
import { repoDetailTarget } from "./search/repo-detail-target";

/**
 * /stars: the viewer's starred repos from the local store, one page at a
 * time. Starred-only on purpose: the owned list has its own component, so
 * neither has to carry the other's variants.
 */
export function StarredReposList() {
  const [page, setPage] = useState(0);
  const navigate = useNavigate();
  const repos = useQuery({
    ...repoListQueryOptions("star", page * RepoPageSize),
    placeholderData: keepPreviousData,
  });
  const status = useIngestStatus();
  const total = status.data?.counts.starred ?? 0;

  // A prune or a purge can shrink the list under the current page.
  useEffect(() => {
    if (page > 0 && page * RepoPageSize >= total) {
      setPage(Math.max(0, Math.ceil(total / RepoPageSize) - 1));
    }
  }, [page, total]);

  const ingest = useStartIngest();
  const refresh = useRefreshLatest();
  const busy = ingest.isPending || refresh.isPending || status.data?.running;

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-base-content/10 pb-5">
        <div className="flex flex-col gap-1.5">
          <h1 className="font-serif text-3xl tracking-tight">Starred</h1>
          <p className="max-w-prose text-sm text-base-content/60">
            Repositories you starred, kept locally with their READMEs and embeddings.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <IngestActivity status={status.data} />
          <Button
            type="button"
            size="sm"
            disabled={busy}
            onClick={() => refresh.mutate()}
            data-test="repos-refresh"
          >
            <RefreshCw
              className={busy ? "size-4 motion-safe:animate-spin" : "size-4"}
              aria-hidden
            />
            Refresh
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={() => ingest.mutate()}
            data-test="repos-ingest"
            title="Walk every page and prune unstarred or deleted repos"
          >
            Full ingest
          </Button>
        </div>
      </header>

      <IngestBanner
        status={status.data}
        error={status.error ? String(status.error) : null}
        ingestError={
          refresh.error ? String(refresh.error) : ingest.error ? String(ingest.error) : null
        }
      />

      <RepoSearch
        relation="star"
        placeholder="Search your stars by meaning…"
        onSelect={(hit) => void navigate(repoDetailTarget(hit.repo))}
      >
        <StarredRepoList
          repos={repos.data ?? []}
          isPending={repos.isPending}
          error={repos.error ? String(repos.error) : null}
        />
        {status.data ? (
          <DataPager
            page={page}
            pageSize={RepoPageSize}
            total={total}
            onPageChange={setPage}
            label="starred repositories"
            testId="repos-pager-star"
          />
        ) : null}
      </RepoSearch>
    </div>
  );
}

function IngestBanner({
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
        {formatIngestDate(status.rateLimitedUntil)}.
      </Banner>
    );
  }
  return (
    <p
      className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-base-content/50"
      data-test="ingest-summary"
    >
      <span>{status.counts.starred} starred</span>
      <span>{status.counts.embedded} embedded</span>
      <span>{status.counts.repos} stored</span>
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

function StarredRepoList({
  repos,
  isPending,
  error,
}: {
  repos: ListedRepo[];
  isPending: boolean;
  error: string | null;
}) {
  const navigate = useNavigate();
  if (isPending) {
    return (
      <div className="flex flex-col gap-3" data-test="repos-loading">
        <Skeleton className="h-20 w-full" />
        <Skeleton className="h-20 w-full" />
        <Skeleton className="h-20 w-full" />
      </div>
    );
  }
  if (error) {
    return (
      <p
        className="border-y border-base-content/10 py-6 text-sm text-error"
        data-test="repos-error"
      >
        Could not load repositories: {error}
      </p>
    );
  }
  if (repos.length === 0) {
    return (
      <div
        className="flex flex-col items-start gap-3 border-y border-base-content/10 py-10"
        data-test="repos-empty"
      >
        <p className="font-serif text-lg">Nothing starred yet</p>
        <p className="max-w-prose text-sm text-base-content/60">
          Run an ingest to load your starred repositories, their READMEs and embeddings.
        </p>
      </div>
    );
  }
  return (
    <ol
      className="divide-y divide-base-content/10 border-y border-base-content/10"
      data-test="repos-list"
    >
      {repos.map((repo) => (
        <li key={repo.id}>
          <RepoListItem repo={repo} onOpenDetails={() => void navigate(repoDetailTarget(repo))} />
        </li>
      ))}
    </ol>
  );
}

function formatIngestDate(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}
