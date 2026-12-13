import { createClient } from "@libsql/client";
import { mkdirSync } from "node:fs";
import path from "node:path";
import { drizzle } from "drizzle-orm/libsql";
import * as schema from "./schema/index";

/** libSQL creates the database file but not its parent directory. */
function ensureLocalDbDir(url: string) {
  if (!url.startsWith("file:")) return;

  const filePath = url.slice("file:".length);
  if (!filePath || filePath === ":memory:") return;

  // Relative `file:` paths resolve against process.cwd(), same as libSQL.
  mkdirSync(path.dirname(path.resolve(filePath)), { recursive: true });
}

/**
 * Local `file:` SQLite via the Node libSQL driver (native bindings OK off-Vercel).
 */
export function createLocalDb(url: string, authToken?: string) {
  ensureLocalDbDir(url);

  const client = createClient({
    url,
    authToken,
  });

  return drizzle(client, { schema });
}
