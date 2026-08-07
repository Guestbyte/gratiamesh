import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Dashboard', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
  });

  test('loads KPI cards', async ({ page }) => {
    await expect(page.locator('#kpi-users')).toBeVisible();
    await expect(page.locator('#kpi-agents')).toBeVisible();
    await expect(page.locator('#kpi-llms')).toBeVisible();
    await expect(page.locator('#kpi-sessions')).toBeVisible();
    await expect(page.locator('#kpi-chat-requests')).toBeVisible();
    await expect(page.locator('#kpi-chat-tokens')).toBeVisible();
  });

  test('navigation sidebar is present', async ({ page }) => {
    await expect(page.locator('nav')).toBeVisible();
    await expect(page.locator('nav a[href="/"]')).toContainText('Dashboard');
    await expect(page.locator('nav a[href="/agents"]')).toBeVisible();
    await expect(page.locator('nav a[href="/playground"]')).toBeVisible();
  });
});
