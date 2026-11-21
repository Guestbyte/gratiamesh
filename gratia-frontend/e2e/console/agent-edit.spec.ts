import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

// Dedicated agent editor page: /admin/build/agents/edit?id=<uuid> · ?id=new ·
// ?id=new&from=<uuid> (duplicate). WordPress-style two-column layout.
test.describe('v2 agent edit page', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
  });

  test('listing rows navigate to the editor page and back link returns', async ({ page }) => {
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible({ timeout: 15000 });
    const row = rows.first();
    const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
    await row.getByTestId('v2-agents-edit').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    await expect(page.getByTestId('v2-agent-edit-name')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-name')).toHaveValue(name);
    // Two-column WordPress layout is present
    await expect(page.getByTestId('v2-agent-edit-identity')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-behavior')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-knowledge')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-tools')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-advanced')).toBeVisible();
    // Fold cards (Behavior, Knowledge, Tools, Advanced) start collapsed
    const behavior = page.getByTestId('v2-agent-edit-behavior');
    const knowledge = page.getByTestId('v2-agent-edit-knowledge');
    const tools = page.getByTestId('v2-agent-edit-tools');
    const advanced = page.getByTestId('v2-agent-edit-advanced');
    await expect(behavior).not.toHaveAttribute('open');
    await expect(knowledge).not.toHaveAttribute('open');
    await expect(tools).not.toHaveAttribute('open');
    await expect(advanced).not.toHaveAttribute('open');
    // Back to list
    await page.getByRole('link', { name: /← Agents/i }).click();
    await page.waitForURL(/\/admin\/build\/agents/);
    await expect(page.getByTestId('v2-agents-table')).toBeVisible();
  });

  test('creates an agent via the editor page and URL gets the id', async ({ page }) => {
    const name = `e2e-ae-${Date.now()}`;
    await page.getByTestId('v2-agents-new').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=new/);
    await expect(page.getByTestId('v2-agent-edit-title')).toContainText(/New agent/i);
    await page.getByTestId('v2-agent-edit-name').fill(name);
    const llm = page.getByTestId('v2-agent-edit-llm');
    const llmOpts = llm.locator('option:not([value=""])');
    await expect(llmOpts.first()).toBeAttached({ timeout: 15000 });
    const llmVal = await llmOpts.first().getAttribute('value');
    if (!llmVal) test.skip();
    await llm.selectOption(llmVal!);
    // Open Behavior fold to reach prompt/reasoning fields
    await page.getByTestId('v2-agent-edit-behavior').locator('summary').click();
    await page.getByTestId('v2-agent-edit-reasoning').selectOption('high');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-agent-edit-save').first().click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();
    const created = await createResp.json();
    const effort =
      created.reasoningEffort?.String ??
      created.reasoningEffort ??
      created.reasoning_effort?.String ??
      created.reasoning_effort;
    expect(effort).toBe('high');

    // URL now carries the created agent id (unique address per agent)
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=[0-9a-f-]{36}/);
    const savedId = new URL(page.url()).searchParams.get('id')!;
    expect(savedId).toBeTruthy();

    // Reload: the editor rehydrates the same agent from the URL
    await page.reload();
    await expect(page.getByTestId('v2-agent-edit-name')).toHaveValue(name, { timeout: 15000 });

    // Cleanup via the danger zone (global confirm dialog: #app-confirm-ok)
    await page.getByTestId('v2-agent-edit-delete').click();
    const dialog = page.locator('#app-confirm-dialog');
    await expect(dialog).toBeVisible();
    await dialog.locator('#app-confirm-ok').click();
    await page.waitForURL(/\/admin\/build\/agents\/?$/);
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });

  test('shows per-run estimate when model and token budget change', async ({ page }) => {
    let estimateRequests = 0;
    await page.route('**/api/v1/agents/estimate-cost', async (route) => {
      estimateRequests++;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          model_name: 'test/model', estimated_input_tokens: 10,
          estimated_output_tokens: 990, estimated_cost_usd: 0.0123,
          pricing_available: true, pricing_source: 'app_settings.model_prices',
        }),
      });
    });
    await page.goto('/admin/build/agents/edit/?id=new');
    const model = page.getByTestId('v2-agent-edit-llm');
    await expect(model.locator('option:not([value=""])').first()).toBeAttached({ timeout: 15000 });
    await model.selectOption({ index: 1 });
    await page.getByTestId('v2-agent-edit-advanced').locator('summary').click();
    await page.getByTestId('v2-agent-edit-advanced').locator('.g2-switch__track').first().click();
    await page.getByTestId('v2-agent-edit-max-tokens').fill('1000');
    await expect(page.getByTestId('v2-agent-edit-cost')).toContainText('$0.0123', { timeout: 10000 });
    expect(estimateRequests).toBeGreaterThan(0);
  });

  test('dirty tracking: edit prompt marks unsaved, discard reverts', async ({ page }) => {
    await page.getByTestId('v2-agents-new').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=new/);
    await page.getByTestId('v2-agent-edit-name').fill('dirty-probe');
    // Open Behavior fold to reach the system prompt field
    await page.getByTestId('v2-agent-edit-behavior').locator('summary').click();
    await page.getByTestId('v2-agent-edit-system').fill('initial prompt');
    await expect(page.getByTestId('v2-agent-edit-save').first()).toBeEnabled();
    await expect(page.locator('.g2-aedit__dirty-badge')).toBeVisible();

    // Discard via the Publish card button (shown when dirty)
    await page.locator('.g2-aedit__side-btns button', { hasText: 'Cancel' }).click();
    await expect(page.locator('.g2-aedit__dirty-badge')).toBeHidden();
    await expect(page.getByTestId('v2-agent-edit-name')).toHaveValue('');
    await expect(page.getByTestId('v2-agent-edit-system')).toHaveValue('');
  });

  test('duplicating an agent prefills a copy form', async ({ page }) => {
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible({ timeout: 15000 });
    const row = rows.first();
    const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
    await row.getByTestId('v2-agents-duplicate').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=new&from=/);
    await expect(page.getByTestId('v2-agent-edit-name')).toBeVisible();
    const value = await page.getByTestId('v2-agent-edit-name').inputValue();
    if (name) expect(value.startsWith(name)).toBeTruthy();
  });

  test('Try drawer opens on the right without leaving the editor', async ({ page }) => {
    await page.getByTestId('v2-agents-edit').first().click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    const tryBtn = page.getByTestId('v2-agent-edit-try');
    await expect(tryBtn).toBeVisible({ timeout: 15000 });
    await tryBtn.click();
    const panel = page.getByTestId('v2-agent-edit-try-panel');
    await expect(panel).toHaveClass(/is-open/);
    await expect(page.getByTestId('v2-agent-edit-try-input')).toBeVisible();
    await expect(page).toHaveURL(/\/admin\/build\/agents\/edit\/\?id=/);
    // Still on the editor: identity block visible behind the drawer
    await expect(page.getByTestId('v2-agent-edit-identity')).toBeVisible();
    await tryBtn.click();
    await expect(panel).not.toHaveClass(/is-open/);
  });

  test('TOC jump opens Tools fold', async ({ page }) => {
    await page.getByTestId('v2-agents-edit').first().click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    await expect(page.getByTestId('v2-agent-edit-toc')).toBeVisible({ timeout: 15000 });
    const tools = page.getByTestId('v2-agent-edit-tools');
    await expect(tools).not.toHaveAttribute('open');
    await page.getByTestId('v2-agent-edit-toc-tools').click();
    await expect(tools).toHaveAttribute('open', '');
    await expect(page.getByTestId('v2-agent-edit-tool-filter')).toBeVisible();
  });

  test('deep-link compat: ?edit=<id> on the list redirects to the editor', async ({ page }) => {
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible({ timeout: 15000 });
    const name = (await rows.first().locator('.g2-cell-name').textContent())?.trim() || '';
    test.skip(!name, 'no agents to deep-link');
    // Resolve the agent id via the API to build the legacy deep link.
    const agents = await page.evaluate(async () => {
      const res = await fetch('/api/v1/agents', { credentials: 'include' });
      return res.ok ? await res.json() : [];
    });
    test.skip(!agents.length, 'no agents');
    await page.goto('/admin/build/agents?edit=' + agents[0].id);
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/, { timeout: 15000 });
    await expect(page.getByTestId('v2-agent-edit-name')).toBeVisible();
  });
});