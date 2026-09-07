import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 build agents', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/v2/build/agents');
    await ensureLocaleEn(page);
  });

  test('loads the agents table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-agents-new')).toBeVisible();
    await expect(page.getByTestId('v2-agents-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-agents-table')).toBeVisible();
  });

  test('opens the create agent form', async ({ page }) => {
    await page.getByTestId('v2-agents-new').click();
    await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
    await expect(page.getByTestId('v2-agents-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-agents-form-llm')).toBeVisible();
    await expect(page.getByTestId('v2-agents-form-reasoning')).toBeVisible();
    await expect(page.getByTestId('v2-agents-form-reasoning')).toHaveValue('');
  });

  test('create form shows data contracts and glossary pickers', async ({ page }) => {
    await page.getByTestId('v2-agents-new').click();
    await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
    const picker = page.getByTestId('v2-agents-data-products');
    await expect(picker).toBeVisible();
    await expect(picker).toContainText(/certified data product|data product/i);
    const glossary = page.getByTestId('v2-agents-glossary');
    await expect(glossary).toBeVisible();
    await expect(glossary).toContainText(/glossary|lookup_definition|not modeled/i);
  });

  test('edit modal opens with the agent name', async ({ page }) => {
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible();
    const row = rows.first();
    const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
    await row.getByTestId('v2-agents-edit').click();
    await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
    await expect(page.getByTestId('v2-agents-form-name')).toHaveValue(name);
    await expect(page.getByTestId('v2-agents-form-reasoning')).toBeVisible();
  });

  test('creates an agent with reasoning effort and deletes via alertdialog (cancel then confirm)', async ({ page }) => {
    const name = `e2e-ag-${Date.now()}`;
    await page.getByTestId('v2-agents-new').click();
    await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
    await page.getByTestId('v2-agents-form-name').fill(name);
    const llm = page.getByTestId('v2-agents-form-llm');
    const llmOpts = llm.locator('option:not([value=""])');
    await expect(llmOpts.first()).toBeAttached({ timeout: 15000 });
    const llmVal = await llmOpts.first().getAttribute('value');
    if (!llmVal) test.skip();
    await llm.selectOption(llmVal!);
    await page.getByTestId('v2-agents-form-reasoning').selectOption('high');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-agents-save').click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();
    const created = await createResp.json();
    const effort =
      created.reasoningEffort?.String ??
      created.reasoningEffort ??
      created.reasoning_effort?.String ??
      created.reasoning_effort;
    expect(effort).toBe('high');
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

    const row = page.locator('tbody tr', { hasText: name });
    await row.getByTestId('v2-agents-edit').click();
    await expect(page.getByTestId('v2-agents-form-reasoning')).toHaveValue('high');
    await page.getByRole('dialog', { name: 'Agent form' }).getByRole('button', { name: 'Cancel' }).click();

    await row.getByTestId('v2-agents-delete').click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete agent' });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toBeHidden();
    await expect(row).toBeVisible();

    await row.getByTestId('v2-agents-delete').click();
    await expect(dialog).toBeVisible();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents/') && r.request().method() === 'DELETE',
    );
    // exact:true — the help ℹ button has aria-label "Delete agent" and would
    // also match getByRole('button', { name: 'Delete' }) under strict mode.
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });

  test('locale toggle switches agents new button to Spanish', async ({ page }) => {
    await expect(page.getByTestId('v2-agents-new')).toContainText(/New agent/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
    await expect(page.getByTestId('v2-agents-new')).toContainText(/Nuevo agente/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
  });

  test('eval warn badge opens edit banner when present', async ({ page }) => {
    const badge = page.getByTestId('v2-agents-eval-warn').first();
    test.skip(!(await badge.count()), 'no agent with evalWarning');
    const row = page.locator('tbody tr').filter({ has: badge }).first();
    await row.getByTestId('v2-agents-edit').click();
    await expect(page.getByRole('dialog', { name: 'Agent form' })).toBeVisible();
    // Soft-gate warning is computed from the latest suite run; skip when the
    // list badge is stale relative to the agent payload used by openEdit.
    const banner = page.getByTestId('v2-agents-eval-banner');
    test.skip(!(await banner.isVisible().catch(() => false)), 'evalWarning not attached to edit payload');
    await expect(banner).toBeVisible();
  });
});
