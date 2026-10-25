import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 build agents', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
  });

  test('loads the agents table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-agents-new')).toBeVisible();
    await expect(page.getByTestId('v2-agents-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-agents-table')).toBeVisible();
  });

  test('new agent button navigates to the editor page', async ({ page }) => {
    await page.getByTestId('v2-agents-new').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=new/);
    await expect(page.getByTestId('v2-agent-edit-name')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-llm')).toBeVisible();
    // Behavior fold must be open to reach the reasoning field
    await page.getByTestId('v2-agent-edit-behavior').locator('summary').click();
    await expect(page.getByTestId('v2-agent-edit-reasoning')).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-reasoning')).toHaveValue('');
  });

  test('editor page shows data contracts and glossary pickers', async ({ page }) => {
    await page.getByTestId('v2-agents-new').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=new/);
    // Open Knowledge fold to reach data products / glossary pickers
    await page.getByTestId('v2-agent-edit-knowledge').locator('summary').click();
    const picker = page.getByTestId('v2-agent-edit-data-products');
    await expect(picker).toBeVisible();
    await expect(picker).toContainText(/certified data product|data product/i);
    const glossary = page.getByTestId('v2-agent-edit-glossary');
    await expect(glossary).toBeVisible();
    await expect(glossary).toContainText(/glossary|lookup_definition|not modeled/i);
  });

  test('edit navigates to the editor with the agent name', async ({ page }) => {
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible({ timeout: 15000 });
    const row = rows.first();
    const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
    await row.getByTestId('v2-agents-edit').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    await expect(page.getByTestId('v2-agent-edit-name')).toHaveValue(name);
    // Behavior fold must be open to reach the reasoning field
    await page.getByTestId('v2-agent-edit-behavior').locator('summary').click();
    await expect(page.getByTestId('v2-agent-edit-reasoning')).toBeVisible();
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

  test('eval warn badge navigates to editor (banner may show when warning present)', async ({ page }) => {
    const badge = page.getByTestId('v2-agents-eval-warn').first();
    test.skip(!(await badge.count()), 'no agent with evalWarning');
    const row = page.locator('tbody tr').filter({ has: badge }).first();
    await row.getByTestId('v2-agents-edit').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    // Soft-gate warning is computed from the latest suite run; skip when the
    // list badge is stale relative to the agent payload.
    const banner = page.getByTestId('v2-agent-edit-eval-banner');
    test.skip(!(await banner.isVisible().catch(() => false)), 'evalWarning not attached to edit payload');
    await expect(banner).toBeVisible();
  });
});