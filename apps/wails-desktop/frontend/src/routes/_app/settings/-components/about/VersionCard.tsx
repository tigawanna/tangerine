/* Settings → About: the version running, the newest release, and the five
   before this one. A newer release installs in place (UpdateNowButton) when
   the build can update itself; an earlier one is saved in the Downloads
   folder for the user to install. */
import { Button } from "@/components/ui/button";
import { useRefreshVersions, versionInfoQueryOptions } from "@/data-access-layer/releases/releases";
import { useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { formatRepoRelativeDate } from "../../../-components/repo-format";
import { SettingsCard } from "../SettingsCard";
import { UpdateNowButton } from "./UpdateNowButton";
import { VersionRow } from "./VersionRow";

export function VersionCard() {
  const { data: info } = useQuery(versionInfoQueryOptions);
  const refresh = useRefreshVersions();
  const current = info?.devBuild ? "a development build" : `version ${info?.current ?? "…"}`;
  const latest = info?.updateAvailable ? info.latest : undefined;
  return (
    <SettingsCard id="about" title="Version" description={`You are running ${current}.`}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-muted-foreground">
          {info?.checkedAt
            ? `Checked GitHub ${formatRepoRelativeDate(new Date(info.checkedAt).toISOString())}.`
            : "Not checked yet."}
          {info?.error ? ` Last check failed: ${info.error}` : ""}
        </p>
        <Button
          variant="outline"
          size="sm"
          disabled={refresh.isPending}
          onClick={() => refresh.mutate()}
          data-test="desktop-check-updates"
        >
          <RefreshCw
            className={refresh.isPending ? "size-3.5 animate-spin" : "size-3.5"}
            aria-hidden
          />
          Check for updates
        </Button>
      </div>
      {latest ? (
        <div className="flex flex-col gap-2" data-test="desktop-update-banner">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-medium text-primary">New version</h3>
            {info?.canSelfUpdate ? <UpdateNowButton version={latest.version} /> : null}
          </div>
          <ul className="rounded-lg border border-primary/40 bg-primary/5">
            <VersionRow release={latest} />
          </ul>
        </div>
      ) : null}
      {info && !latest && !info.devBuild && info.latest ? (
        <p className="text-sm text-muted-foreground">Up to date.</p>
      ) : null}
      <div className="flex flex-col gap-2">
        <h3 className="text-sm font-medium">Earlier versions</h3>
        {info && (info.previous ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">No earlier releases to go back to.</p>
        ) : null}
        <ul className="flex flex-col divide-y divide-base-content/5 rounded-lg border border-base-content/10">
          {(info?.previous ?? []).map((release) => (
            <VersionRow key={release.version} release={release} />
          ))}
        </ul>
        <p className="text-xs text-muted-foreground">
          A download lands in your Downloads folder. Quit Tangerine before you run it; on Windows
          and macOS you may need to remove this version first. Your data stays where it is, but an
          older version may not understand changes a newer one made.
        </p>
      </div>
    </SettingsCard>
  );
}
