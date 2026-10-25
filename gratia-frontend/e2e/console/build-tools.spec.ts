import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 build tools', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/tools');
    await ensureLocaleEn(page);
  });

  test('loads the tools table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-tools-new')).toBeVisible();
    await expect(page.getByTestId('v2-tools-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-tools-table')).toBeVisible();
  });

  test('opens the create tool form', async ({ page }) => {
    await page.getByTestId('v2-tools-new').click();
    await expect(page.getByRole('dialog', { name: 'Tool form' })).toBeVisible();
    await expect(page.getByTestId('v2-tools-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-tools-form-type')).toBeVisible();
    await page.getByTestId('v2-tools-form-type').selectOption('mcp');
    const server = page.getByTestId('v2-tools-form-mcp-server');
    await expect(server).toBeVisible();
    const optCount = await server.locator('option').count();
    if (optCount > 1) {
      await server.selectOption({ index: 1 });
      await expect(page.getByTestId('v2-tools-form-mcp-gate')).toBeVisible();
      await expect(page.getByTestId('v2-tools-form-mcp-auth-type')).toBeVisible();
    }
  });

  test('creates an API tool and cancels delete via gmConfirm', async ({ page }) => {
    const name = `e2e-tool-${Date.now()}`;
    await page.getByTestId('v2-tools-new').click();
    await expect(page.getByRole('dialog', { name: 'Tool form' })).toBeVisible();
    await page.getByTestId('v2-tools-form-name').fill(name);
    await page.getByTestId('v2-tools-form-type').selectOption('api');
    await page.getByTestId('v2-tools-form-description').fill('e2e api tool');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/tools') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-tools-save').click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

    const row = page.locator('tbody tr', { hasText: name });
    await row.getByTestId('v2-tools-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    await expect(row).toBeVisible();

    await row.getByTestId('v2-tools-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/tools/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });
});
