import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Admin sandboxes', () => {
  test('Sandboxes page loads with tabs and filters', async ({ page }) => {
    await page.goto('/admin/sandboxes');
    await expect(page.getByTestId('page-header')).toContainText('MCP Sandboxes');
    await expect(page.locator('[data-sb-tab-btn="sandboxes"]')).toBeVisible();
    await expect(page.locator('[data-sb-tab-btn="invocations"]')).toBeVisible();
    await expect(page.locator('[data-sb-filter="name"]')).toBeVisible();
    await expect(page.locator('[data-sb-filter="status"]')).toBeVisible();
    await expect(page.locator('#sandboxes-list')).toBeVisible();
  });

  test('Invocations tab shows MCP server filter', async ({ page }) => {
    await page.goto('/admin/sandboxes');
    await page.locator('[data-sb-tab-btn="invocations"]').click();
    await expect(page.locator('[data-inv-filter="sandbox"]')).toBeVisible();
    await expect(page.locator('[data-inv-filter="tool"]')).toBeVisible();
    await expect(page.locator('#invocations-list')).toBeVisible();
  });

  test('New sandbox modal opens', async ({ page }) => {
    await page.goto('/admin/sandboxes');
    await page.locator('#sb-new-btn').click();
    await expect(page.locator('#sandboxModal')).toBeVisible();
    await expect(page.locator('#sb_name')).toBeVisible();
    await expect(page.locator('#sb_script_policy')).toBeVisible();
    await expect(page.locator('#sb_egress')).toBeVisible();
    await expect(page.locator('#sb_script_policy')).toHaveValue('standard');
    await expect(page.locator('#sb_egress')).toHaveValue('internal');
    await page.locator('#sandboxModal [data-modal-close]').first().click();
  });
});
