import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('operate runs advanced trace', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('runs page loads and opens shared Details dialog when a run exists', async ({ page }) => {
    await page.goto('/admin/operate/runs');
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-operate-runs-page')).toBeVisible();
    const detail = page.getByTestId('v2-operate-runs-detail').first();
    test.skip(!(await detail.count()), 'no agent runs yet');
    await detail.click();
    await expect(page.getByTestId('v2-run-trace-dialog')).toBeVisible();
    await expect(page.getByTestId('v2-run-trace-overview')).toBeVisible();
    await expect(page.getByTestId('v2-run-trace-tools')).toBeVisible();
    await expect(page.getByTestId('v2-run-trace-knowledge')).toBeVisible();
  });
});
