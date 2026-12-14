import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { ListedRepo } from "@/data-access-layer/github/repos";
import { cn } from "@/lib/utils";
import { Browser } from "@wailsio/runtime";
import { ArrowUpRight, BookMarked, ExternalLink, GitFork, Star } from "lucide-react";
import { formatRepoCount, formatRepoDate } from "./repo-format";

/**
 * One repo as a compact row, used by search results and the related list: the
 * row opens the in-app detail page, and GitHub and Details are explicit icon
 * buttons next to it. The full-card grid lives in RepoCard. Wrap it in a list
 * item (`<li>`) when it lives in a list.
 */
export function RepoListItem({
  repo,
  onOpenDetails,
  similarity,
  active = false,
  onMouseMove,
  testId,
}: {
  repo: ListedRepo;
  onOpenDetails: () => void;
  /** Search match score in [0, 1]; shown as a percentage when set. */
  similarity?: number;
  /** Keyboard highlight in the command palette. */
  active?: boolean;
  onMouseMove?: () => void;
  testId?: string;
}) {
  const topics = repo.topics ?? [];
  return (
    <div
      onMouseMove={onMouseMove}
      className={cn(
        "group relative flex items-start gap-3 px-3 py-2 transition-colors hover:bg-base-content/[0.03]",
        active && "bg-base-content/5",
      )}
      data-test={testId ?? "repo-item"}
    >
      {/* The whole row opens the in-app page; the actions below sit above it. */}
      <button
        type="button"
        onClick={onOpenDetails}
        aria-label={`Open ${repo.fullName}`}
        className="focus-visible:ring-primary/60 absolute inset-0 rounded-md outline-none focus-visible:ring-2"
        data-test="repo-open"
      />
      <div className="pointer-events-none flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="text-base-content group-hover:text-primary truncate font-medium">
            {repo.fullName}
          </span>
          {repo.private ? <Badge variant="secondary">Private</Badge> : null}
          {repo.archived ? <Badge variant="outline">Archived</Badge> : null}
        </div>
        {repo.description ? (
          <p className="text-base-content/60 line-clamp-2 max-w-prose text-sm">
            {repo.description}
          </p>
        ) : null}
        <div className="text-base-content/45 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
          <span className="inline-flex items-center gap-1">
            {repo.starredAt ? (
              <Star className="size-3" aria-hidden />
            ) : (
              <BookMarked className="size-3" aria-hidden />
            )}
            {repo.starredAt ? "Starred" : "Mine"}
          </span>
          {repo.language ? <span>{repo.language}</span> : null}
          <span className="inline-flex items-center gap-1">
            <Star className="size-3" aria-hidden />
            {formatRepoCount(repo.stars)}
          </span>
          <span className="inline-flex items-center gap-1">
            <GitFork className="size-3" aria-hidden />
            {formatRepoCount(repo.forks)}
          </span>
          {repo.starredAt ? <span>Starred {formatRepoDate(repo.starredAt)}</span> : null}
          {repo.pushedAt ? <span>Pushed {formatRepoDate(repo.pushedAt)}</span> : null}
          {topics.slice(0, 6).map((topic) => (
            <span key={topic}>#{topic}</span>
          ))}
        </div>
      </div>
      <div className="relative z-10 flex shrink-0 items-center gap-0.5">
        {similarity !== undefined ? (
          <span className="text-base-content/40 mr-1 text-xs tabular-nums">
            {Math.round(similarity * 100)}%
          </span>
        ) : null}
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          onClick={() => void Browser.OpenURL(repo.htmlUrl)}
          title="Open on GitHub"
          aria-label={`Open ${repo.fullName} on GitHub`}
          data-test="repo-open-github"
        >
          <ExternalLink className="size-3.5" aria-hidden />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          onClick={onOpenDetails}
          title="Open details"
          aria-label={`Open details for ${repo.fullName}`}
          data-test="repo-open-details"
        >
          <ArrowUpRight className="size-3.5" aria-hidden />
        </Button>
      </div>
    </div>
  );
}
