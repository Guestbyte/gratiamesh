import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 build playground (retired → redirect)', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('standalone playground redirects to agents', async ({ page }) => {
    await page.goto('/admin/build/playground');
    await page.waitForURL(/\/admin\/build\/agents\/?/);
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-agents-new')).toBeVisible();
  });
});
