import { test, expect } from '@playwright/test';

test.use({ storageState: { cookies: [], origins: [] } });

test.describe('Login page', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/login');
  });

  test('loads login form', async ({ page }) => {
    await expect(page.getByTestId('login-card')).toBeVisible();
    await expect(page.getByTestId('login-email')).toBeVisible();
    await expect(page.getByTestId('login-password')).toBeVisible();
    await expect(page.getByTestId('login-submit')).toHaveText('Sign in');
  });

  test('shows error on invalid credentials', async ({ page }) => {
    await page.getByTestId('login-email').fill('noexiste@gratia.mesh');
    await page.getByTestId('login-password').fill('wrongpassword');
    await page.getByTestId('login-submit').click();

    const errorEl = page.getByTestId('login-error');
    await expect(errorEl).toBeVisible();
    await expect(errorEl).toContainText(/Invalid credentials/i);
  });

  test('redirects to dashboard on success', async ({ page }) => {
    await page.getByTestId('login-email').fill('root');
    await page.getByTestId('login-password').fill('root');
    await page.getByTestId('login-submit').click();

    await page.waitForURL('/');
    await expect(page.locator('#stat-users')).toBeVisible();
  });
});
