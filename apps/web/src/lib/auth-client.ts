import { ELECTRON_PROTOCOL_SCHEME } from "@repo/auth";
import { authClientErrorMessage } from "@repo/auth/react";
import { electronProxyClient } from "@better-auth/electron/proxy";
import { createAuthClient } from "better-auth/react";
import { inferAdditionalFields } from "better-auth/client/plugins";
import { clientEnv } from "@/lib/envs/client-env";

/**
 * Browser Better Auth client via same-origin `/api/auth` (proxied to apps/api).
 * Cookies stay first-party on the web origin — required on split `*.vercel.app` hosts.
 */
export const authClient = createAuthClient({
  baseURL: clientEnv.VITE_APP_URL,
  basePath: "/api/auth",
  fetchOptions: {
    credentials: "include",
  },
  plugins: [
    // The client cannot see the API's server config, so declare the user
    // fields get-session returns. Keep in step with apps/api/src/lib/auth.ts.
    inferAdditionalFields({
      user: {
        githubUsername: { type: "string", required: false },
        role: { type: "string", required: false },
      },
    }),
    electronProxyClient({
      protocol: {
        scheme: ELECTRON_PROTOCOL_SCHEME,
      },
    }),
  ],
});

export { authClientErrorMessage };

/**
 * Session shape as this client infers it: the base Better Auth user plus the
 * additional fields declared in the `inferAdditionalFields` plugin above.
 */
export type BetterAuthSession = typeof authClient.$Infer.Session;
