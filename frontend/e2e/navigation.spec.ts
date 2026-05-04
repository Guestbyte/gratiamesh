import { test, expect } from "@playwright/test";
import type { Locator } from "@playwright/test";

/**
 * Los enlaces viven dentro de <details>; hay que abrir el desplegable antes del click
 * (Playwright exige elemento visible; con details cerrado el enlace no lo es).
 */
async function clickDropdownLink(nav: Locator, sectionLabel: string, linkName: string) {
  await nav.locator("summary.nav-dropdown-trigger", { hasText: sectionLabel }).click();
  await nav.getByRole("link", { name: linkName }).click();
}

test.describe("main nav", () => {
  test("Home → Subscriptions → LLMs → Agents → Datasources → Settings → Chat → Knowledge → Home", async ({
    page,
  }) => {
    test.setTimeout(90_000);
    await page.goto("/");
    await expect(page.locator("h1[data-sofia-brand-name]")).toBeVisible({ timeout: 15_000 });

    const nav = page.getByRole("navigation", { name: "Main" });

    await clickDropdownLink(nav, "Data", "Subscriptions");
    await expect(page).toHaveURL(/\/subscriptions\/?$/);
    await expect(page.getByRole("heading", { name: "Subscriptions", level: 1 })).toBeVisible();

    await clickDropdownLink(nav, "AI", "LLMs");
    await expect(page).toHaveURL(/\/llms\/?$/);
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();

    await clickDropdownLink(nav, "AI", "Agents");
    await expect(page).toHaveURL(/\/agents\/?$/);
    await expect(page.getByRole("heading", { name: "Agents", level: 1 })).toBeVisible();

    await clickDropdownLink(nav, "Data", "Datasources");
    await expect(page).toHaveURL(/\/datasources\/?$/);
    await expect(page.getByRole("heading", { name: "Datasources", level: 1 })).toBeVisible();

    await clickDropdownLink(nav, "Admin & platform", "Settings");
    await expect(page).toHaveURL(/\/settings\/?$/);
    await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();

    await nav.getByRole("link", { name: "Chat" }).click();
    await expect(page).toHaveURL(/\/chat\/?$/);
    await expect(page.getByRole("heading", { name: "Chat", level: 1 })).toBeVisible();

    await clickDropdownLink(nav, "Data", "Knowledge");
    await expect(page).toHaveURL(/\/knowledge\/?$/);
    await expect(page.getByRole("heading", { name: "Knowledge", level: 1 })).toBeVisible();

    await nav.getByRole("link", { name: "Home" }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.locator("h1[data-sofia-brand-name]")).toBeVisible({ timeout: 15_000 });
  });
});
