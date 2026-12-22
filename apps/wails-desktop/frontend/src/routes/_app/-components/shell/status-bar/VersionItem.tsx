/* The version at the right end of the status bar, always shown. When a newer
   release is out it reads "v0.1.2 → v0.1.3" in the accent colour; a click
   opens a small menu with the details, "Update now" when this build can
   update itself, and a link to Settings → About. */
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { versionInfoQueryOptions } from "@/data-access-layer/releases/releases";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowUpCircle } from "lucide-react";
import { UpdateNowButton } from "../../../settings/-components/about/UpdateNowButton";

export function VersionItem({ itemClass }: { itemClass: string }) {
  const { data: info } = useQuery(versionInfoQueryOptions);
  if (!info) return null;
  const label = info.devBuild ? "dev build" : `v${info.current}`;
  const update = info.updateAvailable ? info.latest : undefined;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className={update ? `${itemClass} text-primary` : itemClass}
          title={update ? `Version ${update.version} is available` : "Version"}
          data-test="status-bar-version"
        >
          {update ? <ArrowUpCircle className="size-3" aria-hidden /> : null}
          <span>{update ? `${label} → v${update.version}` : label}</span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="top" align="end" className="flex w-72 flex-col gap-2 p-3 text-sm">
        <span className="font-medium">
          {info.devBuild ? "Development build" : `Version ${info.current}`}
        </span>
        <span className="text-xs text-base-content/60">
          {update ? `Version ${update.version} is available.` : "No newer release."}
        </span>
        {update && info.canSelfUpdate ? <UpdateNowButton version={update.version} /> : null}
        <Link
          to="/settings"
          hash="about"
          className="text-xs text-base-content/60 hover:text-base-content"
        >
          Versions and updates
        </Link>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
