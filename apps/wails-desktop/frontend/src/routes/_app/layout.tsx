import { ensureSession, Status } from "@/data-access-layer/auth/session";
import { createFileRoute, redirect } from "@tanstack/react-router";
import { AppShell } from "./-components/AppShell";

/** Signed-in area: guarded by the Go session, not WebView cookies. */
export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context }) => {
    const session = await ensureSession(context.queryClient);
    if (session.status !== Status.StatusAuthenticated || !session.user) {
      throw redirect({ to: "/auth" });
    }
    return { user: session.user };
  },
  component: AppShell,
});
