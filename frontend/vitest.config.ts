import { configDefaults, defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    globals: true,
    environment: "node",
    // Playwright usa e2e/*.spec.ts; Vitest no debe recogerlos (exclude sustituye defaults).
    exclude: [...configDefaults.exclude, "**/e2e/**"],
  },
});

