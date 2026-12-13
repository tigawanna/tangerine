import { githubProfileQueryOptions } from "@/data-access-layer/github/profile";
import { createFileRoute } from "@tanstack/react-router";
import { ProfilePage } from "./-components/ProfilePage";

export const Route = createFileRoute("/_app/profile/")({
  loader: ({ context }) => {
    // Warm the GitHub profile; the page still renders from the session if it fails.
    void context.queryClient.prefetchQuery(githubProfileQueryOptions);
  },
  component: ProfilePage,
});
