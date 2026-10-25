import { test, expect } from '@playwright/test';

test.describe('v2 discover overview', () => {
  test.use({storageState: 'e2e/.auth/user.json'});

  test('loads the discover overview hub', async ({ page }) => {
    await page.goto('/admin/discover/overview');
    await expect(page.getByTestId('v2-discover-corpus')).toBeVisible();
    await expect(page.getByTestId('v2-discover-refresh')).toBeVisible();
  });

  test('navigates from the Discover flyout to the overview', async ({ page }) => {
    await page.goto('/admin/');
    const nav = page.locator('nav[aria-label="Sections"]');
    await nav.getByRole('button', { name: 'Discover' }).hover();
    const flyout = nav.locator('.g2-flyout').filter({ has: page.getByRole('menuitem', { name: 'Knowledge' }) });
    await expect(flyout.getByRole('menuitem', { name: 'Overview', exact: true })).toBeVisible();
    await flyout.getByRole('menuitem', { name: 'Overview', exact: true }).click();
    await page.waitForURL('/admin/discover/overview/');
    await expect(page.getByTestId('v2-discover-refresh')).toBeVisible();
  });
});
