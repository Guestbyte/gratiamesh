import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Knowledge', () => {
  test('loads knowledge page', async ({ page }) => {
    await page.goto('/knowledge');
    await expect(page.getByTestId('page-header')).toContainText('Knowledge');
    await expect(page.getByTestId('knowledge-upload')).toBeVisible();
  });
});
