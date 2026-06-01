import { defineConfig } from "astro/config";
import react from "@astrojs/react";
import path from "path";
import { fileURLToPath } from "url";

import tailwindcss from "@tailwindcss/vite";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

export default defineConfig({
  integrations: [react()],
  output: "static",
  build: {
    assets: "_astro",
  },
  prefetch: {
    defaultStrategy: "viewport",
  },
  // base: '/' por defecto - correcto cuando FastAPI sirve desde /
  vite: {
    resolve: {
      alias: {
        "@": path.resolve(__dirname, "src"),
        "@components": path.resolve(__dirname, "src/components"),
        "@layouts": path.resolve(__dirname, "src/layouts"),
        "@lib": path.resolve(__dirname, "src/lib"),
        "@pages": path.resolve(__dirname, "src/pages"),
        "@styles": path.resolve(__dirname, "src/styles"),
      },
    },
    server: {
      host: true,
      proxy: {
        "/api/v1": {
          target: process.env.API_PROXY_TARGET || "http://localhost:8000",
          changeOrigin: true,
        },
        "/openapi.json": {
          target: process.env.API_PROXY_TARGET || "http://localhost:8000",
          changeOrigin: true,
        },
        "/raw": {
          target: process.env.API_PROXY_TARGET || "http://localhost:8000",
          changeOrigin: true,
        },
      },
    },

    plugins: [tailwindcss()],
  },
});