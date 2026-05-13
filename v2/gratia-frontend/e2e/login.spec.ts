import { test, expect } from '@playwright/test';

test.describe('Login page', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/login');
  });

  test('loads login form', async ({ page }) => {
    await expect(page.locator('h1')).toHaveText('GratiaMesh');
    await expect(page.locator('#loginForm')).toBeVisible();
    await expect(page.locator('#email')).toBeVisible();
    await expect(page.locator('#password')).toBeVisible();
    await expect(page.locator('button[type="submit"]')).toHaveText('Sign in');
  });

  test('shows error on invalid credentials', async ({ page }) => {
    await page.fill('#email', 'noexiste@gratia.mesh');
    await page.fill('#password', 'wrongpassword');
    await page.click('button[type="submit"]');

    const errorEl = page.locator('#error');
    await expect(errorEl).not.toHaveClass(/hidden/);
    await expect(errorEl).toContainText(/Invalid credentials/);
  });

  test('redirects to dashboard on success', async ({ page }) => {
    await page.fill('#email', 'playwright@gratia.mesh');
    await page.fill('#password', 'e2e-test-pass-123');
    await page.click('button[type="submit"]');

    await page.waitForURL('/');
    await expect(page.locator('#stat-users')).toBeVisible();
  });
});
