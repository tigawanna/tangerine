import babel from "@rolldown/plugin-babel";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";
import { fileURLToPath, URL } from "url";
import { defineConfig } from "vite-plus";

export default defineConfig({
  resolve: {
    alias: {
      "@bindings": fileURLToPath(new URL("./bindings", import.meta.url)),
      // Shared product copy (packages/site-constants), read straight from
      // source so the desktop needs no workspace dependency for plain data.
      "@repo/site-constants": fileURLToPath(
        new URL("../../../packages/site-constants/src", import.meta.url),
      ),
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true, routeToken: "layout" }),
    tailwindcss(),
    react(),
    babel({ presets: [reactCompilerPreset()] }),
    wails("./bindings"),
  ],
  server: {
    host: "127.0.0.1",
    // Keep in step with VITE_PORT in apps/wails-desktop/Taskfile.yml.
    port: Number(process.env.WAILS_VITE_PORT) || 3074,
    strictPort: true,
    allowedHosts: ["wails.localhost"],
  },
});
