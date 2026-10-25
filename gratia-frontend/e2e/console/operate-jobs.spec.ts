import { test, expect } from '@playwright/test';

test.describe('v2 operate jobs', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/operate/jobs');
  });

  test('loads the jobs list and summary KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-jobs-table')).toBeVisible();
    await expect(page.getByTestId('v2-jobs-kpi-all')).toBeVisible();
    await expect(page.getByTestId('v2-jobs-refresh')).toBeVisible();
  });

  test('opens the args detail panel with pretty JSON', async ({ page }) => {
    const row = page.locator('tbody tr').first();
    if (await row.count()) {
      await row.locator('[data-testid="v2-jobs-detail"]').click();
      await expect(page.locator('.g2-pre').first()).toBeVisible();
    }
  });

  test('job kinds panel toggles and can open pause confirm', async ({ page }) => {
    await expect(page.getByTestId('v2-jobs-kinds-toggle')).toBeVisible();
    await page.getByTestId('v2-jobs-kinds-toggle').click();
    await expect(page.getByTestId('v2-jobs-kinds-panel')).toBeVisible();
    const pauseBtn = page.locator('[data-testid^="v2-jobs-kind-pause-"]').first();
    if (await pauseBtn.count()) {
      await pauseBtn.click();
      await expect(page.locator('#app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-cancel').click();
      await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    }
  });

  test('bulk bar appears on selection and cancel delete confirm', async ({ page }) => {
    const row = page.locator('[data-testid="v2-jobs-table"] tbody tr').first();
    if (!(await row.count())) {
      test.skip();
      return;
    }
    await row.locator('input.g2-checkbox').check();
    await expect(page.getByTestId('v2-jobs-bulk')).toBeVisible();
    await page.getByTestId('v2-jobs-bulk').getByRole('button', { name: /Delete selected/i }).click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
  });
});
