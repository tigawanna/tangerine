import { createFileRoute } from "@tanstack/react-router";
import { RepoDetailPage } from "../../../-components/RepoDetailPage";

export const Route = createFileRoute("/_app/stars/$owner/$repoName/")({
  component: StarredRepoDetailRoute,
});

function StarredRepoDetailRoute() {
  const { owner, repoName } = Route.useParams();

  if (!owner || !repoName) {
    return <p className="text-sm text-error">That repository path is not valid.</p>;
  }
  return <RepoDetailPage fullName={`${owner}/${repoName}`} />;
}
