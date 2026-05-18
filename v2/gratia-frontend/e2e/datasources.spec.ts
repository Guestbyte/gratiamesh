import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Datasources', () => {
  test('loads datasources table', async ({ page }) => {
    await page.goto('/datasources');
    await expect(page.getByRole('heading', { name: /Datasources/i })).toBeVisible();
    await expect(page.locator('table, .card').first()).toBeVisible();
  });
});
