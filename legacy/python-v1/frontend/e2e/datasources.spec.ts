import { test, expect } from "@playwright/test";

test.describe("datasources page", () => {
  test("shows heading and can open new datasource modal", async ({ page }) => {
    await page.goto("/datasources");
    await expect(page.getByRole("heading", { name: "Datasources", level: 1 })).toBeVisible({
      timeout: 15_000,
    });
    await page.getByRole("button", { name: "New datasource" }).click();
    await expect(page.getByRole("heading", { name: "New datasource" })).toBeVisible();
    await expect(page.getByLabel(/Config \(JSON\)/)).toBeVisible();
  });
});
