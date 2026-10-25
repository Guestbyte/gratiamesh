import { test, expect } from '@playwright/test';

test.describe('console login', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/login');
  });

  test('loads the login form', async ({ page }) => {
    await expect(page.getByTestId('v2-login-card')).toBeVisible({ timeout: 20000 });
    await expect(page.getByTestId('v2-login-email')).toBeVisible();
    await expect(page.getByTestId('v2-login-password')).toBeVisible();
    await expect(page.getByTestId('v2-login-submit')).toHaveText('Sign in');
    await expect(page.getByText(/Use the v1 admin/i)).toHaveCount(0);
  });

  test('rejects invalid credentials', async ({ page }) => {
    await expect(page.getByTestId('v2-login-card')).toBeVisible({ timeout: 20000 });
    await page.getByTestId('v2-login-email').fill('nobody@gratia.mesh');
    await page.getByTestId('v2-login-password').fill('wrong-password');
    await page.getByTestId('v2-login-submit').click();

    const error = page.getByTestId('v2-login-error');
    await expect(error).toBeVisible();
    await expect(error).toContainText(/Invalid credentials/i);
  });

  test('redirects to /admin/ after successful login', async ({ page }) => {
    await expect(page.getByTestId('v2-login-card')).toBeVisible({ timeout: 20000 });
    await page.getByTestId('v2-login-email').fill('root');
    await page.getByTestId('v2-login-password').fill('root');
    await page.getByTestId('v2-login-submit').click();

    await page.waitForURL(/\/admin\/(setup\/?)?$/);
    if (page.url().includes('/admin/setup')) {
      await expect(page.getByTestId('setup-shell')).toBeVisible();
    } else {
      await expect(page.getByTestId('v2-home-refresh')).toBeVisible();
    }
  });
});

test.describe('console login skip-form', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('redirects to console when a Gratia session already exists', async ({ page }) => {
    await page.goto('/admin/login');
    await page.waitForURL(/\/admin\/?$/, { timeout: 20000 });
    await expect(page.getByTestId('v2-home-refresh')).toBeVisible();
  });
});
