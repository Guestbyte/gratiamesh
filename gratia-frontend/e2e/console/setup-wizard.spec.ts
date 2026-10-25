import { test, expect } from '@playwright/test';

test.describe('first-run wizard', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('admin entry lands on setup while it is required', async ({ page }) => {
    await page.goto('/admin/login');
    await expect(page.getByTestId('v2-login-card')).toBeVisible({ timeout: 20000 });
    await page.getByTestId('v2-login-email').fill('root');
    await page.getByTestId('v2-login-password').fill('root');
    await page.getByTestId('v2-login-submit').click();

    await page.waitForURL(/\/admin\//);
    if (!page.url().includes('/admin/setup')) {
      test.skip(true, 'this database already completed setup');
    }
    await expect(page.getByTestId('setup-shell')).toBeVisible();
    const gate = page.getByTestId('setup-health').or(page.getByTestId('setup-password')).or(page.getByTestId('setup-model'));
    await expect(gate).toBeVisible();
  });
});
