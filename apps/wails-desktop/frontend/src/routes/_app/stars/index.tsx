import { ingestStatusQueryOptions, repoListQueryOptions } from "@/data-access-layer/github/repos";
import { createFileRoute } from "@tanstack/react-router";
import { StarredReposList } from "../-components/StarredReposList";
import { validateRepoListSearch } from "../-components/search/repo-list-search";

export const Route = createFileRoute("/_app/stars/")({
  // Also runs on link hover (defaultPreload: "intent"), so the first page is
  // usually cached before the click. allSettled keeps a Go error on the page's
  // own error state instead of throwing into the router error boundary.
  loader: async ({ context }) => {
    await Promise.allSettled([
      context.queryClient.ensureQueryData(repoListQueryOptions("star", 0)),
      context.queryClient.ensureQueryData(ingestStatusQueryOptions),
    ]);
  },
  validateSearch: validateRepoListSearch,
  component: StarredReposListPage,
});

function StarredReposListPage() {
  const { q } = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <StarredReposList
      query={q ?? ""}
      // replace: typing should not leave one history entry per keystroke.
      onQueryChange={(value) =>
        void navigate({ to: "/stars", search: { q: value || undefined }, replace: true })
      }
    />
  );
}
