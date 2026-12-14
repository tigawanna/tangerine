import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { githubUserProfileQueryOptions } from "@/data-access-layer/github/profile";
import { GithubRestError } from "@/data-access-layer/github/rest";
import { useQuery } from "@tanstack/react-query";
import { getRouteApi, Link, useRouter } from "@tanstack/react-router";
import { Activity } from "react";
import { ProfileHeader } from "./ProfileHeader";
import { ProfilePeoplePanel } from "./ProfilePeoplePanel";
import { ProfileRepoPanel, ProfileUserRepoPanel } from "./ProfileRepoPanels";
import type { ProfileTab } from "./profile-search";

const appRoute = getRouteApi("/_app");

/**
 * Profile hub shared by the viewer (/profile) and any GitHub user
 * (/profile/$login): header, then Repos / Starred / Followers / Following.
 * The viewer's repo tabs read the local store; another user's read GitHub.
 */
export function ProfilePage({
  login,
  tab,
  onTabChange,
}: {
  /** Omitted on /profile: the signed-in viewer. */
  login?: string;
  tab: ProfileTab;
  onTabChange: (tab: ProfileTab) => void;
}) {
  const { user } = appRoute.useRouteContext();
  const viewerLogin = user.githubUsername;
  const isViewer =
    login == null || (viewerLogin != null && login.toLowerCase() === viewerLogin.toLowerCase());
  // A login on the route that happens to be the viewer still uses the viewer
  // endpoints (/user gives private fields) and the local repo store.
  const otherLogin = isViewer ? undefined : login;
  const profileQuery = useQuery(githubUserProfileQueryOptions(otherLogin));

  if (
    otherLogin != null &&
    profileQuery.error instanceof GithubRestError &&
    profileQuery.error.status === 404
  ) {
    return <UnknownUser login={otherLogin} />;
  }

  const profile = profileQuery.data;
  const isOrg = profile?.type === "Organization";
  const tabs: ProfileTab[] = isOrg
    ? ["repos", "followers", "following"]
    : ["repos", "starred", "followers", "following"];
  // The URL may still say "starred" after landing on an org: fall back to Repos.
  const activeTab = tabs.includes(tab) ? tab : "repos";

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6" data-test="profile-page">
      <ProfileHeader profile={profile} viewer={user} login={login} isViewer={isViewer} />

      <Tabs
        value={activeTab}
        onValueChange={(next) => onTabChange(next as ProfileTab)}
        className="gap-4"
      >
        <TabsList className="grid h-auto w-full grid-cols-2 gap-0 lg:grid-cols-4">
          {tabs.map((value) => (
            <TabsTrigger
              key={value}
              value={value}
              className="capitalize"
              data-test={`profile-tab-${value}`}
            >
              {value}
            </TabsTrigger>
          ))}
        </TabsList>

        {/* Activity keeps every panel mounted (page state survives tab
            switches) while only the active one is visible, like the web. */}
        {isViewer ? (
          <>
            <Activity mode={activeTab === "repos" ? "visible" : "hidden"}>
              <ProfileRepoPanel relation="owner" />
            </Activity>
            <Activity mode={activeTab === "starred" ? "visible" : "hidden"}>
              <ProfileRepoPanel relation="star" />
            </Activity>
          </>
        ) : otherLogin ? (
          <>
            <Activity mode={activeTab === "repos" ? "visible" : "hidden"}>
              <ProfileUserRepoPanel login={otherLogin} relation="repos" />
            </Activity>
            <Activity mode={activeTab === "starred" ? "visible" : "hidden"}>
              <ProfileUserRepoPanel login={otherLogin} relation="starred" />
            </Activity>
          </>
        ) : null}

        <Activity mode={activeTab === "followers" ? "visible" : "hidden"}>
          <ProfilePeoplePanel login={otherLogin} relation="followers" />
        </Activity>
        <Activity mode={activeTab === "following" ? "visible" : "hidden"}>
          <ProfilePeoplePanel login={otherLogin} relation="following" />
        </Activity>
      </Tabs>
    </div>
  );
}

/** A login GitHub does not know: say so instead of an empty hub. */
function UnknownUser({ login }: { login: string }) {
  const router = useRouter();
  return (
    <div
      className="border-base-300 mx-auto flex w-full max-w-xl flex-col items-start gap-4 rounded-xl border border-dashed p-8"
      data-test="profile-not-found"
    >
      <div className="space-y-1">
        <p className="font-serif text-xl">No one named @{login}</p>
        <p className="text-base-content/60 text-sm">
          GitHub has no user or organization with that login.
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" size="sm" onClick={() => router.history.back()}>
          Go back
        </Button>
        <Button asChild size="sm">
          <Link to="/profile">Your profile</Link>
        </Button>
      </div>
    </div>
  );
}
