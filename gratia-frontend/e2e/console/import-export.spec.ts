import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Import / Export (v2 manage)', () => {
  test('page loads with tabs and export start button', async ({ page }) => {
    await page.goto('/v2/manage/import-export/');

    await expect(page.getByTestId('v2-ie-title')).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId('v2-ie-tab-export')).toBeVisible();
    await expect(page.getByTestId('v2-ie-tab-import')).toBeVisible();
    await expect(page.getByTestId('v2-ie-tab-history')).toBeVisible();
    await expect(page.getByTestId('v2-ie-tab-schedules')).toBeVisible();

    await expect(page.getByTestId('v2-ie-export-panel')).toBeVisible();
    await expect(page.getByTestId('v2-ie-export-start')).toBeVisible();
    await expect(page.getByTestId('v2-ie-export-start')).toBeEnabled();

    await page.getByTestId('v2-ie-tab-import').click();
    await expect(page.getByTestId('v2-ie-import-panel')).toBeVisible();
    await expect(page.getByTestId('v2-ie-import-run')).toBeVisible();

    await page.getByTestId('v2-ie-tab-history').click();
    await expect(page.getByTestId('v2-ie-history-panel')).toBeVisible();

    await page.getByTestId('v2-ie-tab-schedules').click();
    await expect(page.getByTestId('v2-ie-schedules-panel')).toBeVisible();
  });
});
