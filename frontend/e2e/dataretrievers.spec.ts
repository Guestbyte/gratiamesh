import { test, expect } from "@playwright/test";

test.describe("data retrievers page", () => {
  test("shows heading and can open new data retriever modal", async ({ page }) => {
    await page.goto("/data-retrievers");
    await expect(page.getByRole("heading", { name: "Data Retrievers", level: 1 })).toBeVisible({
      timeout: 15_000,
    });
    await page.getByRole("button", { name: "New data retriever" }).click();
    await expect(page.getByRole("heading", { name: "New data retriever" })).toBeVisible();
    await expect(page.getByLabel(/Datasource/)).toBeVisible();
    await expect(page.getByLabel(/Knowledge/)).toBeVisible();
  });

  test("creates and deletes a data retriever", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;

    // Need at least one datasource and knowledge to create a retriever
    await page.goto("/datasources");
    await expect(page.getByRole("heading", { name: "Datasources", level: 1 })).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "New datasource" }).click();
    await page.locator("#ds-name").fill(`e2e-ds-${suffix}`);
    // keep sql type default
    await page.locator('#ds-modal button[type="submit"]').click();
    await expect(page.locator("#ds-modal")).toBeHidden({ timeout: 15_000 });
    const dsRow = page.locator(`tr[data-ds-id]:has-text("e2e-ds-${suffix}")`);
    await expect(dsRow).toBeVisible({ timeout: 15_000 });
    const dsId = await dsRow.getAttribute("data-ds-id");

    // Need embedding LLM for knowledge
    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "New LLM" }).click();
    await page.locator("#name").fill(`e2e-embed-${suffix}`);
    await page.locator("#provider").selectOption("openai");
    await page.locator("#model_name").fill("text-embedding-3-small");
    await page.locator("#api_key").fill("sk-test");
    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });
    const llmRow = page.locator(`tr[data-llm-id]:has-text("e2e-embed-${suffix}")`);
    await expect(llmRow).toBeVisible({ timeout: 15_000 });

    // Create knowledge
    await page.goto("/knowledge");
    await expect(page.getByRole("heading", { name: "Knowledge", level: 1 })).toBeVisible({ timeout: 15_000 });
    await page.locator("#btn-new").click();
    await page.locator("#f-name").fill(`e2e-knowledge-${suffix}`);
    const embedOption = page.locator("#f-embed option").filter({ hasText: `e2e-embed-${suffix}` }).first();
    const embedValue = await embedOption.getAttribute("value");
    if (!embedValue) throw new Error("Embedding option not found");
    await page.locator("#f-embed").selectOption(embedValue);
    await page.locator('#modal button[type="submit"]').click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });
    const kbRow = page.locator(`tr[data-knowledge-id]:has-text("e2e-knowledge-${suffix}")`);
    await expect(kbRow).toBeVisible({ timeout: 15_000 });
    const kbId = await kbRow.getAttribute("data-knowledge-id");

    // Finally create data retriever
    await page.goto("/data-retrievers");
    await expect(page.getByRole("heading", { name: "Data Retrievers", level: 1 })).toBeVisible({ timeout: 15_000 });
    await page.getByRole("button", { name: "New data retriever" }).click();
    await page.locator("#dr-name").fill(`e2e-dr-${suffix}`);
    await page.locator("#dr-datasource").selectOption(String(dsId));
    await page.locator("#dr-knowledge").selectOption(String(kbId));
    await page.locator("#dr-sql-query").fill("SELECT 1");
    await page.locator('#dr-modal button[type="submit"]').click();
    await expect(page.locator("#dr-modal")).toBeHidden({ timeout: 15_000 });

    const drRow = page.locator(`tr[data-dr-id]:has-text("e2e-dr-${suffix}")`);
    await expect(drRow).toBeVisible({ timeout: 15_000 });

    // Delete
    await drRow.getByRole("button", { name: "Delete" }).click();
    await expect(page.locator("#dr-delete-modal")).toBeVisible();
    await page.locator("#dr-delete-confirm").click();
    await expect(page.locator("#dr-delete-modal")).toBeHidden({ timeout: 15_000 });
    await expect(drRow).toHaveCount(0);

    // Cleanup
    await page.goto("/knowledge");
    await expect(page.getByRole("heading", { name: "Knowledge", level: 1 })).toBeVisible({ timeout: 15_000 });
    const kbRow2 = page.locator(`tr[data-knowledge-id]:has-text("e2e-knowledge-${suffix}")`);
    if (await kbRow2.isVisible().catch(() => false)) {
      await kbRow2.getByRole("button", { name: "Delete" }).click();
      await page.locator("#btn-delete-confirm").click();
      await expect(kbRow2).toHaveCount(0, { timeout: 15_000 });
    }

    await page.goto("/llms");
    const llmRow2 = page.locator(`tr[data-llm-id]:has-text("e2e-embed-${suffix}")`);
    if (await llmRow2.isVisible().catch(() => false)) {
      await llmRow2.getByRole("button", { name: "Delete" }).click();
      await page.locator("#btn-delete-confirm").click();
      await expect(llmRow2).toHaveCount(0, { timeout: 15_000 });
    }

    await page.goto("/datasources");
    const dsRow2 = page.locator(`tr[data-ds-id]:has-text("e2e-ds-${suffix}")`);
    if (await dsRow2.isVisible().catch(() => false)) {
      await dsRow2.getByRole("button", { name: "Delete" }).click();
      await page.locator("#ds-delete-confirm").click();
      await expect(dsRow2).toHaveCount(0, { timeout: 15_000 });
    }
  });
});
