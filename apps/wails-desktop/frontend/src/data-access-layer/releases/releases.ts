/* The running version, the newest release, and the five before this one
   (internal/releases). Tangerine has no in-place updater, so both a newer and
   an earlier version are downloads. */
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

/** Saves one version's build in Downloads; resolves to the file's path. */
export function useDownloadVersion() {
  return useMutation({ mutationFn: (version: string) => Releases.DownloadVersion(version) });
}

export function revealDownload(path: string) {
  return Releases.RevealDownload(path);
}
