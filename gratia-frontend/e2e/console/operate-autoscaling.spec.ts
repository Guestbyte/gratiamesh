import { test, expect } from '@playwright/test';

test.describe('v2 operate autoscaling', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the autoscaling events view', async ({ page }) => {
    await page.goto('/admin/operate/autoscaling');
    await expect(page.getByTestId('v2-autoscaling-summary')).toBeVisible();
    await expect(page.getByTestId('v2-autoscaling-refresh')).toBeVisible();
    // Table or empty state after load
    await expect.poll(async () => {
      const table = await page.getByTestId('v2-autoscaling-table').isVisible();
      const empty = await page.locator('.g2-table-wrap p.g2-empty').isVisible();
      return table || empty;
    }).toBe(true);
  });
});
