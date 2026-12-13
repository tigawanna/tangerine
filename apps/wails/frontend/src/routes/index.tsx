import { ensureSession, Status } from "@/data-access-layer/auth/session";
import { activeTab } from "@/modules/desktop-shell/tabs-state";
import { getTabsState } from "@/modules/desktop-shell/tabs-store";
import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute("/")({
  beforeLoad: async ({ context }) => {
    const session = await ensureSession(context.queryClient);
    if (session.status !== Status.StatusAuthenticated) {
      throw redirect({ to: "/auth" });
    }
    // Launch opens "/": reopen the tab that was active last time.
    const previous = activeTab({ state: getTabsState() });
    if (previous) throw redirect({ href: previous.path });
    throw redirect({ to: "/profile" });
  },
});
