import { test, expect } from "@playwright/test";

test.describe("Agents CRUD", () => {
  test("create agent linked to LLM, upload avatar, delete", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    const llmName = `e2e-llm-${suffix}`;
    const indicator = `e2e-agent-${suffix}`;

    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible({ timeout: 30_000 });
    await page.getByRole("button", { name: "New LLM" }).click();
    await page.locator("#name").fill(llmName);
    await page.locator("#provider").selectOption("openai");
    await page.locator("#model_name").fill("gpt-4o-mini");
    await page.locator("#api_key").fill("sk-e2e-placeholder");
    await page.locator("#form").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 25_000 });

    await page.goto("/agents");
    await expect(page.getByRole("heading", { name: "Agents", level: 1 })).toBeVisible({ timeout: 30_000 });
    await page.getByRole("button", { name: "New agent" }).click();
    await page.locator("#agents-indicator").fill(indicator);
    await page.locator("#agents-description").fill("E2E agent");
    await page.locator("#agents-type").selectOption("agent");
    const llmOpt = page.locator("#agents-llm-id option").filter({ hasText: llmName }).first();
    const llmVal = await llmOpt.getAttribute("value");
    if (!llmVal) throw new Error("LLM option missing after create");
    await page.locator("#agents-llm-id").selectOption(llmVal);
    await page.locator("#agents-prompt").fill("You are an e2e test assistant.");
    const png1 = Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
      "base64",
    );
    await page.locator("#agents-avatar-file").setInputFiles({
      name: "one.png",
      mimeType: "image/png",
      buffer: png1,
    });
    await page.locator("#agents-form").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#agents-modal")).toBeHidden({ timeout: 25_000 });

    const row = page.locator("#agents-tbody tr").filter({ hasText: indicator });
    await expect(row).toBeVisible();
    await expect(row.locator("img")).toBeVisible();

    await row.getByRole("button", { name: "Delete" }).click();
    await expect(page.locator("#agents-delete-modal")).toBeVisible();
    await page.locator("#agents-delete-confirm").click();
    await expect(page.locator("#agents-delete-modal")).toBeHidden({ timeout: 15_000 });
    await expect(row).toHaveCount(0);

    await page.goto("/llms");
    const llmRow = page.locator("#tbody tr").filter({ hasText: llmName });
    await llmRow.getByRole("button", { name: "Delete" }).click();
    await page.locator("#btn-delete-confirm").click();
    await expect(llmRow).toHaveCount(0);
  });
});
