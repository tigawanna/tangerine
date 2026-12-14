import { Skeleton } from "@/components/ui/skeleton";
import type { ListedRepo } from "@/data-access-layer/github/repos";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { RepoCard } from "./RepoCard";
import { repoDetailTarget } from "./search/repo-detail-target";

/**
 * Auto-filling tracks: as many cards as the window fits, each at least 16rem.
 * The skeleton grid uses the same tracks so the page does not jump on load.
 */
const RepoGridClass = "grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-3";

/**
 * The cards under a repo list's search box: skeletons on the first load, error
 * and empty messages, otherwise a responsive grid of RepoCards. Page changes
 * keep the previous cards (keepPreviousData), so only the first load is a
 * skeleton.
 */
export function RepoListBody({
  repos,
  isPending,
  error,
  emptyTitle,
  emptyDescription,
  onOpenRepo,
}: {
  repos: ListedRepo[];
  isPending: boolean;
  error: string | null;
  emptyTitle: string;
  emptyDescription: string;
  /**
   * Opens a card. Defaults to the in-app detail page; pass a handler for
   * repos that are not in the local store (another user's GitHub repos).
   */
  onOpenRepo?: (repo: ListedRepo) => void;
}) {
  const navigate = useNavigate();
  const router = useRouter();
  if (isPending) {
    return (
      <div className={RepoGridClass} data-test="repos-loading">
        {[0, 1, 2, 3, 4, 5].map((cell) => (
          <div
            key={cell}
            className="border-base-300 flex flex-col gap-3 rounded-xl border p-3"
            aria-hidden
          >
            <Skeleton className="aspect-2/1 w-full rounded-lg" />
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-3 w-full" />
            <Skeleton className="h-3 w-1/2" />
          </div>
        ))}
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
        <p className="font-serif text-lg">{emptyTitle}</p>
        <p className="max-w-prose text-sm text-base-content/60">{emptyDescription}</p>
      </div>
    );
  }
  return (
    <ol className={RepoGridClass} data-test="repos-list">
      {repos.map((repo) => (
        // Cards open a detail page on click; hovering preloads its loader.
        // External repos have no local detail route, so neither applies.
        <li
          key={repo.id}
          className="min-w-0"
          onMouseEnter={
            onOpenRepo ? undefined : () => void router.preloadRoute(repoDetailTarget(repo))
          }
        >
          <RepoCard
            repo={repo}
            onOpenDetails={() => {
              if (onOpenRepo) {
                onOpenRepo(repo);
                return;
              }
              void navigate(repoDetailTarget(repo));
            }}
          />
        </li>
      ))}
    </ol>
  );
}
