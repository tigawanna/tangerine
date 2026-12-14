import { ingestStatusQueryOptions, repoListQueryOptions } from "@/data-access-layer/github/repos";
import { createFileRoute } from "@tanstack/react-router";
import { StarredReposList } from "../-components/StarredReposList";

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
  component: () => <StarredReposList />,
});
