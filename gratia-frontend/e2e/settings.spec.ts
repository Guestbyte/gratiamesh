import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Settings', () => {
  test('loads application settings form', async ({ page }) => {
    await page.goto('/settings');
    await expect(page.getByRole('heading', { name: /Settings/i })).toBeVisible();
    await expect(page.locator('#app-display-name')).toBeVisible();
    await expect(page.locator('#app-brand-avatar-upload')).toBeVisible();
    await expect(page.locator('#app-settings-save')).toBeVisible();
  });

  test('saves application display name', async ({ page }) => {
    await page.goto('/settings');
    await expect(page.locator('#app-display-name')).toBeVisible({ timeout: 15_000 });

    const input = page.locator('#app-display-name');
    const original = await input.inputValue();
    const suffix = Date.now().toString(36).slice(-5);
    const next = `E2E-${suffix}`.slice(0, 128);

    await input.fill(next);
    await page.locator('#app-settings-save').click();
    await expect(page.locator('#app-settings-save-status')).toContainText(/saved/i, { timeout: 15_000 });

    await input.fill(original);
    await page.locator('#app-settings-save').click();
    await expect(page.locator('#app-settings-save-status')).toContainText(/saved/i, { timeout: 15_000 });
  });
});
