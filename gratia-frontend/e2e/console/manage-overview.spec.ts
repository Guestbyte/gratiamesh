import { test, expect } from '@playwright/test';

test.describe('v2 manage overview', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the manage overview hub', async ({ page }) => {
    await page.goto('/admin/manage/overview');
    await expect(page.getByTestId('v2-manage-access')).toBeVisible();
    await expect(page.getByTestId('v2-manage-refresh')).toBeVisible();
  });

  test('navigates from the Manage flyout to the overview', async ({ page }) => {
    await page.goto('/admin/');
    await page.locator('nav[aria-label="Sections"]').getByRole('button', { name: 'Manage' }).click();
    const flyout = page.locator('.g2-flyout');
    await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
    await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
    await page.waitForURL('/admin/manage/overview/');
    await expect(page.getByTestId('v2-manage-refresh')).toBeVisible();
  });
});
