import { getRequestListener } from "@hono/node-server";
import { app } from "./app";

/** Vercel Node entry — wraps the Hono app for the Node.js launcher. */
export default getRequestListener(app.fetch);
