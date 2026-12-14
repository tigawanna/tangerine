import { githubUserProfileQueryOptions } from "@/data-access-layer/github/profile";
import { createFileRoute } from "@tanstack/react-router";
import { startTransition } from "react";
import { ProfilePage } from "./-components/ProfilePage";
import { profileSearchSchema, resolveProfileTab } from "./-components/profile-search";

export const Route = createFileRoute("/_app/profile/")({
  validateSearch: profileSearchSchema,
  loader: ({ context }) => {
    // Warm the GitHub profile; the page still renders from the session if it fails.
    void context.queryClient.prefetchQuery(githubUserProfileQueryOptions());
  },
  component: ViewerProfileRoute,
});

function ViewerProfileRoute() {
  const { tab } = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <ProfilePage
      tab={resolveProfileTab({ tab })}
      onTabChange={(next) => {
        startTransition(() => {
          void navigate({ search: (prev) => ({ ...prev, tab: next }), replace: true });
        });
      }}
    />
  );
}
