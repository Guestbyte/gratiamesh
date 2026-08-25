import { test, expect } from '@playwright/test';

test.describe('v2 login', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test.beforeEach(async ({ page }) => {
    await page.goto('/v2/login');
  });

  test('loads the v2 login form', async ({ page }) => {
    await expect(page.getByTestId('v2-login-card')).toBeVisible();
    await expect(page.getByTestId('v2-login-email')).toBeVisible();
    await expect(page.getByTestId('v2-login-password')).toBeVisible();
    await expect(page.getByTestId('v2-login-submit')).toHaveText('Sign in');
    await expect(page.getByText('← Use the v1 admin')).toBeVisible();
  });

  test('rejects invalid credentials', async ({ page }) => {
    await page.getByTestId('v2-login-email').fill('nobody@gratia.mesh');
    await page.getByTestId('v2-login-password').fill('wrong-password');
    await page.getByTestId('v2-login-submit').click();

    const error = page.getByTestId('v2-login-error');
    await expect(error).toBeVisible();
    await expect(error).toContainText(/Invalid credentials/i);
  });

  test('redirects to /v2/ after successful login', async ({ page }) => {
    await page.getByTestId('v2-login-email').fill('root');
    await page.getByTestId('v2-login-password').fill('root');
    await page.getByTestId('v2-login-submit').click();

    await page.waitForURL('/v2/');
    await expect(page.getByTestId('v2-home-refresh')).toBeVisible();
  });
});
