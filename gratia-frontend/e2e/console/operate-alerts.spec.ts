import { test, expect } from '@playwright/test';

test.describe('v2 operate Alerts', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads the alerts inbox with KPIs and table or empty state', async ({ page }) => {
    await page.goto('/admin/operate/alerts');
    await expect(page.getByTestId('v2-alerts-help')).toBeVisible();
    await expect(page.getByTestId('v2-alerts-kpis')).toBeVisible();
    const panel = page.getByTestId('v2-alerts-firings-panel');
    await expect(panel.locator('[data-testid="v2-alerts-table"], .g2-empty').filter({ visible: true }).first()).toBeVisible({ timeout: 15000 });
  });

  test('opens the help modal and closes it', async ({ page }) => {
    await page.goto('/admin/operate/alerts');
    await page.getByTestId('v2-alerts-help').click();
    const dialog = page.locator('[data-testid="v2-alerts-help-modal"] .g2-dialog').filter({ visible: true });
    await expect(dialog).toBeVisible();
    await expect(dialog.locator('.g2-dialog__title')).toContainText(/Alerts|Alertas/i);
    await page.getByTestId('v2-alerts-help-close').click();
    await expect(dialog).toBeHidden();
  });

  test('open firing detail when a row is clicked', async ({ page }) => {
    await page.goto('/admin/operate/alerts');
    const row = page.locator('[data-testid="v2-alerts-table"] tbody tr').first();
    if (!(await row.count())) {
      test.skip();
      return;
    }
    await row.getByRole('button').first().click();
    await expect(page.getByTestId('v2-alerts-detail')).toBeVisible();
    await expect(page.locator('[data-testid="v2-alerts-detail"] .g2-code')).toBeVisible();
    await page.getByTestId('v2-alerts-close').click();
    await expect(page.getByTestId('v2-alerts-detail')).toBeHidden();
  });

  test('status KPI filters the table', async ({ page }) => {
    await page.goto('/admin/operate/alerts');
    const table = page.locator('[data-testid="v2-alerts-table"]');
    if (!(await table.count()) || !(await table.isVisible())) {
      test.skip();
      return;
    }
    const before = await table.locator('tbody tr').count();
    await page.getByTestId('v2-alerts-kpi-sent').click();
    const panel = page.getByTestId('v2-alerts-firings-panel');
    await expect(panel.locator('[data-testid="v2-alerts-table"], .g2-empty').filter({ visible: true }).first()).toBeVisible();
    const after = await table.locator('tbody tr').count();
    expect(after).toBeLessThanOrEqual(before);
  });

  test('bulk bar appears when selecting firings', async ({ page }) => {
    await page.goto('/admin/operate/alerts');
    const table = page.locator('[data-testid="v2-alerts-table"]');
    if (!(await table.count()) || !(await table.isVisible())) {
      test.skip();
      return;
    }
    const check = table.locator('tbody tr').first().locator('input[type="checkbox"]');
    if (!(await check.count())) {
      test.skip();
      return;
    }
    await check.click();
    await expect(page.getByTestId('v2-alerts-firings-bulk')).toBeVisible();
  });
});
