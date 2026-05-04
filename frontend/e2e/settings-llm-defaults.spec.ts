import { test, expect } from "@playwright/test";

test.describe("Settings — LLM provider defaults", () => {
  test("accordion loads nested providers and save succeeds", async ({ page }) => {
    await page.goto("/settings");
    await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();

    const acc = page.locator("#settings-llm-provider-defaults-accordion");
    await acc.locator("summary").click();

    const root = page.locator("#llm-provider-defaults-root");
    await expect(root).toBeVisible({ timeout: 5_000 });
    await expect(root.getByText("Loading…")).toBeHidden({ timeout: 30_000 });

    const err = page.locator("#llm-provider-defaults-error");
    await expect(err).toBeHidden();

    await expect(root.locator("details[data-provider-key]")).toHaveCount(9, { timeout: 15_000 });

    const openaiBlock = root.locator('details[data-provider-key="openai"]');
    await expect(openaiBlock).toBeVisible();
    await openaiBlock.locator("summary").click();
    const baseInput = openaiBlock.locator('input[data-lpd-field="base_url"]');
    await expect(baseInput).toBeVisible({ timeout: 10_000 });
    await baseInput.fill("https://api.example-e2e.invalid/v1");

    await page.locator("#llm-provider-defaults-save").click();
    const status = page.locator("#llm-provider-defaults-save-status");
    await expect(status).toContainText(/saved/i, { timeout: 15_000 });

    const verify = await page.request.get("/api/v1/app-settings");
    expect(verify.ok()).toBeTruthy();
    const body = (await verify.json()) as { llm_provider_defaults?: Record<string, { base_url?: string }> };
    expect(body.llm_provider_defaults?.openai?.base_url).toBe("https://api.example-e2e.invalid/v1");
  });
});
