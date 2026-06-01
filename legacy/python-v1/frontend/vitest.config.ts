import { configDefaults, defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    globals: true,
    environment: "node",
    // Playwright usa e2e/*.spec.ts; Vitest no debe recogerlos (exclude sustituye defaults).
    exclude: [...configDefaults.exclude, "**/e2e/**"],
    coverage: {
      provider: "v8",
      reporter: ["text", "html"],
      // Unitarios Vitest se centran en `src/lib`; la UI de topology se valida con E2E.
      include: ["src/lib/**/*.{ts,tsx}"],
      exclude: ["**/*.test.ts", "**/e2e/**"],
    },
  },
});

