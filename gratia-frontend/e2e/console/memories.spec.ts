import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 discover memories', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/discover/memories');
    await ensureLocaleEn(page);
  });

  test('loads the memories page with health and table', async ({ page }) => {
    await expect(page.getByTestId('v2-memories-page')).toBeVisible();
    await expect(page.getByTestId('v2-memories-new')).toBeVisible();
    await expect(page.getByTestId('v2-memories-health')).toBeVisible();
    await expect(page.getByTestId('v2-memories-search')).toBeVisible();
  });

  test('opens the new memory modal', async ({ page }) => {
    await page.getByTestId('v2-memories-new').click();
    await expect(page.getByTestId('v2-memories-form-modal')).toBeVisible();
    await expect(page.getByTestId('v2-memories-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-memories-form-slug')).toBeVisible();
    await page.getByTestId('v2-memories-form-name').fill('E2E Memory');
    await expect(page.getByTestId('v2-memories-form-slug')).toHaveValue('e2e-memory');
  });

  test('creates a memory and cancels delete via gmConfirm', async ({ page }) => {
    const name = `e2e-mem-${Date.now()}`;
    await page.getByTestId('v2-memories-new').click();
    await page.getByTestId('v2-memories-form-name').fill(name);

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agent-memories') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-memories-form-save').click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();

    await expect(page.getByTestId('v2-memories-detail-modal')).toBeVisible({ timeout: 15000 });
    await page.getByTestId('v2-memories-detail-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();

    await page.getByTestId('v2-memories-detail-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agent-memories/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await expect(page.getByTestId('v2-memories-detail-modal')).toBeHidden();
    await expect(page.getByTestId('v2-memories-name').filter({ hasText: name })).toHaveCount(0, { timeout: 15000 });
  });
});
