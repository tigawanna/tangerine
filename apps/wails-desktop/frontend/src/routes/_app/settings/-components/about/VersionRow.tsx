/* One release: its date and size, then Download → Show in folder. */
import { Button } from "@/components/ui/button";
import {
  revealDownload,
  useDownloadVersion,
  type Release,
} from "@/data-access-layer/releases/releases";
import { Browser } from "@wailsio/runtime";
import { Download, FolderOpen } from "lucide-react";
import { formatBytes } from "../../../embeddings/-components/models/format-bytes";

export function VersionRow({ release }: { release: Release }) {
  const download = useDownloadVersion();
  const path = download.data;
  const published = new Date(release.publishedAt).toLocaleDateString();
  return (
    <li
      className="flex flex-col gap-1 px-3 py-2 text-sm"
      data-test={`desktop-version-${release.version}`}
    >
      <div className="flex items-center gap-3">
        <button
          type="button"
          className="min-w-0 flex-1 truncate text-left hover:underline"
          onClick={() => void Browser.OpenURL(release.pageUrl)}
          title="Open the release notes"
        >
          <span className="font-medium tabular-nums">{release.version}</span>
          <span className="ml-2 text-xs text-muted-foreground">
            {published}
            {release.assetSize > 0 ? ` · ${formatBytes(release.assetSize)}` : ""}
          </span>
        </button>
        {path ? (
          <Button variant="ghost" size="sm" onClick={() => void revealDownload(path)}>
            <FolderOpen className="size-3.5" aria-hidden />
            Show in folder
          </Button>
        ) : (
          <Button
            variant="outline"
            size="sm"
            disabled={download.isPending || !release.assetName}
            title={release.assetName ? undefined : "No build for this computer in that release"}
            onClick={() => download.mutate(release.version)}
          >
            <Download
              className={download.isPending ? "size-3.5 animate-pulse" : "size-3.5"}
              aria-hidden
            />
            {download.isPending ? "Downloading…" : "Download"}
          </Button>
        )}
      </div>
      {download.error ? (
        <p className="text-xs text-warning">Could not download: {String(download.error)}</p>
      ) : null}
      {path ? (
        <p className="text-xs text-muted-foreground">Saved. Quit Tangerine, then run the file.</p>
      ) : null}
    </li>
  );
}
