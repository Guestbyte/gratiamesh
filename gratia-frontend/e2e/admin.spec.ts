import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Admin pages', () => {
  test('Background jobs page loads', async ({ page }) => {
    await page.goto('/admin/jobs');
    await expect(page.getByTestId('page-header')).toContainText('Background Jobs');
    await expect(page.getByTestId('jobs-table')).toBeVisible();
    await expect(page.getByTestId('jobs-summary')).toBeVisible();
  });

  test('Background jobs bulk selection bar', async ({ page }) => {
    await page.goto('/admin/jobs');
    await page.getByTestId('jobs-status').selectOption('failed');
    await page.waitForTimeout(500);
    const rowCb = page.locator('.jobs-row-checkbox').first();
    if (await rowCb.count()) {
      await rowCb.check();
      await expect(page.getByTestId('jobs-bulk-bar')).toBeVisible();
      await expect(page.getByTestId('jobs-bulk-requeue')).toBeEnabled();
    }
  });

  test('Metrics endpoint returns Prometheus', async ({ page }) => {
    await page.goto('/metrics');
    await expect(page.locator('body')).toContainText('gratia_uptime_seconds');
    await expect(page.locator('body')).toContainText('background_jobs_pending');
  });
});
