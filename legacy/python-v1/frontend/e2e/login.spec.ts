import { test, expect } from "@playwright/test";

const user = process.env.E2E_ADMIN_USER ?? "root";
const password = process.env.E2E_ADMIN_PASSWORD ?? "root";

test.describe("login page", () => {
  test("shows login form on /login", async ({ page }) => {
    await page.goto("/login");
    // Título: "Login | <marca>" (marca viene de app-settings / branding, p. ej. MySofie)
    await expect(page).toHaveTitle(/Login \| .+/);
    await expect(page.getByRole("heading", { name: "Login", level: 1 })).toBeVisible();
    await expect(page.getByLabel("Username")).toBeVisible();
    await expect(page.getByLabel("Password")).toBeVisible();
    await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  });

  test("wrong password shows error", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Username").fill(user);
    await page.getByLabel("Password").fill("__wrong_password__");
    await page.getByRole("button", { name: "Sign in" }).click();

    const alert = page.locator("#error");
    await expect(alert).toBeVisible();
    await expect(alert).toContainText(/Invalid credentials/i);
    await expect(page).toHaveURL(/\/login/);
  });

  test("valid credentials redirect to Home", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Username").fill(user);
    await page.getByLabel("Password").fill(password);
    await page.getByRole("button", { name: "Sign in" }).click();

    await expect(page).toHaveURL(/\/$/);
    await expect(page.locator("h1[data-sofia-brand-name]")).toBeVisible({ timeout: 15_000 });
  });

  test("reason=not_admin query shows message", async ({ page }) => {
    await page.goto("/login?reason=not_admin");
    const alert = page.locator("#error");
    await expect(alert).toBeVisible();
    await expect(alert).toContainText(/admin privileges/i);
  });
});
