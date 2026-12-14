import { Skeleton } from "@/components/ui/skeleton";
import { useRelatedRepos } from "@/data-access-layer/github/repos";
import { useNavigate } from "@tanstack/react-router";
import { splitRepoFullName } from "./repo-format";

/**
 * Embedding neighbours of one repo. The Go side ranks the viewer's other
 * starred repos by cosine similarity; an empty list is the normal state
 * before the embed job has run.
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
        <ul className="flex flex-col">
          {related.data.map(({ repo, similarity }) => {
            const percent = Math.round(similarity * 100);
            const { owner, name } = splitRepoFullName(repo.fullName);
            return (
              <li key={repo.id}>
                <button
                  type="button"
                  onClick={() =>
                    void navigate({
                      to: "/stars/$owner/$repoName",
                      params: { owner, repoName: name },
                    })
                  }
                  className="group flex w-full flex-col gap-1.5 border-b border-base-content/10 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-primary/60"
                >
                  <span className="flex items-baseline justify-between gap-3">
                    <span className="truncate text-sm group-hover:text-primary">
                      {repo.fullName}
                    </span>
                    <span className="shrink-0 text-xs text-base-content/40 tabular-nums">
                      {percent}%
                    </span>
                  </span>
                  {repo.description ? (
                    <span className="line-clamp-1 text-xs text-base-content/50">
                      {repo.description}
                    </span>
                  ) : null}
                  <span className="block h-px w-full bg-base-content/10" aria-hidden>
                    <span className="block h-px bg-primary/60" style={{ width: `${percent}%` }} />
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="text-xs leading-relaxed text-base-content/50">
          No related repositories yet. They appear once this repo and its neighbours are embedded.
        </p>
      )}
    </section>
  );
}
