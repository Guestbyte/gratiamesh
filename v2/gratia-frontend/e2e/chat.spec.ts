import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Chat', () => {
  test('loads chat split layout', async ({ page }) => {
    await page.goto('/chat');
    await expect(page.getByTestId('nav-chat')).toBeVisible();
    await expect(page.locator('#chat-sessions, #session-list, .gm-thread-well, main').first()).toBeVisible();
  });
});
