import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { ListedRepo } from "@/data-access-layer/github/repos";
import { cn } from "@/lib/utils";
import { Browser } from "@wailsio/runtime";
import { ArrowUpRight, BookMarked, ExternalLink, GitFork, Star } from "lucide-react";
import { formatRepoCount, formatRepoDate } from "./repo-format";

/** Theme tokens only: a language name always gets the same dot colour. */
const LanguageTones = [
  "bg-primary",
  "bg-secondary",
  "bg-accent",
  "bg-info",
  "bg-success",
  "bg-warning",
] as const;

/** Stable hash so the palette choice survives re-renders and reorders. */
function languageTone(language: string): string {
  let hash = 0;
  for (const character of language) {
    hash = (hash * 31 + character.charCodeAt(0)) >>> 0;
  }
  return LanguageTones[hash % LanguageTones.length];
}

/**
 * One repo row, shared by the owned/starred lists, search results and the
 * related list, so they all behave the same: the row opens the in-app detail
 * page, and GitHub and Details are explicit buttons next to it. Wrap it in a
 * list item (`<li>`) when it lives in a list. compact trades topics, dates and
 * labelled actions for the tighter palette/related spacing.
 */
export function RepoListItem({
  repo,
  onOpenDetails,
  similarity,
  active = false,
  compact = false,
  onMouseMove,
  testId,
}: {
  repo: ListedRepo;
  onOpenDetails: () => void;
  /** Search match score in [0, 1]; shown as a percentage when set. */
  similarity?: number;
  /** Keyboard highlight in the command palette. */
  active?: boolean;
  compact?: boolean;
  onMouseMove?: () => void;
  testId?: string;
}) {
  const topics = repo.topics ?? [];
  const actionSize = compact ? "icon-xs" : "xs";
  return (
    <div
      onMouseMove={onMouseMove}
      className={cn(
        "group relative flex items-start gap-3 transition-colors hover:bg-base-content/[0.03]",
        compact ? "px-3 py-2" : "py-4 pr-1 pl-2",
        active && "bg-base-content/5",
      )}
      data-test={testId ?? "repo-item"}
    >
      {/* The whole row opens the in-app page; the actions below sit above it. */}
      <button
        type="button"
        onClick={onOpenDetails}
        aria-label={`Open ${repo.fullName}`}
        className="absolute inset-0 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-primary/60"
        data-test="repo-open"
      />
      <div className="pointer-events-none flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span
            className={cn(
              "size-2 shrink-0 rounded-full",
              repo.language ? languageTone(repo.language) : "bg-base-content/20",
            )}
            aria-hidden
          />
          <span className="truncate font-medium text-base-content group-hover:text-primary">
            {repo.fullName}
          </span>
          {repo.private ? <Badge variant="secondary">Private</Badge> : null}
          {repo.archived ? <Badge variant="outline">Archived</Badge> : null}
          {!compact && repo.hasReadme ? <Badge variant="outline">README</Badge> : null}
          {!compact && repo.fork ? <Badge variant="outline">Fork</Badge> : null}
        </div>
        {repo.description ? (
          <p className="line-clamp-2 max-w-prose text-sm text-base-content/60">
            {repo.description}
          </p>
        ) : null}
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-base-content/45">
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
          {!compact && repo.starredAt ? (
            <span>Starred {formatRepoDate(repo.starredAt)}</span>
          ) : null}
          {!compact && repo.pushedAt ? <span>Pushed {formatRepoDate(repo.pushedAt)}</span> : null}
          {!compact ? topics.slice(0, 6).map((topic) => <span key={topic}>#{topic}</span>) : null}
        </div>
      </div>
      <div className="relative z-10 flex shrink-0 items-center gap-0.5">
        {similarity !== undefined ? (
          <span className="mr-1 text-xs text-base-content/40 tabular-nums">
            {Math.round(similarity * 100)}%
          </span>
        ) : null}
        <Button
          type="button"
          variant="ghost"
          size={actionSize}
          onClick={() => void Browser.OpenURL(repo.htmlUrl)}
          title="Open on GitHub"
          aria-label={`Open ${repo.fullName} on GitHub`}
          data-test="repo-open-github"
        >
          <ExternalLink className="size-3.5" aria-hidden />
          {compact ? null : "GitHub"}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size={actionSize}
          onClick={onOpenDetails}
          title="Open details"
          aria-label={`Open details for ${repo.fullName}`}
          data-test="repo-open-details"
        >
          <ArrowUpRight className="size-3.5" aria-hidden />
          {compact ? null : "Details"}
        </Button>
      </div>
    </div>
  );
}
