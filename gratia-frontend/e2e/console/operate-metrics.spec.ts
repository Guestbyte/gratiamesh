import { test, expect } from '@playwright/test';

test.describe('v2 operate metrics', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the metrics overview', async ({ page }) => {
    await page.goto('/admin/operate/metrics');
    await expect(page.getByTestId('v2-metrics-platform')).toBeVisible();
    await expect(page.getByTestId('v2-metrics-refresh')).toBeVisible();
  });
});
