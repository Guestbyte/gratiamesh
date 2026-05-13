import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Dashboard', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
  });

  test('loads KPI cards', async ({ page }) => {
    await expect(page.locator('#stat-users')).toBeVisible();
    await expect(page.locator('#stat-agents')).toBeVisible();
    await expect(page.locator('#stat-llms')).toBeVisible();
    await expect(page.locator('#stat-sessions')).toBeVisible();
  });

  test('health status becomes healthy', async ({ page }) => {
    const healthBadge = page.locator('#health-status');
    await expect(healthBadge).toBeVisible();
    await expect(healthBadge).toHaveText('Healthy', { timeout: 10000 });
  });

  test('navigation sidebar is present', async ({ page }) => {
    await expect(page.locator('nav')).toBeVisible();
    await expect(page.locator('nav a[href="/"]')).toContainText('Dashboard');
    await expect(page.locator('nav a[href="/agents"]')).toBeVisible();
    await expect(page.locator('nav a[href="/chat"]')).toBeVisible();
  });
});
