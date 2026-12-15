import type { QueryClient } from "@tanstack/react-query";
import { createRootRouteWithContext, Outlet } from "@tanstack/react-router";

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: () => (
    // Flex column so a route pending/error fallback with `flex-1` fills the
    // window and centers, even before the signed-in shell exists.
    <div className="bg-base-100 text-base-content flex min-h-screen w-full flex-col">
      <Outlet />
    </div>
  ),
});
