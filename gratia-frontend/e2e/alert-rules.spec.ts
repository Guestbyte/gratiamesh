import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Alert rules (unified Alerts page)', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/v2/operate/alerts?tab=rules');
  });

  test('loads alert rules tab with KPI cards and table', async ({ page }) => {
    await expect(page.locator('.g2-page__title')).toContainText(/Alerts/i);
    await expect(page.getByTestId('v2-alert-rules-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-alert-rules-table')).toBeVisible();

    // table is populated from /api/v1/alerts/rules
    await expect(page.locator('[data-testid="v2-alert-rules-table"] tbody tr').first()).toBeVisible({ timeout: 15000 });
    const rowCount = await page.locator('[data-testid="v2-alert-rules-table"] tbody tr').count();
    expect(rowCount).toBeGreaterThanOrEqual(5);

    // fixed known rules present
    await expect(page.getByTestId('v2-alert-rule-knowledge.reindex.failed')).toBeVisible();
    await expect(page.getByTestId('v2-alert-rule-auth.login.failed_burst')).toBeVisible();
  });

  test('toggles a rule and saves, then resets to defaults', async ({ page }) => {
    const row = page.getByTestId('v2-alert-rule-user.api_key.rotated');
    await expect(row).toBeVisible({ timeout: 15000 });

    const toggle = row.locator('label.g2-switch');
    const input = row.getByTestId('v2-alert-rule-user.api_key.rotated-enabled');
    const wasChecked = await input.isChecked();

    // flip (scroll into view first); after click the state must be !wasChecked
    await toggle.scrollIntoViewIfNeeded();
    await toggle.click();
    await expect(input).toBeChecked({ checked: !wasChecked });

    const savePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.getByTestId('v2-alert-rules-save').click();
    const saveRes = await savePromise;
    expect(saveRes.ok()).toBeTruthy();
    await expect(page.getByTestId('v2-alert-rules-saved')).toBeVisible();

    // reset to defaults
    await page.getByTestId('v2-alert-rules-reset').click();
    await expect(page.getByTestId('app-confirm-dialog')).toBeVisible();
    const resetRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.locator('#app-confirm-ok').click();
    const resetResp = await resetRes;
    expect(resetResp.ok()).toBeTruthy();
    await expect(page.getByTestId('v2-alert-rules-saved')).toBeVisible();
  });

  test('help modal opens and closes from the unified page', async ({ page }) => {
    await page.getByTestId('v2-alerts-help').click();
    await expect(page.getByTestId('v2-alerts-help-modal')).toBeVisible();
    await expect(page.getByTestId('v2-alerts-help-close')).toBeVisible();
    await page.getByTestId('v2-alerts-help-close').click();
    await expect(page.getByTestId('v2-alerts-help-modal')).toBeHidden();
  });

  test('legacy /v2/operate/alert-rules redirects to the rules tab', async ({ page }) => {
    await page.goto('/v2/operate/alert-rules');
    await expect(page).toHaveURL(/\/v2\/operate\/alerts\/?\?tab=rules/);
    await expect(page.getByTestId('v2-alert-rules-table')).toBeVisible({ timeout: 15000 });
  });
});