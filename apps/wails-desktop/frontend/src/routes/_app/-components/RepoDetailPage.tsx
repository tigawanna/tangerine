import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useRepoDetail } from "@/data-access-layer/github/repos";
import { activeTab, closeTab } from "@/modules/desktop-shell/tabs-state";
import { getTabsState, updateTabs } from "@/modules/desktop-shell/tabs-store";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { Browser } from "@wailsio/runtime";
import {
  Bookmark,
  ChevronLeft,
  Clock,
  Ellipsis,
  ExternalLink,
  GitFork,
  Star,
  type LucideIcon,
} from "lucide-react";
import { useState, type ReactNode } from "react";
import { ReadmeMarkdown } from "./ReadmeMarkdown";
import { RelatedRepos } from "./RelatedRepos";
import { RepoOptionsDialog } from "./RepoOptionsDialog";
import { formatRepoCount, formatRepoDate, splitRepoFullName } from "./repo-format";

/**
 * /stars/$owner/$repoName: one stored repo's README, facts and embedding
 * neighbours. Every read is local (the Go store), so the page works offline
 * once ingested.
 */
export function RepoDetailPage({ fullName }: { fullName: string }) {
  const detail = useRepoDetail(fullName);
  const navigate = useNavigate();
  const router = useRouter();
  // Going back leaves this detail tab behind for nothing: return to the tab
  // we came from, then close this one. `onResolved` waits for the popstate
  // navigation so the origin tab is active before the close hands over.
  const back = () => {
    const tab = activeTab({ state: getTabsState() });
    const closeThisTab = () => {
      if (tab) updateTabs({ change: (state) => closeTab({ state, id: tab.id }) });
    };
    if (!tab) {
      void navigate({ to: "/stars" });
      return;
    }
    if (!router.history.canGoBack()) {
      // Restored tab with no history: go to the list, then drop this tab.
      void navigate({ to: "/stars" }).then(closeThisTab);
      return;
    }
    const unsubscribe = router.subscribe("onResolved", () => {
      unsubscribe();
      closeThisTab();
    });
    router.history.back();
  };
  // Hooks stay above the loading/error returns: options is only rendered once
  // the repo is loaded, but useState must run on every render.
  const [optionsOpen, setOptionsOpen] = useState(false);

  if (detail.isPending) {
    return (
      <div className="mx-auto flex w-full max-w-5xl flex-col gap-6" data-test="repo-detail-loading">
        <Skeleton className="h-8 w-32" />
        <Skeleton className="h-32 w-full" />
        <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_16rem]">
          <Skeleton className="h-96 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </div>
    );
  }

  if (detail.error) {
    return (
      <div
        className="mx-auto flex w-full max-w-5xl flex-col items-start gap-4"
        data-test="repo-detail-error"
      >
        <Button type="button" variant="ghost" size="sm" onClick={back} data-test="repo-detail-back">
          <ChevronLeft className="size-4" aria-hidden />
          Back
        </Button>
        <p className="font-serif text-xl">Repository not found</p>
        <p className="max-w-prose text-sm text-base-content/60">
          It may have been unstarred or pruned by the last ingest. {String(detail.error)}
        </p>
      </div>
    );
  }

  const repo = detail.data;
  const { owner, name } = splitRepoFullName(repo.fullName);
  const topics = repo.topics ?? [];

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-7 pb-12" data-test="repo-detail">
      <header className="flex flex-col gap-4 border-b border-base-content/10 pb-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 items-center gap-1">
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              onClick={back}
              aria-label="Go back"
              title="Go back"
              className="-ml-1 shrink-0"
              data-test="repo-detail-back"
            >
              <ChevronLeft className="size-5" aria-hidden />
            </Button>
            <h1 className="min-w-0 font-serif text-3xl tracking-tight break-words">
              {owner ? <span className="text-base-content/40">{owner} / </span> : null}
              {name}
            </h1>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void Browser.OpenURL(repo.htmlUrl)}
              data-test="repo-detail-github"
            >
              View on GitHub
              <ExternalLink className="size-3.5" aria-hidden />
            </Button>
            <Button
              type="button"
              variant="outline"
              size="icon-sm"
              onClick={() => setOptionsOpen(true)}
              aria-label="Repository options"
              title="Repository options"
              data-test="repo-options"
            >
              <Ellipsis className="size-4" aria-hidden />
            </Button>
          </div>
        </div>

        {repo.description ? (
          <p className="max-w-3xl text-base-content/70">{repo.description}</p>
        ) : null}

        {topics.length > 0 ? (
          <div className="flex flex-wrap gap-1.5">
            {topics.map((topic) => (
              <Badge key={topic} variant="outline">
                {topic}
              </Badge>
            ))}
          </div>
        ) : null}

        <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-sm text-base-content/55">
          {repo.private ? <Badge variant="secondary">Private</Badge> : null}
          {repo.fork ? <Badge variant="outline">Fork</Badge> : null}
          {repo.archived ? <Badge variant="outline">Archived</Badge> : null}
          <HeaderStat icon={Star} label={`${formatRepoCount(repo.stars)} stars`} />
          <HeaderStat icon={GitFork} label={`${formatRepoCount(repo.forks)} forks`} />
          {repo.starredAt ? (
            <HeaderStat icon={Bookmark} label={`Starred ${formatRepoDate(repo.starredAt)}`} />
          ) : null}
          {repo.pushedAt ? (
            <HeaderStat icon={Clock} label={`Pushed ${formatRepoDate(repo.pushedAt)}`} />
          ) : null}
        </div>
      </header>

      <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_16rem]">
        <section className="flex min-w-0 flex-col gap-3">
          <h2 className="font-serif text-xl">README</h2>
          {repo.readme ? (
            <ReadmeMarkdown
              markdown={repo.readme}
              repoFullName={repo.fullName}
              defaultBranch={repo.defaultBranch}
            />
          ) : (
            <p className="text-sm text-base-content/50">No README stored for this repository.</p>
          )}
        </section>

        <aside className="flex flex-col gap-8">
          <section className="flex flex-col gap-1">
            <h2 className="font-serif text-lg">Facts</h2>
            <dl className="mt-1 flex flex-col">
              <Fact label="Language">{repo.language}</Fact>
              <Fact label="License">{repo.license}</Fact>
              <Fact label="Branch">{repo.defaultBranch || null}</Fact>
              <Fact label="Created">{formatRepoDate(repo.createdAt)}</Fact>
              <Fact label="Updated">{formatRepoDate(repo.updatedAt)}</Fact>
              <Fact label="Homepage">
                {repo.homepage ? <HomepageLink url={repo.homepage} /> : null}
              </Fact>
            </dl>
          </section>

          <RelatedRepos repoId={repo.id} />
        </aside>
      </div>

      <RepoOptionsDialog
        repo={repo}
        open={optionsOpen}
        onOpenChange={setOptionsOpen}
        onDeleted={back}
      />
    </div>
  );
}

function HeaderStat({ icon: Icon, label }: { icon: LucideIcon; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <Icon className="size-3.5" aria-hidden />
      {label}
    </span>
  );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  if (!children) {
    return null;
  }
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-base-content/10 py-2">
      <dt className="shrink-0 text-xs text-base-content/45">{label}</dt>
      <dd className="min-w-0 text-right text-sm text-base-content/75">{children}</dd>
    </div>
  );
}

function HomepageLink({ url }: { url: string }) {
  let label = url;
  try {
    label = new URL(url).hostname;
  } catch {
    // Keep the raw string: some repos store a bare domain.
  }
  return (
    <button
      type="button"
      onClick={() => void Browser.OpenURL(url)}
      className="max-w-full truncate text-primary underline underline-offset-2"
    >
      {label}
    </button>
  );
}
