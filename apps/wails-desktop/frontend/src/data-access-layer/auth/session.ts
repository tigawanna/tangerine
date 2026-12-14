import { AuthChanged } from "@bindings/events";
import {
  Service as AuthService,
  type SessionInfo,
  Status,
} from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/auth";
import { type QueryClient, queryOptions, useMutation, useQuery } from "@tanstack/react-query";
import { Events } from "@wailsio/runtime";

export { Status, type SessionInfo };
export type { User as SessionUser } from "@bindings/github.com/tigawanna/tangerine/apps/wails-desktop/internal/auth";

/**
 * Desktop session, owned by the Go auth service (keychain + apps/api).
 * The WebView has no cookies for auth: always read it through here.
 */
export const sessionQueryOptions = queryOptions({
  queryKey: ["auth", "session"],
  queryFn: () => AuthService.Session(),
  staleTime: Infinity,
});

/**
 * Keeps the session query in step with Go's `auth:changed` event
 * (sign-in via loopback, sign-out, restore on startup).
 *
 * @returns unsubscribe
 */
export function subscribeToSession(queryClient: QueryClient): () => void {
  return Events.On(AuthChanged, (event: { data: SessionInfo }) => {
    queryClient.setQueryData(sessionQueryOptions.queryKey, event.data);
  });
}

/**
 * Resolves the session for route guards. Waits out the startup `loading`
 * state (Go is still validating the stored session against apps/api).
 */
export async function ensureSession(queryClient: QueryClient): Promise<SessionInfo> {
  const session = await queryClient.ensureQueryData(sessionQueryOptions);
  if (session.status !== Status.StatusLoading) return session;
  const refreshed = await AuthService.Refresh();
  queryClient.setQueryData(sessionQueryOptions.queryKey, refreshed);
  return refreshed;
}

/** Live session for components. */
export function useSession() {
  return useQuery(sessionQueryOptions);
}

/** Sign-in / sign-out actions; state changes arrive through `auth:changed`. */
export function useAuthActions() {
  const startSignIn = useMutation({ mutationFn: () => AuthService.StartSignIn() });
  const cancelSignIn = useMutation({ mutationFn: () => AuthService.CancelSignIn() });
  const pasteToken = useMutation({
    mutationFn: (token: string) => AuthService.SignInWithToken(token.trim()),
  });
  const signOut = useMutation({ mutationFn: () => AuthService.SignOut() });
  return { startSignIn, cancelSignIn, pasteToken, signOut } as const;
}
