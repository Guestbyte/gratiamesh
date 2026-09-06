import { test, expect } from '@playwright/test';

test.describe('v2 discover datasources', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/v2/discover/datasources');
  });

  test('loads the datasources table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-datasources-new')).toBeVisible();
    await expect(page.getByTestId('v2-datasources-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-datasources-search')).toBeVisible();
  });

  test('opens the new datasource modal', async ({ page }) => {
    await page.getByTestId('v2-datasources-new').click();
    await expect(page.getByTestId('v2-datasources-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-datasources-form-slug')).toBeVisible();
    await expect(page.getByTestId('v2-datasources-form-kind')).toBeVisible();
    await page.getByTestId('v2-datasources-form-name').fill('My Test DS');
    await expect(page.getByTestId('v2-datasources-form-slug')).toHaveValue('my-test-ds');
  });

  test('creates a postgres datasource and deletes via sofiaConfirm', async ({ page }) => {
    const name = `e2e-ds-${Date.now()}`;
    await page.getByTestId('v2-datasources-new').click();
    await expect(page.getByRole('dialog', { name: /Datasource form/i })).toBeVisible();
    await page.getByTestId('v2-datasources-form-name').fill(name);
    await page.getByTestId('v2-datasources-form-kind').selectOption('postgres');
    await page.getByTestId('v2-datasources-form-host').fill('127.0.0.1');
    await page.getByTestId('v2-datasources-form-port').fill('5432');
    await page.getByTestId('v2-datasources-form-database').fill('e2e');
    await page.getByTestId('v2-datasources-form-user').fill('e2e');
    await page.getByTestId('v2-datasources-form-password').fill('e2e');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/datasources') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-datasources-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

    const row = page.locator('tbody tr', { hasText: name });
    await row.getByTestId('v2-datasources-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible();

    await row.getByTestId('v2-datasources-delete').click();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/datasources/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });
});
