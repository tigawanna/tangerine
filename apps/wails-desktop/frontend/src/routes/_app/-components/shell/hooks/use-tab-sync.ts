/* Every location the signed-in shell shows gets a tab (or activates its tab).
   Reopening the last active tab on launch happens in routes/index.tsx. */
import { openPath } from "@/modules/desktop-shell/tabs-state";
import { updateTabs } from "@/modules/desktop-shell/tabs-store";
import { useLocation } from "@tanstack/react-router";
import { useEffect } from "react";

export function useTabSync() {
  const href = useLocation({ select: (location) => location.href });

  useEffect(() => {
    updateTabs({ change: (state) => openPath({ state, path: href }) });
  }, [href]);
}
