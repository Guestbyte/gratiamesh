import { test, expect } from '@playwright/test';

test.describe('v2 manage groups (RBAC P1)', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('lists groups and creates a group with roles', async ({ page }) => {
    await page.goto('/admin/manage/groups');
    await expect(page.getByTestId('v2-groups-new')).toBeVisible({ timeout: 20000 });
    await expect(page.getByTestId('v2-groups-recipes')).toContainText('eval.manage');

    const name = `e2e-builders-${Date.now()}`;
    await page.getByTestId('v2-groups-new').click();
    await expect(page.getByTestId('v2-groups-modal')).toBeVisible();
    await page.getByTestId('v2-groups-name').fill(name);
    await page.getByTestId('v2-groups-desc').fill('E2E group');

    const developer = page.getByTestId('v2-groups-roles').locator('label', { hasText: 'developer' });
    await developer.locator('input[type="checkbox"]').check();
    await expect(page.getByTestId('v2-groups-effective-perms')).toContainText('eval.manage');
    await expect(page.getByTestId('v2-groups-effective-perms')).toContainText('eval.read');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/rbac/groups') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-groups-save').click();
    const resp = await createPromise;
    expect(resp.ok()).toBeTruthy();

    await expect(page.getByTestId('v2-groups-table')).toContainText(name);

    // Cleanup
    const row = page.locator('tbody tr', { hasText: name });
    page.once('dialog', () => {}); // gmConfirm is app modal, not native
    await row.getByTestId('v2-groups-delete').click();
    await page.locator('#app-confirm-ok').click();
    await expect(page.locator('tbody tr', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });
});
