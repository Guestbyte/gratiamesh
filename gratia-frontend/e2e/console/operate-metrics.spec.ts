import { test, expect } from '@playwright/test';

test.describe('v2 operate metrics', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the usage dashboard', async ({ page }) => {
    await page.goto('/admin/operate/metrics');
    await expect(page.getByTestId('v2-metrics-snapshot')).toBeVisible();
    await expect(page.getByTestId('v2-metrics-windows')).toBeVisible();
    await expect(page.getByTestId('v2-metrics-mix')).toBeVisible();
    await expect(page.getByTestId('v2-metrics-refresh')).toBeVisible();
    await expect(page.getByTestId('v2-metrics-platform')).toHaveCount(0);
    await expect(page.getByTestId('v2-metrics-health')).toHaveCount(0);
  });
});
