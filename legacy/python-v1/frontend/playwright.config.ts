import { defineConfig, devices } from "@playwright/test";

const baseURL = process.env.E2E_BASE_URL ?? "http://127.0.0.1:4321";

export default defineConfig({
  testDir: "./e2e",
  /** Evita `test-results/` si quedó creado por root (Docker); debe ser escribible por el usuario local. */
  outputDir: process.env.PLAYWRIGHT_OUTPUT_DIR || "playwright-results",
  // Un solo worker: varios .spec en paralelo saturan el rate limit del backend (100/min por usuario).
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: 1,
  reporter: process.env.GITHUB_ACTIONS ? "github" : "list",
  use: {
    baseURL,
    trace: "on-first-retry",
  },
  projects: [
    { name: "setup", testMatch: /auth\.setup\.ts/ },
    {
      name: "chromium",
      use: {
        ...devices["Desktop Chrome"],
        storageState: "playwright/.auth/user.json",
      },
      dependencies: ["setup"],
      testMatch: /.*\.spec\.ts/,
      testIgnore: /login\.spec\.ts/,
    },
    // Tras la suite autenticada (muchas peticiones /api como admin) para no mezclar con el mismo bucket de rate limit
    {
      name: "chromium-login",
      use: { ...devices["Desktop Chrome"] },
      testMatch: /login\.spec\.ts/,
      dependencies: ["chromium"],
    },
  ],
});
