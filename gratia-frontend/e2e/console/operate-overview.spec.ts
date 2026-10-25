import { test, expect } from '@playwright/test';

test.describe('v2 operate overview', () => {
  test.use({storageState: 'e2e/.auth/user.json'});

  test('loads the operate overview hub', async ({ page }) => {
    await page.goto('/admin/operate/overview');
    await expect(page.getByTestId('v2-operate-health')).toBeVisible();
    await expect(page.getByTestId('v2-operate-jobs')).toBeVisible();
    await expect(page.getByTestId('v2-operate-refresh')).toBeVisible();
  });

  test('navigates from the Operate flyout to the overview', async ({ page }) => {
    await page.goto('/admin/');
    await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Operate' }).click();
    const flyout = page.locator('.g2-flyout');
    await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
    await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
    await page.waitForURL('/admin/operate/overview/');
    await expect(page.getByTestId('v2-operate-refresh')).toBeVisible();
  });

  test('left rail navigate between operate hubs including Jobs', async ({ page }) => {
    await page.goto('/admin/operate/overview');
    const rail = page.locator('.g2-rail');
    await rail.getByRole('link', { name: 'Metrics', exact: true }).click();
    await page.waitForURL('/admin/operate/metrics/');
    await expect(page.getByTestId('v2-metrics-refresh')).toBeVisible();
    await rail.getByRole('link', { name: 'Autoscaling', exact: true }).click();
    await page.waitForURL('/admin/operate/autoscaling/');
    await expect(page.getByTestId('v2-autoscaling-summary')).toBeVisible();
    await rail.getByRole('link', { name: 'Jobs', exact: true }).click();
    await page.waitForURL('/admin/operate/jobs/');
    await expect(page.getByTestId('v2-jobs-table')).toBeVisible();
  });
});
