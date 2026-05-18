import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Admin pages', () => {
  test('DLQ page loads', async ({ page }) => {
    await page.goto('/admin/dlq');
    await expect(page.getByTestId('page-header')).toContainText('Dead Letter Queue');
    await expect(page.locator('#dlq-table, table')).toBeVisible();
  });

  test('Metrics endpoint returns Prometheus', async ({ page }) => {
    await page.goto('/metrics');
    await expect(page.locator('body')).toContainText('gratia_uptime_seconds');
    await expect(page.locator('body')).toContainText('gratia_memory_alloc_bytes');
  });
});
