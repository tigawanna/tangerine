import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  type ListedRepo,
  type RepoRelation,
  type RepoSyncStatus,
  useRepoList,
  useSyncRepos,
  useSyncStatus,
} from "@/data-access-layer/github/repos";
import { Browser } from "@wailsio/runtime";
import { GitFork, RefreshCw, Star } from "lucide-react";
import type { ReactNode } from "react";

/** Shared UI for /repos (owned) and /stars (starred). */
export function RepoList({ relation, title }: { relation: RepoRelation; title: string }) {
  const repos = useRepoList(relation);
  const status = useSyncStatus();
  const sync = useSyncRepos();
  const description =
    relation === "owner"
      ? "Your repositories, from the local sync."
      : "Your starred repositories, from the local sync.";

  return (
    <div className="flex max-w-5xl flex-col gap-5">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h1 className="font-serif text-2xl">{title}</h1>
          <p className="text-base-content/60 text-sm">{description}</p>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={sync.isPending || status.data?.running}
          onClick={() => sync.mutate()}
          data-test="repos-sync"
        >
          <RefreshCw
            className={sync.isPending || status.data?.running ? "size-4 animate-spin" : "size-4"}
            aria-hidden
          />
          Sync
        </Button>
      </header>

      <SyncBanner
        status={status.data}
        error={status.error ? String(status.error) : null}
        syncError={sync.error ? String(sync.error) : null}
      />
      <Cards
        relation={relation}
        repos={repos.data ?? []}
        isPending={repos.isPending}
        error={repos.error ? String(repos.error) : null}
      />
    </div>
  );
}

function SyncBanner({
  status,
  error,
  syncError,
}: {
  status: RepoSyncStatus | undefined;
  error: string | null;
  syncError: string | null;
}) {
  if (syncError) {
    return (
      <Banner tone="error" testId="sync-error">
        Could not start sync: {syncError}
      </Banner>
    );
  }
  if (error) {
    return (
      <Banner tone="error" testId="sync-status-error">
        Could not load sync status: {error}
      </Banner>
    );
  }
  if (!status) {
    return null;
  }
  if (status.rateLimitedUntil) {
    return (
      <Banner tone="warn" testId="sync-rate-limited">
        GitHub rate limit ({status.rateLimitReason || "wait"}) — resuming after{" "}
        {formatDate(status.rateLimitedUntil)}.
      </Banner>
    );
  }
  if (status.running) {
    const queued = status.queue.waiting + status.queue.delayed + status.queue.running;
    return (
      <Banner tone="info" testId="sync-running">
        Syncing repositories… {queued} job{queued === 1 ? "" : "s"} in the queue.
      </Banner>
    );
  }
  return (
    <p className="text-base-content/50 text-xs" data-test="sync-summary">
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
            Nothing stored yet. Run a sync to load your repositories.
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
