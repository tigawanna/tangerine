import { ensureSession, Status } from "@/data-access-layer/auth/session";
import { createFileRoute, redirect } from "@tanstack/react-router";
import { SignInScreen } from "./-components/SignInScreen";

export const Route = createFileRoute("/auth/")({
  beforeLoad: async ({ context }) => {
    const session = await ensureSession(context.queryClient);
    if (session.status === Status.StatusAuthenticated) {
      throw redirect({ to: "/profile" });
    }
  },
  component: SignInScreen,
});
