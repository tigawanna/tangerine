import { Skeleton } from "@/components/ui/skeleton";
import { useRelatedRepos } from "@/data-access-layer/github/repos";
import { useNavigate } from "@tanstack/react-router";
import { RepoListItem } from "./RepoListItem";
import { repoDetailTarget } from "./search/repo-detail-target";

/**
 * Embedding neighbours of one repo. The Go side ranks every repo linked to
 * the viewer (owned or starred) by cosine similarity; an empty list is the
 * normal state before the embed job has run.
 */
export function RelatedRepos({ repoId }: { repoId: number }) {
  const related = useRelatedRepos(repoId);
  const navigate = useNavigate();

  return (
    <section className="flex flex-col gap-3" data-test="related-repos">
      <h2 className="font-serif text-lg">Related</h2>
      {related.isPending ? (
        <div className="flex flex-col gap-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : related.error ? (
        <p className="text-xs text-error">Could not load related repositories.</p>
      ) : related.data && related.data.length > 0 ? (
        <ul className="flex flex-col divide-y divide-base-content/10">
          {related.data.map(({ repo, similarity }) => (
            <li key={repo.id}>
              <RepoListItem
                repo={repo}
                similarity={similarity}
                compact
                onOpenDetails={() => void navigate(repoDetailTarget(repo))}
              />
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-xs leading-relaxed text-base-content/50">
          No related repositories yet. They appear once this repo and its neighbours are embedded.
        </p>
      )}
    </section>
  );
}
