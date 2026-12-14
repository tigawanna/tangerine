import { subscribeToSession } from "@/data-access-layer/auth/session";
import { subscribeToIngestProgress } from "@/data-access-layer/github/repos";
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
  defaultPreload: "intent",
  scrollRestoration: true,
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

const rootElement = document.getElementById("root");
if (!rootElement) throw new Error("#root missing from index.html");

createRoot(rootElement).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
