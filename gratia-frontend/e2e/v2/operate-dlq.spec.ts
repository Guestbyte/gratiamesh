import { test, expect } from '@playwright/test';

test.describe('v2 operate DLQ', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the failed jobs view', async ({ page }) => {
    await page.goto('/v2/operate/dlq');
    await expect(page.getByTestId('v2-dlq-table')).toBeVisible();
  });

  test('delete action asks sofiaConfirm and cancel keeps the row', async ({ page }) => {
    await page.goto('/v2/operate/dlq');
    const row = page.locator('[data-testid="v2-dlq-table"] tbody tr').first();
    if (!(await row.count())) {
      test.skip();
      return;
    }
    await row.getByTestId('v2-dlq-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    await expect(row).toBeVisible();
  });
});
