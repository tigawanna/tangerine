import babel from "@rolldown/plugin-babel";
import { devtools } from "@tanstack/devtools-vite";
import { tanstackStart } from "@tanstack/react-start/plugin/vite";
import viteReact from "@vitejs/plugin-react";
import { nitro } from "nitro/vite";
import { fileURLToPath, URL } from "url";
import { defineConfig } from "vite-plus";

import tailwindcss from "@tailwindcss/vite";
import evlog from "evlog/vite";

const config = defineConfig({
  test: {
    // Vitest v4 compatibility: preserve mock call history.
    // Remove after tests no longer rely on calls from setup or earlier tests.
    // https://viteplus.dev/guide/vitest-v5#remove-unneeded-compatibility-settings
    // https://vitest.dev/guide/migration/#clearmocks-is-enabled-by-default
    clearMocks: false,
  },
  root: fileURLToPath(new URL(".", import.meta.url)),
  server: {
    host: true,
  },
  resolve: {
    dedupe: [
      "react",
      "react-dom",
      "@tanstack/react-query",
      "@tanstack/react-router",
      "react-relay",
      "relay-runtime",
    ],
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      "@api": fileURLToPath(new URL("../api/src", import.meta.url)),
    },
  },
  plugins: [
    devtools(),
    evlog({ service: "tangerine-desktop", sourceLocation: "dev" }),
    tanstackStart({
      router: {
        routeToken: "layout",
        routeFileIgnorePattern: "__generated__/*",
      },
      prerender: {
        enabled: true,
        autoStaticPathsDiscovery: false,
        crawlLinks: false,
        concurrency: 4,
        retryCount: 2,
        retryDelay: 1000,
        failOnError: true,
      },
      pages: [{ path: "/" }],
    }),
    nitro(),
    tailwindcss(),
    viteReact(),
    babel({ plugins: ["relay"] }),
  ],
});

export default config;
