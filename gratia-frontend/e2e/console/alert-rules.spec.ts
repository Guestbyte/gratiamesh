import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Alert rules (unified Alerts page)', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/operate/alerts?tab=rules');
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

  test('defaults are opt-in (disabled) after reset', async ({ page }) => {
    await expect(page.locator('[data-testid="v2-alert-rules-table"] tbody tr').first()).toBeVisible({ timeout: 15000 });

    await page.getByTestId('v2-alert-rules-reset').click();
    await expect(page.getByTestId('app-confirm-dialog')).toBeVisible();
    const resetRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await resetRes).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-alert-rules-saved')).toBeVisible();

    const input = page.getByTestId('v2-alert-rule-user.api_key.rotated-enabled');
    await expect(input).not.toBeChecked();
    await expect(page.getByTestId('v2-alert-rule-auth.login.failed_burst-enabled')).not.toBeChecked();
  });

  test('toggles a rule and saves, then resets to defaults', async ({ page }) => {
    const row = page.getByTestId('v2-alert-rule-user.api_key.rotated');
    await expect(row).toBeVisible({ timeout: 15000 });

    const toggle = row.locator('label.g2-switch');
    const input = row.getByTestId('v2-alert-rule-user.api_key.rotated-enabled');

    // ensure starting from off (opt-in default)
    if (await input.isChecked()) {
      await toggle.scrollIntoViewIfNeeded();
      await toggle.click();
      await expect(input).not.toBeChecked();
    }

    await toggle.scrollIntoViewIfNeeded();
    await toggle.click();
    await expect(input).toBeChecked();

    const savePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.getByTestId('v2-alert-rules-save').click();
    const saveRes = await savePromise;
    expect(saveRes.ok()).toBeTruthy();
    await expect(page.getByTestId('v2-alert-rules-saved')).toBeVisible();

    // reset to defaults (all off)
    await page.getByTestId('v2-alert-rules-reset').click();
    await expect(page.getByTestId('app-confirm-dialog')).toBeVisible();
    const resetRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.locator('#app-confirm-ok').click();
    const resetResp = await resetRes;
    expect(resetResp.ok()).toBeTruthy();
    await expect(page.getByTestId('v2-alert-rules-saved')).toBeVisible();
    await expect(input).not.toBeChecked();
  });

  test('KPI off filter and bulk enable selection', async ({ page }) => {
    await expect(page.locator('[data-testid="v2-alert-rules-table"] tbody tr').first()).toBeVisible({ timeout: 15000 });

    // Ensure a known disabled row is visible via Off KPI (after reset defaults).
    await page.getByTestId('v2-alert-rules-reset').click();
    await expect(page.getByTestId('app-confirm-dialog')).toBeVisible();
    const resetRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await resetRes).ok()).toBeTruthy();

    await page.getByTestId('v2-alert-rules-kpi-off').click();
    await expect(page.getByTestId('v2-alert-rule-user.api_key.rotated')).toBeVisible();
    await page.getByTestId('v2-alert-rule-user.api_key.rotated-check').click();
    await expect(page.getByTestId('v2-alert-rules-bulk')).toBeVisible();
    await page.getByTestId('v2-alert-rules-bulk-enable').click();
    // Enabling removes the row from the "off" filter — switch to On to assert.
    await page.getByTestId('v2-alert-rules-kpi-on').click();
    await expect(page.getByTestId('v2-alert-rule-user.api_key.rotated-enabled')).toBeChecked();
    await expect(page.getByTestId('v2-alert-rules-unsaved')).toBeVisible();
  });

  test('help modal opens and closes from the unified page', async ({ page }) => {
    await page.getByTestId('v2-alerts-help').click();
    await expect(page.getByTestId('v2-alerts-help-modal')).toBeVisible();
    await expect(page.getByTestId('v2-alerts-help-close')).toBeVisible();
    await page.getByTestId('v2-alerts-help-close').click();
    await expect(page.getByTestId('v2-alerts-help-modal')).toBeHidden();
  });

  test('legacy /admin/operate/alert-rules redirects to the rules tab', async ({ page }) => {
    await page.goto('/admin/operate/alert-rules');
    await expect(page).toHaveURL(/\/admin\/operate\/alerts\/?\?tab=rules/);
    await expect(page.getByTestId('v2-alert-rules-table')).toBeVisible({ timeout: 15000 });
  });
});
