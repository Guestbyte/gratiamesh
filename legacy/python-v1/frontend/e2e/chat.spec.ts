import { test, expect } from "@playwright/test";
import type { Page } from "@playwright/test";

/** Create an enabled OpenAI-style LLM; `name` appears in <select> options. */
async function createTestLlm(page: Page, llmName: string) {
  await page.goto("/llms");
  await expect(page.getByRole("heading", { name: "LLMs", level: 1 })).toBeVisible({ timeout: 30_000 });
  await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });
  await page.getByRole("button", { name: "New LLM" }).click();
  await page.locator("#name").fill(llmName);
  await page.locator("#provider").selectOption("openai");
  await page.locator("#model_name").fill("gpt-4o-mini");
  await page.locator("#api_key").fill("sk-e2e-placeholder-not-used-upstream");
  await page.locator("#modal").getByRole("button", { name: "Save" }).click();
  await expect(page.locator("#modal")).toBeHidden({ timeout: 25_000 });
}

async function deleteLlmByName(page: Page, llmName: string) {
  await page.goto("/llms");
  await expect(page.locator("#loading")).toBeHidden({ timeout: 30_000 });
  const llmRow = page.locator("#tbody tr").filter({ hasText: llmName });
  await llmRow.getByRole("button", { name: "Delete" }).click();
  await page.locator("#btn-delete-confirm").click();
  await expect(llmRow).toHaveCount(0);
}

test.describe("Chat page", () => {
  test("Direct LLM: send shows assistant reply or API error; retrieved chunks collapsed in accordion", async ({
    page,
  }) => {
    test.setTimeout(120_000);
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    const llmName = `e2e-chat-${suffix}`;

    await createTestLlm(page, llmName);

    await page.goto("/chat");
    await expect(page.getByRole("heading", { name: "Chat", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.getByRole("radio", { name: "Direct LLM" })).toBeChecked();
    await expect(page.getByRole("radio", { name: "Agent" })).not.toBeChecked();
    await expect(page.locator("#sel-llm")).toBeVisible();
    await expect(page.locator("#sel-llm")).toBeEnabled();
    await expect(page.locator("#block-agent")).toBeHidden();
    await expect(page.locator("#sel-llm option")).not.toHaveCount(0);

    const opt = page.locator("#sel-llm option").filter({ hasText: llmName }).first();
    const val = await opt.getAttribute("value");
    if (!val) throw new Error("Chat LLM option missing");
    await page.locator("#sel-llm").selectOption(val);
    const chosen = await page.locator("#sel-llm option:checked").textContent();
    if (!chosen?.includes(llmName)) {
      throw new Error(`LLM not selected: expected name ${llmName}, got ${chosen ?? ""}`);
    }

    await page.locator("#msg").fill("Say only: e2e-ping");
    await page.locator("#btn-send").click();

    const error = page.locator("#error");
    const reply = page.getByTestId("assistant-reply").last();
    await expect
      .poll(
        async () => {
          if (await error.isVisible().catch(() => false)) return "error";
          const n = await reply.count();
          if (n === 0) return "waiting";
          const t = (await reply.textContent())?.trim() ?? "";
          if (t && t.length > 0) return "reply";
          return "waiting";
        },
        { timeout: 90_000 },
      )
      .toMatch(/error|reply/);

    if (await error.isVisible().catch(() => false)) {
      // API error: no assistant row / accordion
    } else {
      const details = page.locator("#chat-thread details").last();
      await expect(details).toBeVisible();
      await expect(details).not.toHaveAttribute("open");
    }

    await deleteLlmByName(page, llmName);
  });

  test("model mode: Direct LLM vs Agent toggles visible controls", async ({ page }) => {
    await page.goto("/chat");
    await expect(page.getByRole("heading", { name: "Chat", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.getByRole("radio", { name: "Direct LLM" })).toBeChecked();
    await expect(page.locator("#sel-llm")).toBeEnabled();
    await expect(page.locator("#block-agent")).toBeHidden();

    await page.getByRole("radio", { name: "Agent" }).check();
    await expect(page.getByRole("radio", { name: "Agent" })).toBeChecked();
    await expect(page.locator("#sel-llm")).toBeDisabled();
    await expect(page.locator("#block-agent")).toBeVisible();
    await expect(page.locator("#sel-agent")).toBeEnabled();

    await page.getByRole("radio", { name: "Direct LLM" }).check();
    await expect(page.locator("#sel-llm")).toBeEnabled();
    await expect(page.locator("#block-agent")).toBeHidden();
  });

  test("knowledge: checkboxes can be checked and cleared", async ({ page }) => {
    await page.goto("/chat");
    await expect(page.getByRole("heading", { name: "Chat", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.locator("#kb-list")).toBeVisible();
    const boxes = page.locator('#kb-list input[type="checkbox"]');
    const n = await boxes.count();
    test.skip(n === 0, "at least one knowledge base required in DB");
    const first = boxes.first();
    await expect(first).not.toBeChecked();
    await first.check();
    await expect(first).toBeChecked();
    await first.setChecked(false);
    await expect(first).not.toBeChecked();
  });

  test("Clear conversation can be clicked on empty thread", async ({ page }) => {
    await page.goto("/chat");
    await expect(page.getByRole("heading", { name: "Chat", level: 1 })).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText("Type a message below and send to start.")).toBeVisible();
    await page.getByRole("button", { name: "Clear conversation" }).click();
    await expect(page.getByText("Type a message below and send to start.")).toBeVisible();
  });

  test("Agent mode: send with agent (bound LLM) shows reply or API error", async ({ page }) => {
    test.setTimeout(120_000);
    const suffix = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    const llmName = `e2e-chat-agent-llm-${suffix}`;
    const indicator = `e2e-chat-agent-${suffix}`;

    await createTestLlm(page, llmName);

    await page.goto("/agents");
    await expect(page.getByRole("heading", { name: "Agents", level: 1 })).toBeVisible({ timeout: 30_000 });
    await page.getByRole("button", { name: "New agent" }).click();
    await page.locator("#agents-indicator").fill(indicator);
    await page.locator("#agents-description").fill("E2E chat agent");
    await page.locator("#agents-type").selectOption("agent");
    const llmOpt = page.locator("#agents-llm-id option").filter({ hasText: llmName }).first();
    const llmVal = await llmOpt.getAttribute("value");
    if (!llmVal) throw new Error("LLM option for agent");
    await page.locator("#agents-llm-id").selectOption(llmVal);
    await page.locator("#agents-prompt").fill("You reply briefly for e2e.");
    await page.locator("#agents-form").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#agents-modal")).toBeHidden({ timeout: 25_000 });

    await page.goto("/chat");
    await expect(page.getByRole("heading", { name: "Chat", level: 1 })).toBeVisible({ timeout: 30_000 });
    await page.getByRole("radio", { name: "Agent" }).check();
    const agentOption = page.locator("#sel-agent option").filter({ hasText: indicator }).first();
    const agentVal = await agentOption.getAttribute("value");
    if (!agentVal) throw new Error("Agent option missing on chat");
    await page.locator("#sel-agent").selectOption(agentVal);

    await page.locator("#msg").fill("Say only: e2e-agent-ping");
    await page.locator("#btn-send").click();

    const error = page.locator("#error");
    const reply = page.getByTestId("assistant-reply").last();
    await expect
      .poll(
        async () => {
          if (await error.isVisible().catch(() => false)) return "error";
          const n = await reply.count();
          if (n === 0) return "waiting";
          const t = (await reply.textContent())?.trim() ?? "";
          if (t && t.length > 0) return "reply";
          return "waiting";
        },
        { timeout: 90_000 },
      )
      .toMatch(/error|reply/);

    await page.goto("/agents");
    await expect(page.locator("#agents-loading")).toBeHidden({ timeout: 30_000 });
    const row = page.locator("#agents-tbody tr").filter({ hasText: indicator });
    await row.getByRole("button", { name: "Delete" }).click();
    await expect(page.locator("#agents-delete-modal")).toBeVisible();
    await page.locator("#agents-delete-confirm").click();
    await expect(page.locator("#agents-delete-modal")).toBeHidden({ timeout: 15_000 });
    await expect(row).toHaveCount(0);

    await deleteLlmByName(page, llmName);
  });
});
