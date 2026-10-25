import { test, expect } from '@playwright/test';

test.describe('v2 build overview', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the build overview hub', async ({ page }) => {
    await page.goto('/admin/build/overview');
    await expect(page.getByTestId('v2-build-blocks')).toBeVisible();
    await expect(page.getByTestId('v2-build-refresh')).toBeVisible();
  });

  test('navigates from the Build flyout to the overview', async ({ page }) => {
    await page.goto('/admin/');
    await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Build' }).click();
    const flyout = page.locator('.g2-flyout');
    await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
    await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
    await page.waitForURL('/admin/build/overview/');
    await expect(page.getByTestId('v2-build-refresh')).toBeVisible();
  });

  test('left rail navigate from overview to models', async ({ page }) => {
    await page.goto('/admin/build/overview');
    const rail = page.locator('.g2-rail');
    await rail.getByRole('link', { name: 'Models', exact: true }).click();
    await page.waitForURL('/admin/build/models/');
    await expect(page.getByTestId('v2-models-new')).toBeVisible();
  });
});
