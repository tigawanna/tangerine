import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { DataPager } from "@/components/data-pager";
import {
  type ListedRepo,
  type RepoRelation,
  type IngestStatus,
  RepoPageSize,
  useStartIngest,
  useRefreshLatest,
  useIngestStatus,
  repoListQueryOptions,
} from "@/data-access-layer/github/repos";
import { Browser } from "@wailsio/runtime";
import { GitFork, RefreshCw, Star } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";

/** Shared UI for /repos (owned) and /stars (starred). */
export function RepoList({ relation, title }: { relation: RepoRelation; title: string }) {
  const [page, setPage] = useState(0);
  //  useRepoList(relation, page * RepoPageSize);
  const repos = useQuery(repoListQueryOptions(relation, page * RepoPageSize));
  const status = useIngestStatus();
  const total = status.data
    ? relation === "owner"
      ? status.data.counts.owned
      : status.data.counts.starred
    : 0;

  // A prune or a purge can shrink the list under the current page.
  useEffect(() => {
    if (page > 0 && page * RepoPageSize >= total) {
      setPage(Math.max(0, Math.ceil(total / RepoPageSize) - 1));
    }
  }, [page, total]);

  const ingest = useStartIngest();
  const refresh = useRefreshLatest();
  const busy = ingest.isPending || refresh.isPending || status.data?.running;
  const description =
    relation === "owner"
      ? "Your repositories, from the local ingest."
      : "Your starred repositories, from the local ingest.";

  return (
    <div className="flex max-w-5xl flex-col gap-5">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h1 className="font-serif text-2xl">{title}</h1>
          <p className="text-base-content/60 text-sm">{description}</p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            size="sm"
            disabled={busy}
            onClick={() => refresh.mutate()}
            data-test="repos-refresh"
          >
            <RefreshCw className={busy ? "size-4 animate-spin" : "size-4"} aria-hidden />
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
      <Cards
        relation={relation}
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
          label="repositories"
          testId={`repos-pager-${relation}`}
        />
      ) : null}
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
        {formatDate(status.rateLimitedUntil)}.
      </Banner>
    );
  }
  if (status.running) {
    const queued = status.queue.waiting + status.queue.delayed + status.queue.running;
    return (
      <Banner tone="info" testId="ingest-running">
        Ingesting repositories… {queued} job{queued === 1 ? "" : "s"} in the queue.
      </Banner>
    );
  }
  return (
    <p className="text-base-content/50 text-xs" data-test="ingest-summary">
      {status.counts.owned} owned · {status.counts.starred} starred · {status.counts.repos} stored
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
      ? "border-destructive/40 text-destructive"
      : tone === "warn"
        ? "border-warning/40 text-warning"
        : "border-primary/30 text-primary";
  return (
    <div className={`rounded-box border px-3 py-2 text-sm ${color}`} data-test={testId}>
      {children}
    </div>
  );
}

function Cards({
  relation,
  repos,
  isPending,
  error,
}: {
  relation: RepoRelation;
  repos: ListedRepo[];
  isPending: boolean;
  error: string | null;
}) {
  if (isPending) {
    return (
      <div className="flex flex-col gap-3" data-test="repos-loading">
        <Skeleton className="h-28 w-full" />
        <Skeleton className="h-28 w-full" />
        <Skeleton className="h-28 w-full" />
      </div>
    );
  }
  if (error) {
    return (
      <Card>
        <CardContent className="py-6 text-sm" data-test="repos-error">
          Could not load repositories: {error}
        </CardContent>
      </Card>
    );
  }
  if (repos.length === 0) {
    return (
      <Card>
        <CardContent className="flex flex-col items-start gap-3 py-8" data-test="repos-empty">
          <p className="text-base-content/70 text-sm">
            Nothing stored yet. Run an ingest to load your repositories.
          </p>
        </CardContent>
      </Card>
    );
  }
  return (
    <div className="flex flex-col gap-3" data-test="repos-list">
      {repos.map((repo) => (
        <RepoCard key={repo.id} repo={repo} relation={relation} />
      ))}
    </div>
  );
}

function RepoCard({ repo, relation }: { repo: ListedRepo; relation: RepoRelation }) {
  return (
    <Card data-test="repo-card">
      <CardContent className="flex flex-col gap-2 py-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <button
            type="button"
            className="text-primary min-w-0 break-all text-left font-medium hover:underline"
            onClick={() => void Browser.OpenURL(repo.htmlUrl)}
            data-test="repo-open"
          >
            {repo.fullName}
          </button>
          <div className="flex flex-wrap gap-1">
            {repo.private ? <Badge variant="secondary">Private</Badge> : null}
            {repo.fork ? <Badge variant="outline">Fork</Badge> : null}
            {repo.archived ? <Badge variant="outline">Archived</Badge> : null}
            {repo.hasReadme ? <Badge variant="outline">README</Badge> : null}
          </div>
        </div>

        {repo.description ? (
          <p className="text-base-content/70 text-sm">{repo.description}</p>
        ) : null}

        <div className="text-base-content/60 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
          {repo.language ? <span>{repo.language}</span> : null}
          <span className="inline-flex items-center gap-1">
            <Star className="size-3.5" aria-hidden />
            {repo.stars}
          </span>
          <span className="inline-flex items-center gap-1">
            <GitFork className="size-3.5" aria-hidden />
            {repo.forks}
          </span>
          {relation === "star" && repo.starredAt ? (
            <span>Starred {formatDate(repo.starredAt)}</span>
          ) : null}
          {repo.pushedAt ? <span>Pushed {formatDate(repo.pushedAt)}</span> : null}
        </div>

        {repo.topics?.length ? (
          <div className="flex flex-wrap gap-1">
            {repo.topics.slice(0, 6).map((topic) => (
              <Badge key={topic} variant="outline">
                {topic}
              </Badge>
            ))}
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}

function formatDate(value: string): string {
  return new Date(value).toLocaleDateString();
}
