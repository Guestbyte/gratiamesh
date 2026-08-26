import { test, expect } from '@playwright/test';

test.describe('v2 operate overview', () => {
  test.use({storageState: 'e2e/.auth/user.json'});

  test('loads the operate overview hub', async ({ page }) => {
    await page.goto('/v2/operate/overview');
    await expect(page.getByTestId('v2-operate-health')).toBeVisible();
    await expect(page.getByTestId('v2-operate-jobs')).toBeVisible();
    await expect(page.getByTestId('v2-operate-refresh')).toBeVisible();
  });

  test('navigates from the Operate flyout to the overview', async ({ page }) => {
    await page.goto('/v2/');
    await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Operate' }).click();
    const flyout = page.locator('.g2-flyout');
    await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
    await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
    await page.waitForURL('/v2/operate/overview/');
    await expect(page.getByTestId('v2-operate-refresh')).toBeVisible();
  });

  test('left rail navigate between operate hubs including Failed jobs', async ({ page }) => {
    await page.goto('/v2/operate/overview');
    const rail = page.locator('.g2-rail');
    await rail.getByRole('link', { name: 'Metrics', exact: true }).click();
    await page.waitForURL('/v2/operate/metrics/');
    await expect(page.getByTestId('v2-metrics-refresh')).toBeVisible();
    await rail.getByRole('link', { name: 'Autoscaling', exact: true }).click();
    await page.waitForURL('/v2/operate/autoscaling/');
    await expect(page.getByTestId('v2-autoscaling-summary')).toBeVisible();
    await rail.getByRole('link', { name: 'Failed jobs', exact: true }).click();
    await page.waitForURL('/v2/operate/dlq/');
    await expect(page.getByTestId('v2-dlq-table')).toBeVisible();
    await rail.getByRole('link', { name: 'Jobs', exact: true }).click();
    await page.waitForURL('/v2/operate/jobs/');
    await expect(page.getByTestId('v2-jobs-table')).toBeVisible();
  });
});
