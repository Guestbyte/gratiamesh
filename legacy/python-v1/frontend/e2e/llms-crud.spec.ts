import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";
import { GEMINI_EMBEDDING_LLM, OPENROUTER_GEMINI_LLM } from "./llm-configs";

const TEST_TIMEOUT = 90_000;

type LlmFixture = {
  name: string;
  provider: string;
  model_name: string;
  api_key: string;
  api_base?: string;
};

/** Filtro por nombre (solo `name`, coincide con substring). */
export async function setLlmNameFilter(page: Page, value: string) {
  await page.evaluate((term) => {
    const el = document.getElementById("llm-filter-search");
    if (!el) throw new Error("Missing #llm-filter-search");
    (el as HTMLInputElement).value = term;
    el.dispatchEvent(new Event("input", { bubbles: true }));
  }, value);
}

export async function createLLM(page: Page, llmConfig: LlmFixture, suffix = "") {
  const name = `${llmConfig.name}-${suffix}`;
  await page.getByRole("button", { name: "New LLM" }).click();
  await expect(page.locator("#modal-title")).toHaveText("New LLM");

  await page.locator("#name").fill(name);
  await page.locator("#provider").selectOption(llmConfig.provider);
  await page.locator("#model_name").fill(llmConfig.model_name);
  if (llmConfig.api_base) {
    await page.locator("#base_url").fill(llmConfig.api_base);
  }
  await page.locator("#api_key").fill(llmConfig.api_key);

  await page.locator("#modal").getByRole("button", { name: "Save" }).click();
  await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });
  const row = page.locator(`tr[data-llm-id]:has-text("${name}")`);
  await expect(row).toBeVisible({ timeout: 15_000 });
  return { name, row };
}

/**
 * Clic en Test connection en la fila: modal de resultado; cierra con OK.
 * Acepta éxito o fallo (el fixture puede no tener clave válida en el entorno).
 * Para exigir texto de éxito: `E2E_LLM_STRICT=1` y claves válidas.
 */
export async function testLLMConnection(page: Page, llmName: string) {
  const row = page.locator(`tr[data-llm-id]:has-text("${llmName}")`);
  await row.getByRole("button", { name: "Test connection" }).click();
  const resultDlg = page.locator("#llm-list-test-result-dialog");
  await expect(resultDlg).toBeVisible({ timeout: TEST_TIMEOUT });
  const message = page.locator("#llm-list-test-result-message");
  await expect(message).not.toHaveText("Testing connection…", { timeout: TEST_TIMEOUT });
  if (process.env.E2E_LLM_STRICT === "1") {
    await expect(message).toContainText("The model responded", { timeout: 5_000 });
  }
  await expect(page.locator("#llm-list-test-result-ok")).toBeEnabled({ timeout: 5_000 });
  await page.locator("#llm-list-test-result-ok").click();
  await expect(resultDlg).toBeHidden({ timeout: 15_000 });
}

/** Cierra el modal de resultado (tras haber reemplazado el estado "Testing…"). */
export async function closeListTestResultModalAnyOutcome(page: Page) {
  const resultDlg = page.locator("#llm-list-test-result-dialog");
  await expect(resultDlg).toBeVisible({ timeout: TEST_TIMEOUT });
  await expect(page.locator("#llm-list-test-result-ok")).toBeEnabled({ timeout: TEST_TIMEOUT });
  await page.locator("#llm-list-test-result-ok").click();
  await expect(resultDlg).toBeHidden({ timeout: 15_000 });
}

export async function deleteLLM(page: Page, llmName: string) {
  const row = page.locator(`tr[data-llm-id]:has-text("${llmName}")`);
  await row.getByRole("button", { name: "Delete" }).click();
  await expect(page.locator("#delete-name")).toHaveText(llmName);
  await page.locator("#btn-delete-confirm").click();
  await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 15_000 });
  await expect(row).toHaveCount(0);
}

test.describe("LLMs CRUD", () => {
  test("create, update, and delete an LLM", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    const name = `e2e-crud-${suffix}`;
    const nameEdited = `${name}-v2`;

    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    await page.getByRole("button", { name: "New LLM" }).click();
    await expect(page.locator("#modal-title")).toHaveText("New LLM");

    await page.locator("#name").fill(name);
    await page.locator("#provider").selectOption("openai");
    await page.locator("#model_name").fill("gpt-4o-mini");
    await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");

    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });

    const row = page.locator(`tr[data-llm-id]:has-text("${name}")`);
    await expect(row).toBeVisible({ timeout: 15_000 });
    await expect(page.locator("#llm-filters")).toBeVisible({ timeout: 5_000 });
    await expect(row).toContainText("openai");
    await expect(row).toContainText("gpt-4o-mini");

    await row.getByRole("button", { name: "Edit" }).click();
    await expect(page.locator("#modal-title")).toHaveText("Edit LLM");
    await page.locator("#name").fill(nameEdited);
    await page.locator("#model_name").fill("gpt-4o");
    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });

    const rowEdited = page.locator(`tr[data-llm-id]:has-text("${nameEdited}")`);
    await expect(rowEdited).toBeVisible();
    await expect(rowEdited).toContainText("gpt-4o");

    await rowEdited.getByRole("button", { name: "Delete" }).click();
    await expect(page.locator("#delete-name")).toHaveText(nameEdited);
    await page.locator("#btn-delete-confirm").click();
    await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 15_000 });

    await expect(page.locator(`tr[data-llm-id]:has-text("${nameEdited}")`)).toHaveCount(0);
  });

  test("list: name filter, clear, provider and status filters", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    const nameA = `e2e-flt-a-${suffix}`;
    const nameB = `e2e-flt-b-${suffix}`;

    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    for (const name of [nameA, nameB]) {
      await page.getByRole("button", { name: "New LLM" }).click();
      await page.locator("#name").fill(name);
      await page.locator("#provider").selectOption("openai");
      await page.locator("#model_name").fill("gpt-4o-mini");
      await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");
      await page.locator("#modal").getByRole("button", { name: "Save" }).click();
      await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });
      await expect(page.locator(`tr[data-llm-id]:has-text("${name}")`)).toBeVisible({ timeout: 15_000 });
    }

    await expect(page.locator("#llm-filters")).toBeVisible();

    await setLlmNameFilter(page, nameA);
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameA}")`)).toHaveCount(1);
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameB}")`)).toHaveCount(0);

    await page.locator("#llm-filter-clear").click();
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameA}")`)).toBeVisible();
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameB}")`)).toBeVisible();

    await page.locator("#llm-filter-provider").selectOption("openai");
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameA}")`)).toBeVisible();
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameB}")`)).toBeVisible();

    await page.locator("#llm-filter-status").selectOption("disabled");
    await expect(page.locator("#tbody tr[data-llm-id]")).toHaveCount(0);

    await page.locator("#llm-filter-status").selectOption("");
    await page.getByRole("button", { name: "New LLM" }).click();
    await page.locator("#name").fill(`e2e-flt-off-${suffix}`);
    await page.locator("#provider").selectOption("openai");
    await page.locator("#model_name").fill("gpt-4o-mini");
    await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");
    await page.locator("#enabled").setChecked(false);
    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });

    await page.locator("#llm-filter-status").selectOption("enabled");
    await expect(page.locator(`tr[data-llm-id]:has-text("${nameA}")`)).toBeVisible();
    await expect(page.locator(`tr[data-llm-id]:has-text("e2e-flt-off-${suffix}")`)).toHaveCount(0);

    await page.locator("#llm-filter-status").selectOption("disabled");
    await expect(page.locator(`tr[data-llm-id]:has-text("e2e-flt-off-${suffix}")`)).toHaveCount(1);

    await page.locator("#llm-filter-clear").click();
    for (const n of [nameA, nameB, `e2e-flt-off-${suffix}`]) {
      await page.locator(`tr[data-llm-id]:has-text("${n}")`).getByRole("button", { name: "Delete" }).click();
      await page.locator("#btn-delete-confirm").click();
      await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 15_000 });
    }
  });

  test("row test connection opens result modal (any outcome)", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    const name = `e2e-testicon-${suffix}`;

    await page.goto("/llms");
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    await page.getByRole("button", { name: "New LLM" }).click();
    await page.locator("#name").fill(name);
    await page.locator("#provider").selectOption("openai");
    await page.locator("#model_name").fill("gpt-4o-mini");
    await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");
    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });

    const row = page.locator(`tr[data-llm-id]:has-text("${name}")`);
    await expect(row).toBeVisible({ timeout: 15_000 });
    await row.getByRole("button", { name: "Test connection" }).click();
    await closeListTestResultModalAnyOutcome(page);

    await deleteLLM(page, name);
  });

  test("duplicate LLM opens form with new name and creates a copy", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    const name = `e2e-dup-${suffix}`;

    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    await page.getByRole("button", { name: "New LLM" }).click();
    await page.locator("#name").fill(name);
    await page.locator("#provider").selectOption("openai");
    await page.locator("#model_name").fill("gpt-4o-mini");
    await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");
    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });

    const row = page.locator(`tr[data-llm-id]:has-text("${name}")`);
    await expect(row).toBeVisible();
    await row.getByRole("button", { name: "Duplicate" }).click();
    await expect(page.locator("#modal-title")).toHaveText("Duplicate LLM");
    await expect(page.locator("#name")).toHaveValue(`${name} (copy)`);
    await page.locator("#modal").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });

    const copyRow = page.locator(`tr[data-llm-id]:has-text("${name} (copy)")`);
    await expect(copyRow).toBeVisible();
    await expect(copyRow).toContainText("gpt-4o-mini");

    await copyRow.getByRole("button", { name: "Delete" }).click();
    await page.locator("#btn-delete-confirm").click();
    await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 15_000 });

    await row.getByRole("button", { name: "Delete" }).click();
    await page.locator("#btn-delete-confirm").click();
    await expect(page.locator("#delete-modal")).toBeHidden({ timeout: 15_000 });
  });

  test("bulk actions apply only to visible selected LLMs", async ({ page }) => {
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    const visibleA = `e2e-bulk-visible-a-${suffix}`;
    const visibleB = `e2e-bulk-visible-b-${suffix}`;
    const hiddenOne = `e2e-bulk-hidden-${suffix}`;

    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    for (const name of [visibleA, visibleB, hiddenOne]) {
      await page.getByRole("button", { name: "New LLM" }).click();
      await page.locator("#name").fill(name);
      await page.locator("#provider").selectOption("openai");
      await page.locator("#model_name").fill("gpt-4o-mini");
      await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");
      await page.locator("#modal").getByRole("button", { name: "Save" }).click();
      await expect(page.locator("#modal")).toBeHidden({ timeout: 15_000 });
      await expect(page.locator(`tr[data-llm-id]:has-text("${name}")`)).toBeVisible({ timeout: 15_000 });
    }

    await setLlmNameFilter(page, "e2e-bulk-visible");
    await expect(page.locator(`tr[data-llm-id]:has-text("${visibleA}")`)).toBeVisible();
    await expect(page.locator(`tr[data-llm-id]:has-text("${visibleB}")`)).toBeVisible();
    await expect(page.locator(`tr[data-llm-id]:has-text("${hiddenOne}")`)).toHaveCount(0);

    await page.locator("#llm-select-all-visible").check();
    await expect(page.locator("#llm-bulk-actions")).toBeVisible();
    await expect(page.locator("#llm-bulk-test")).toBeEnabled();

    await page.locator("#llm-bulk-test").click();
    await expect(page.locator("#app-confirm-dialog")).toBeVisible();
    await page.locator("#app-confirm-cancel").click();
    await expect(page.locator("#app-confirm-dialog")).toBeHidden();

    await page.locator("#llm-bulk-disable").click();
    await expect(page.locator("#app-confirm-dialog")).toBeVisible();
    await page.locator("#app-confirm-ok").click();
    await expect(page.locator("#app-confirm-dialog")).toBeHidden();
    await page.waitForTimeout(700);
    await expect(page.locator(`tr[data-llm-id]:has-text("${visibleA}")`)).toContainText("Inactive");
    await expect(page.locator(`tr[data-llm-id]:has-text("${visibleB}")`)).toContainText("Inactive");

    await page.locator("#llm-select-all-visible").check();
    await page.locator("#llm-bulk-delete").click();
    await expect(page.locator("#app-confirm-dialog")).toBeVisible();
    await page.locator("#app-confirm-ok").click();
    await expect(page.locator("#app-confirm-dialog")).toBeHidden();
    await page.waitForTimeout(700);
    await expect(page.locator(`tr[data-llm-id]:has-text("${visibleA}")`)).toHaveCount(0);
    await expect(page.locator(`tr[data-llm-id]:has-text("${visibleB}")`)).toHaveCount(0);

    await setLlmNameFilter(page, hiddenOne);
    const hiddenRow = page.locator(`tr[data-llm-id]:has-text("${hiddenOne}")`);
    await expect(hiddenRow).toBeVisible();
    await hiddenRow.getByRole("button", { name: "Delete" }).click();
    await page.locator("#btn-delete-confirm").click();
    await expect(hiddenRow).toHaveCount(0);
  });
});

test.describe("LLMs Full Flow", () => {
  test("create, test connection, and delete Gemini Embedding LLM", async ({ page }) => {
    test.setTimeout(TEST_TIMEOUT);
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    const { name: llmName } = await createLLM(page, GEMINI_EMBEDDING_LLM, suffix);
    await testLLMConnection(page, llmName);
    await deleteLLM(page, llmName);
  });

  test("create, test connection, and delete OpenRouter Gemini LLM", async ({ page }) => {
    test.setTimeout(TEST_TIMEOUT);
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    await page.goto("/llms");
    await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible();
    await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });

    const { name: llmName } = await createLLM(page, OPENROUTER_GEMINI_LLM, suffix);
    await testLLMConnection(page, llmName);
    await deleteLLM(page, llmName);
  });
});
