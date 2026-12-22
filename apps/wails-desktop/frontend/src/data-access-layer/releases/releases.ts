/* The running version, the newest release, and the five before this one
   (internal/releases). A newer version installs in place through the Wails
   updater (internal/updater) when `canSelfUpdate`; an earlier one, or any
   version in a dev build, is a download. */
import * as Releases from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/releases/releasesservice";
import type {
  Release,
  VersionInfo,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/releases";
import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";

export type { Release, VersionInfo };

function withLists(info: VersionInfo): VersionInfo {
  return { ...info, previous: info.previous ?? [] };
}

/** Go caches GitHub's answer for an hour; asking again sooner is free. */
export const versionInfoQueryOptions = queryOptions({
  queryKey: ["releases", "info"],
  queryFn: async () => withLists(await Releases.Info()),
  staleTime: 30 * 60_000,
  refetchInterval: 60 * 60_000,
});

export function useRefreshVersions() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => withLists(await Releases.Refresh()),
    onSuccess: (info) => queryClient.setQueryData(versionInfoQueryOptions.queryKey, info),
  });
}

/**
 * Opens the Wails update window for the newest release (Go:
 * `ReleasesService.InstallUpdate` → `updater.Installer`). The window takes it
 * from there: download, signature check, swap and restart.
 */
export function useInstallUpdate() {
  return useMutation({ mutationFn: () => Releases.InstallUpdate() });
}

/** Saves one version's build in Downloads; resolves to the file's path. */
export function useDownloadVersion() {
  return useMutation({ mutationFn: (version: string) => Releases.DownloadVersion(version) });
}

export function revealDownload(path: string) {
  return Releases.RevealDownload(path);
}
