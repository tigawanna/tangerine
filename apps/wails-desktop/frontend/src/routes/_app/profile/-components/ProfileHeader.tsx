import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { GithubUserProfile } from "@/data-access-layer/github/profile";
import type { SessionUser } from "@/data-access-layer/auth/session";
import { initials } from "@/lib/initials";
import { Browser } from "@wailsio/runtime";
import { AtSign, Building2, Github, Link2, Mail, MapPin, type LucideIcon } from "lucide-react";

/**
 * Web-style profile header: avatar, name/handle/bio, links, and the GitHub
 * counts. Session data fills the gaps while the GitHub profile is loading (or
 * when it is offline), so the header never renders empty.
 */
export function ProfileHeader({
  profile,
  viewer,
  login,
  isViewer,
}: {
  profile: GithubUserProfile | undefined;
  viewer: SessionUser;
  login?: string;
  isViewer: boolean;
}) {
  const handle = profile?.login ?? login ?? viewer.githubUsername ?? "";
  const displayName = profile?.name ?? (isViewer ? viewer.name : null) ?? handle;
  const avatarUrl = profile?.avatar_url ?? (isViewer ? viewer.image : null);
  const email = profile?.email ?? (isViewer ? viewer.email : null);
  const githubUrl = profile?.html_url ?? (handle ? `https://github.com/${handle}` : null);
  const isOrg = profile?.type === "Organization";
  const joined = profile?.created_at ? formatJoined(profile.created_at) : null;
  const website = profile?.blog ? normalizeUrl(profile.blog) : null;

  return (
    <section
      className="border-base-300 bg-base-200/25 flex flex-col items-center gap-5 rounded-2xl border p-4 text-center sm:p-5 md:flex-row md:items-stretch md:gap-6 md:p-6 md:text-left"
      data-test="profile-header"
    >
      {avatarUrl ? (
        <img
          src={avatarUrl}
          alt=""
          className="border-base-300 size-20 shrink-0 rounded-2xl border object-cover sm:size-28 md:size-36"
          data-test="profile-avatar"
        />
      ) : (
        <div className="border-base-300 bg-base-300 text-base-content/50 flex size-20 shrink-0 items-center justify-center rounded-2xl border font-serif text-2xl sm:size-28 md:size-36 md:text-4xl">
          {initials(displayName)}
        </div>
      )}

      <div className="flex w-full min-w-0 flex-1 flex-col gap-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 space-y-1.5">
            <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">{displayName}</h1>
            <p className="text-base-content/55 flex flex-wrap items-center justify-center gap-2 text-sm sm:text-base md:justify-start">
              {handle ? <span>@{handle}</span> : null}
              {isOrg ? <Badge variant="outline">Organization</Badge> : null}
              {isViewer && viewer.role ? <Badge variant="secondary">{viewer.role}</Badge> : null}
            </p>
            {profile?.bio ? (
              <p className="text-base-content/75 mx-auto max-w-md text-sm leading-6 md:mx-0">
                {profile.bio}
              </p>
            ) : null}
            {joined ? <p className="text-base-content/45 text-sm">Joined {joined}</p> : null}
          </div>
          {githubUrl ? (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void Browser.OpenURL(githubUrl)}
              data-test="profile-open-github"
            >
              <Github className="size-4" aria-hidden />
              View on GitHub
            </Button>
          ) : null}
        </div>

        <ul className="text-base-content/70 flex flex-wrap items-center justify-center gap-x-4 gap-y-1.5 text-sm md:justify-start">
          <MetaText icon={Building2} value={profile?.company} />
          <MetaText icon={MapPin} value={profile?.location} />
          {website ? (
            <MetaButton
              icon={Link2}
              label={websiteLabel(profile?.blog ?? website)}
              title={website}
              onClick={() => void Browser.OpenURL(website)}
            />
          ) : null}
          {email ? (
            <li>
              <a
                href={`mailto:${email}`}
                className="hover:text-primary inline-flex min-w-0 items-center gap-1.5 transition-colors"
                title={email}
              >
                <Mail className="size-3.5 shrink-0 opacity-60" aria-hidden />
                <span className="truncate">{email}</span>
              </a>
            </li>
          ) : null}
          {profile?.twitter_username ? (
            <MetaButton
              icon={AtSign}
              label={profile.twitter_username}
              title={`https://x.com/${profile.twitter_username}`}
              onClick={() => void Browser.OpenURL(`https://x.com/${profile.twitter_username}`)}
            />
          ) : null}
        </ul>

        <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <Stat label="Repositories" value={profile?.public_repos} />
          <Stat label="Followers" value={profile?.followers} />
          <Stat label="Following" value={profile?.following} />
          <Stat label="Gists" value={profile?.public_gists} />
        </dl>
      </div>
    </section>
  );
}

function Stat({ label, value }: { label: string; value: number | undefined }) {
  return (
    <div className="bg-base-200 rounded-box flex flex-col p-3">
      <dt className="text-base-content/60 text-xs">{label}</dt>
      <dd className="text-xl font-semibold tabular-nums">
        {value ?? <span className="bg-base-content/10 mt-1 block h-5 w-10 animate-pulse rounded" />}
      </dd>
    </div>
  );
}

function MetaText({ icon: Icon, value }: { icon: LucideIcon; value: string | null | undefined }) {
  if (!value) return null;
  return (
    <li className="inline-flex min-w-0 items-center gap-1.5">
      <Icon className="size-3.5 shrink-0 opacity-60" aria-hidden />
      <span className="truncate">{value}</span>
    </li>
  );
}

function MetaButton({
  icon: Icon,
  label,
  title,
  onClick,
}: {
  icon: LucideIcon;
  label: string;
  title: string;
  onClick: () => void;
}) {
  return (
    <li>
      <button
        type="button"
        onClick={onClick}
        title={title}
        className="hover:text-primary inline-flex min-w-0 items-center gap-1.5 transition-colors"
      >
        <Icon className="size-3.5 shrink-0 opacity-60" aria-hidden />
        <span className="truncate">{label}</span>
      </button>
    </li>
  );
}

/** Short joined date; bad input renders nothing rather than "Invalid Date". */
function formatJoined(value: string): string | null {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return null;
  return date.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
}

/** GitHub stores websites without a scheme ("tigawanna.vip"): make them clickable. */
function normalizeUrl(value: string): string {
  const trimmed = value.trim();
  return /^[a-z][a-z0-9+.-]*:/i.test(trimmed) ? trimmed : `https://${trimmed}`;
}

/** Prefer a short host label ("tigawanna.vip") over the full URL. */
function websiteLabel(value: string): string {
  try {
    return new URL(normalizeUrl(value)).host.replace(/^www\./, "");
  } catch {
    return value;
  }
}
