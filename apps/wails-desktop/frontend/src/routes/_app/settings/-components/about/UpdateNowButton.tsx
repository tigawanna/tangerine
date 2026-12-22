/* "Update now": hands the newest release to the in-place updater, whose own
   window shows the download, checks the signature and restarts Tangerine. */
import { Button } from "@/components/ui/button";
import { useInstallUpdate } from "@/data-access-layer/releases/releases";
import { ArrowUpCircle } from "lucide-react";

export function UpdateNowButton({ version }: { version: string }) {
  const install = useInstallUpdate();
  return (
    <div className="flex flex-col gap-1">
      <Button
        size="sm"
        disabled={install.isPending}
        onClick={() => install.mutate()}
        data-test="desktop-update-now"
      >
        <ArrowUpCircle className="size-3.5" aria-hidden />
        Update to {version}
      </Button>
      {install.error ? (
        <p className="text-xs text-warning">Could not start the update: {String(install.error)}</p>
      ) : null}
    </div>
  );
}
