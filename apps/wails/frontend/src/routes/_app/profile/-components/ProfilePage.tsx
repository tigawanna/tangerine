import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { type GithubProfile, githubProfileQueryOptions } from "@/data-access-layer/github/profile";
import { useQuery } from "@tanstack/react-query";
import { getRouteApi } from "@tanstack/react-router";
import { Browser } from "@wailsio/runtime";
import { Building2, ExternalLink, Link2, MapPin } from "lucide-react";
import type { ReactNode } from "react";
import { initials } from "@/lib/initials";

const appRoute = getRouteApi("/_app");

/** Signed-in user: Better Auth session first, GitHub profile details when they load. */
export function ProfilePage() {
  const { user } = appRoute.useRouteContext();
  const github = useQuery(githubProfileQueryOptions);
  const profile = github.data;
  const login = profile?.login ?? user.githubUsername;

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <Card>
        <CardHeader className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
          <Avatar className="size-20">
            <AvatarImage src={profile?.avatar_url ?? user.image ?? undefined} alt="" />
            <AvatarFallback className="text-xl">{initials(user.name)}</AvatarFallback>
          </Avatar>
          <div className="flex min-w-0 flex-col gap-1">
            <CardTitle className="font-serif text-2xl">{profile?.name ?? user.name}</CardTitle>
            <CardDescription className="flex flex-wrap items-center gap-2">
              {login ? <span>@{login}</span> : null}
              <span>{user.email}</span>
              {user.role ? <Badge variant="secondary">{user.role}</Badge> : null}
            </CardDescription>
            {profile?.html_url ? (
              <button
                type="button"
                className="text-primary inline-flex w-fit items-center gap-1 text-sm hover:underline"
                onClick={() => void Browser.OpenURL(profile.html_url)}
                data-test="profile-open-github"
              >
                View on GitHub <ExternalLink className="size-3.5" aria-hidden />
              </button>
            ) : null}
          </div>
        </CardHeader>
        <CardContent>
          <GithubDetails isPending={github.isPending} error={github.error} profile={profile} />
        </CardContent>
      </Card>
    </div>
  );
}

type GithubDetailsProps = {
  isPending: boolean;
  error: Error | null;
  profile: GithubProfile | undefined;
};

function GithubDetails({ isPending, error, profile }: GithubDetailsProps) {
  if (isPending) {
    return (
      <div className="flex flex-col gap-3" data-test="profile-loading">
        <Skeleton className="h-4 w-2/3" />
        <Skeleton className="h-16 w-full" />
      </div>
    );
  }
  if (error || !profile) {
    return (
      <p className="text-base-content/60 text-sm" data-test="profile-github-error">
        Could not load GitHub details{error ? `: ${error.message}` : "."}
      </p>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {profile.bio ? <p className="text-sm">{profile.bio}</p> : null}
      <div className="text-base-content/70 flex flex-wrap gap-x-4 gap-y-1 text-sm">
        <Detail icon={<Building2 className="size-4" />} value={profile.company} />
        <Detail icon={<MapPin className="size-4" />} value={profile.location} />
        <Detail icon={<Link2 className="size-4" />} value={profile.blog} />
      </div>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <Stat label="Repositories" value={profile.public_repos} />
        <Stat label="Followers" value={profile.followers} />
        <Stat label="Following" value={profile.following} />
        <Stat label="Gists" value={profile.public_gists} />
      </dl>
      <p className="text-base-content/50 text-xs">
        On GitHub since {new Date(profile.created_at).toLocaleDateString()}
      </p>
    </div>
  );
}

function Detail({ icon, value }: { icon: ReactNode; value: string | null }) {
  if (!value) return null;
  return (
    <span className="inline-flex items-center gap-1">
      {icon}
      {value}
    </span>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="bg-base-200 rounded-box flex flex-col p-3">
      <dt className="text-base-content/60 text-xs">{label}</dt>
      <dd className="text-xl font-semibold">{value}</dd>
    </div>
  );
}
