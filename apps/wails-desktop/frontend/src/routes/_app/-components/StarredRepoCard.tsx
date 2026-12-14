import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { ListedRepo } from "@/data-access-layer/github/repos";
import { useNavigate } from "@tanstack/react-router";
import { Browser } from "@wailsio/runtime";
import { ExternalLink, GitFork, Star } from "lucide-react";
import { formatRepoCount, formatRepoDate, splitRepoFullName } from "./repo-format";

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
 * One starred repo in the list. The row itself opens the detail page (a
 * stretched button); the GitHub action sits above it so the two don't nest.
 */
export function StarredRepoCard({ repo }: { repo: ListedRepo }) {
  const navigate = useNavigate();
  const topics = repo.topics ?? [];
  const { owner, name } = splitRepoFullName(repo.fullName);

  return (
    <li className="group relative">
      <button
        type="button"
        onClick={() =>
          void navigate({ to: "/stars/$owner/$repoName", params: { owner, repoName: name } })
        }
        aria-label={`Open ${repo.fullName}`}
        className="absolute inset-0 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-primary/60"
        data-test="repo-open"
      />
      <div className="pointer-events-none flex flex-col gap-2.5 py-4 pr-1 pl-2 transition-colors group-hover:bg-base-content/[0.03] motion-reduce:transition-none sm:flex-row sm:items-start sm:justify-between sm:gap-6">
        <div className="flex min-w-0 flex-col gap-1.5">
          <div className="flex min-w-0 items-center gap-2">
            <span
              className={`size-2 shrink-0 rounded-full ${
                repo.language ? languageTone(repo.language) : "bg-base-content/20"
              }`}
              aria-hidden
            />
            <span className="truncate font-medium text-base-content group-hover:text-primary">
              {repo.fullName}
            </span>
            {repo.private ? <Badge variant="secondary">Private</Badge> : null}
            {repo.archived ? <Badge variant="outline">Archived</Badge> : null}
          </div>
          {repo.description ? (
            <p className="line-clamp-2 max-w-prose text-sm text-base-content/60">
              {repo.description}
            </p>
          ) : null}
          {topics.length > 0 ? (
            <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-base-content/45">
              {topics.slice(0, 6).map((topic) => (
                <span key={topic}>#{topic}</span>
              ))}
            </div>
          ) : null}
        </div>

        <div className="flex shrink-0 items-center gap-4 text-xs text-base-content/50 tabular-nums sm:flex-col sm:items-end sm:gap-1.5">
          <span className="inline-flex items-center gap-1">
            <Star className="size-3.5" aria-hidden />
            {formatRepoCount(repo.stars)}
          </span>
          <span className="inline-flex items-center gap-1">
            <GitFork className="size-3.5" aria-hidden />
            {formatRepoCount(repo.forks)}
          </span>
          {repo.starredAt ? <span>Starred {formatRepoDate(repo.starredAt)}</span> : null}
          {repo.pushedAt ? <span>Pushed {formatRepoDate(repo.pushedAt)}</span> : null}
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            className="pointer-events-auto relative z-10 text-base-content/40 hover:text-base-content"
            onClick={() => void Browser.OpenURL(repo.htmlUrl)}
            aria-label={`Open ${repo.fullName} on GitHub`}
            data-test="repo-open-github"
          >
            <ExternalLink className="size-3.5" aria-hidden />
          </Button>
        </div>
      </div>
    </li>
  );
}
