import { test as setup, expect } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { dirname } from "node:path";

const authFile = "playwright/.auth/user.json";

setup("authenticate", async ({ page }) => {
  mkdirSync(dirname(authFile), { recursive: true });

  const user = process.env.E2E_ADMIN_USER ?? "root";
  const password = process.env.E2E_ADMIN_PASSWORD ?? "root";

  // Wait for backend to be healthy
  await page.goto("/api/v1/health");
  await expect(page.locator("text=OK")).toBeVisible({ timeout: 30_000 }); // Wait for "OK" response
  // Now proceed with login
  await page.goto("/login");
  await page.getByLabel("Username").fill(user);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page).toHaveURL(/\/$/);
    await expect(page.locator("h1[data-sofia-brand-name]")).toBeVisible({ timeout: 30_000 });

  await page.context().storageState({ path: authFile });
});
