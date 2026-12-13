import "dotenv/config";
import { defineConfig } from "drizzle-kit";
import { isTursoRemote } from "./src/db/turso";

const url = process.env.DATABASE_URL!;
const authToken = process.env.DATABASE_AUTH_TOKEN || undefined;

const config = {
  out: "./src/db/migrations",
  schema: "./src/db/schema/*",
};

export default defineConfig(
  isTursoRemote(url)
    ? {
        ...config,
        dialect: "turso",
        dbCredentials: { url, authToken: authToken! },
      }
    : {
        ...config,
        dialect: "sqlite",
        // Local `file:` URLs carry the `file:` scheme; drizzle-kit wants a path.
        dbCredentials: { url: url.replace(/^file:/, "") },
      },
);
