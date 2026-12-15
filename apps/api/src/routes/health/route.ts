import { Hono } from "hono";

/** Public liveness probe. No session, no database. */
export const healthRoute = new Hono().get("/", (c) =>
  c.json({ status: "ok", service: "agentic-json-resume-api" }),
);
