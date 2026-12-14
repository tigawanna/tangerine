import { githubUserProfileQueryOptions } from "@/data-access-layer/github/profile";
import { createFileRoute } from "@tanstack/react-router";
import { startTransition } from "react";
import { ProfilePage } from "../-components/ProfilePage";
import { profileSearchSchema, resolveProfileTab } from "../-components/profile-search";

export const Route = createFileRoute("/_app/profile/$login/")({
  validateSearch: profileSearchSchema,
  loader: ({ context, params }) => {
    // Warm the GitHub profile; a 404 is handled by the page itself.
    void context.queryClient.prefetchQuery(githubUserProfileQueryOptions(params.login));
  },
  component: UserProfileRoute,
});

function UserProfileRoute() {
  const { login } = Route.useParams();
  const { tab } = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <ProfilePage
      login={login}
      tab={resolveProfileTab({ tab })}
      onTabChange={(next) => {
        startTransition(() => {
          void navigate({ search: (prev) => ({ ...prev, tab: next }), replace: true });
        });
      }}
    />
  );
}
