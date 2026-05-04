import { test, expect } from "@playwright/test";
import { GEMINI_EMBEDDING_LLM } from "./llm-configs";

async function createEmbeddingLLM(page, llmConfig, suffix = "") {
  const name = `${llmConfig.name}-${suffix}`;
  await page.getByRole("button", { name: "New LLM" }).click();
  await expect(page.locator("#modal-title")).toHaveText("New LLM");
  await page.locator("#name").fill(name);
  await page.locator("#provider").selectOption(llmConfig.provider);
  await page.locator("#model_name").fill(llmConfig.model_name);
  await page.locator("#api_key").fill(llmConfig.api_key);
  await page.locator("#modal").getByRole("button", { name: "Save" }).click();
  await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });
  await expect(page.locator(`tr[data-llm-id]:has-text("${name}")`)).toBeVisible({ timeout: 15_000 });
  return name;
}

async function deleteLLMByName(page, llmName) {
  const row = page.locator(`tr[data-llm-id]:has-text("${llmName}")`);
  await row.getByRole("button", { name: "Delete" }).click();
  await expect(page.locator("#delete-name")).toHaveText(llmName);
  await page.locator("#btn-delete-confirm").click();
  await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 15_000 });
  await expect(row).toHaveCount(0);
}

test.describe("Knowledge - Minimal", () => {
  test("basic navigation to knowledge page", async ({ page }) => {
    await page.goto("/knowledge");
    await expect(page.getByRole("heading", { name: "Knowledge", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });
  });

  test("create knowledge with embedding LLM, upload document, search and cleanup", async ({ page }) => {
    test.setTimeout(120_000);
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    const knowledgeName = `e2e-knowledge-${suffix}`;

    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    const embeddingLlmName = await createEmbeddingLLM(page, GEMINI_EMBEDDING_LLM, suffix);

    await page.goto("/knowledge");
    await expect(page.getByRole("heading", { name: "Knowledge", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    await page.locator("#btn-new").click();
    await expect(page.locator("#modal")).toBeVisible();
    await page.locator("#f-name").fill(knowledgeName);
    await expect(page.locator("#f-embed option")).not.toHaveCount(0);
    const embeddingOption = page.locator("#f-embed option").filter({ hasText: embeddingLlmName }).first();
    const embeddingValue = await embeddingOption.getAttribute("value");
    if (!embeddingValue) throw new Error(`Embedding option not found for ${embeddingLlmName}`);
    await page.locator("#f-embed").selectOption(embeddingValue);
    await page.locator('#modal button[type="submit"]').click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 20_000 });

    const knowledgeRow = page.locator(`tr[data-knowledge-id]:has-text("${knowledgeName}")`);
    await expect(knowledgeRow).toBeVisible({ timeout: 20_000 });
    await expect(knowledgeRow).toContainText(embeddingLlmName);

    await knowledgeRow.getByRole("button", { name: "Edit" }).click();
    await expect(page.locator("#modal")).toBeVisible();
    await expect(page.locator("#modal-title")).toHaveText("Edit knowledge");
    await expect(page.locator("#f-name")).toHaveValue(knowledgeName);
    await expect(page.locator("#f-embed option:checked")).toContainText(embeddingLlmName);

    await page.locator("#file-upload").setInputFiles({
      name: `e2e-knowledge-${suffix}.txt`,
      mimeType: "text/plain",
      buffer: Buffer.from(
        "Murcia is a smart tourism destination in Spain. The city promotes digital services for visitors.",
      ),
    });
    await page.locator("#btn-upload").click();
    await expect(page.locator("#docs-tbody tr")).toHaveCount(1, { timeout: 25_000 });
    await expect(page.locator("#docs-tbody tr")).toContainText("e2e-knowledge");

    await page.locator("#ask-q").fill("What city is described in this document?");
    await page.locator("#btn-ask").click();
    await expect(page.locator("#ask-out")).toBeVisible({ timeout: 45_000 });
    await expect(page.locator("#ask-out")).not.toHaveText("[]");

    await knowledgeRow.getByRole("button", { name: "Delete" }).click();
    await expect(page.locator("#delete-modal")).toBeVisible();
    await page.locator("#btn-delete-confirm").click();
    await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 20_000 });
    await expect(knowledgeRow).toHaveCount(0);

    await page.goto("/llms");
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });
    await deleteLLMByName(page, embeddingLlmName);
  });
});