import { subscribeToSession } from "@/data-access-layer/auth/session";
import { migrateLegacyLocalAISwitch } from "@/data-access-layer/embeddings/settings";
import { subscribeToIngestProgress } from "@/data-access-layer/github/repos";
import { RoutePending } from "@/components/route-pending";
// Paints the saved theme, font and scale before the first render.
import "@/lib/appearance/store";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { routeTree } from "./routeTree.gen";
import "./styles.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { staleTime: 10_000, refetchOnWindowFocus: false, retry: 1 },
  },
});

const router = createRouter({
  routeTree,
  context: { queryClient },
  // Hovering a link (and, for the tab strip, an explicit preloadRoute) runs the
  // route loader early. preloadStaleTime 0 hands freshness to React Query
  // instead of the router caching preload results for 30s.
  defaultPreload: "intent",
  defaultPreloadStaleTime: 0,
  // Loaders wait on local data: show a spinner only when the wait is long
  // enough to notice, instead of flashing the page skeletons.
  defaultPendingComponent: RoutePending,
  defaultPendingMs: 200,
  defaultPendingMinMs: 300,
  scrollRestoration: true,
  // The app scrolls inside <main id="app-scroll">, not the window, so the
  // router must reset (and restore) that element too. Docs: Scroll Restoration
  // → "Scroll-to-top & Nested Scrollable Areas".
  scrollToTopSelectors: ["#app-scroll"],
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

// Go pushes session changes; re-run guards so /auth ↔ /profile follow them.
subscribeToSession(queryClient);
subscribeToIngestProgress(queryClient);
queryClient.getQueryCache().subscribe((event) => {
  if (event.type === "updated" && event.query.queryKey[0] === "auth") {
    void router.invalidate();
  }
});

// Older versions kept "Enable local AI" in localStorage, out of Go's sight.
void migrateLegacyLocalAISwitch()
  .then(() => queryClient.invalidateQueries({ queryKey: ["embeddings", "settings"] }))
  .catch(() => {});

// Dev-only element picker for handing UI bugs to an agent:
// Ctrl+Shift+E picks one element, Ctrl+Shift+L multi-selects.
// Never bundled into a production build.
if (import.meta.env.DEV) {
  void import("@tigawanna/picker/dev").then(({ installPickerHotkeys }) => installPickerHotkeys());
}

const rootElement = document.getElementById("root");
if (!rootElement) throw new Error("#root missing from index.html");

createRoot(rootElement).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
