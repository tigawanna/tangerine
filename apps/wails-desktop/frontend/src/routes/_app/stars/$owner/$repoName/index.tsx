import { relatedReposQueryOptions, repoDetailQueryOptions } from "@/data-access-layer/github/repos";
import { createFileRoute } from "@tanstack/react-router";
import { RepoDetailPage } from "../../../-components/RepoDetailPage";

export const Route = createFileRoute("/_app/stars/$owner/$repoName/")({
  // Preloaded on row hover, so the README is usually cached before the click.
  // Errors stay in the page: RepoDetailPage has its own "not found" state.
  loader: async ({ context, params }) => {
    if (!params.owner || !params.repoName) return;
    try {
      const detail = await context.queryClient.ensureQueryData(
        repoDetailQueryOptions(`${params.owner}/${params.repoName}`),
      );
      // The neighbours render right after the README; warm them too.
      void context.queryClient.prefetchQuery(relatedReposQueryOptions(detail.id));
    } catch {
      // The page shows the query's error; a loader throw would replace it
      // with the router error boundary.
    }
  },
  component: StarredRepoDetailRoute,
});

function StarredRepoDetailRoute() {
  const { owner, repoName } = Route.useParams();

  if (!owner || !repoName) {
    return <p className="text-sm text-error">That repository path is not valid.</p>;
  }
  return <RepoDetailPage fullName={`${owner}/${repoName}`} />;
}
