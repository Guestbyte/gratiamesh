import { test, expect } from '@playwright/test';

test.describe('End-user chat (/app)', () => {
  test('loads the chat shell for an authenticated user', async ({ page }) => {
    await page.goto('/app/');

    // The shell mounts inside the end-user layout (no admin rail).
    await expect(page.locator('#app-wrap')).toBeVisible();
    await expect(page.getByTestId('app-new-chat')).toBeVisible();
    await expect(page.getByTestId('app-input')).toBeVisible();
    await expect(page.getByTestId('app-send')).toBeVisible();
    await expect(page.getByTestId('app-attach')).toBeVisible();
  });

  test('switches to New chat / empty state and keeps composer', async ({ page }) => {
    await page.goto('/app/');

    await page.getByTestId('app-new-chat').click();

    // Empty state brand is visible and the composer stays ready.
    await expect(page.locator('.app-empty__brand')).toBeVisible();
    await expect(page.getByTestId('app-input')).toBeVisible();
  });

  test('profile menu shows settings and logout', async ({ page }) => {
    await page.goto('/app/');

    await page.getByTestId('app-profile').click();
    await expect(page.getByText('Settings & preferences')).toBeVisible();
    await expect(page.getByText('Log out')).toBeVisible();
  });
});