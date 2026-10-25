import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

// The admin-assistant widget gate is admin-only and depends on the platform
// assistant (gratia-assistant) being enabled with an LLM. This assumes the
// seed/dev environment has the assistant booted (platformassist.Ensure).
test.describe('v2 admin assistant widget', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('shows the floating assistant bubble for an admin', async ({ page }) => {
    await page.goto('/admin/');
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-assistant-fab')).toBeVisible();
  });

  test('opens the chat panel and renders header actions', async ({ page }) => {
    await page.goto('/admin/');
    await ensureLocaleEn(page);
    await page.getByTestId('v2-assistant-fab').click();
    await expect(page.getByTestId('v2-assistant-panel')).toBeVisible();
    await expect(page.getByTestId('v2-assistant-new')).toBeVisible();
    await expect(page.getByTestId('v2-assistant-close')).toBeVisible();
    await expect(page.getByTestId('v2-assistant-input')).toBeVisible();
  });

  test('closes the panel with the close button', async ({ page }) => {
    await page.goto('/admin/');
    await ensureLocaleEn(page);
    await page.getByTestId('v2-assistant-fab').click();
    await expect(page.getByTestId('v2-assistant-panel')).toBeVisible();
    await page.getByTestId('v2-assistant-close').click();
    await expect(page.getByTestId('v2-assistant-panel')).toBeHidden();
  });
});
