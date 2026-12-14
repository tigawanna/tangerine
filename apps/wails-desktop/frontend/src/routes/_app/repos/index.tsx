import { ingestStatusQueryOptions, repoListQueryOptions } from "@/data-access-layer/github/repos";
import { createFileRoute } from "@tanstack/react-router";
import { RepoList } from "../-components/RepoList";

export const Route = createFileRoute("/_app/repos/")({
  // Also runs on link hover (defaultPreload: "intent"), so the first page is
  // usually cached before the click. allSettled keeps a Go error on the page's
  // own error state instead of throwing into the router error boundary.
  loader: async ({ context }) => {
    await Promise.allSettled([
      context.queryClient.ensureQueryData(repoListQueryOptions("owner", 0)),
      context.queryClient.ensureQueryData(ingestStatusQueryOptions),
    ]);
  },
  component: () => <RepoList />,
});
