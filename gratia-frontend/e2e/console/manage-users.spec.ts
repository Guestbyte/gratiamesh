import { test, expect } from '@playwright/test';

test.describe('v2 manage users', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/manage/users');
  });

  test('loads the users table', async ({ page }) => {
    await expect(page.getByTestId('v2-users-new')).toBeVisible();
    await expect(page.getByTestId('v2-users-table')).toBeVisible();
    await expect(page.locator('tbody tr').first()).toBeVisible();
  });

  test('filters by search and role', async ({ page }) => {
    const search = page.getByTestId('v2-users-search');
    await search.fill('root');
    await expect(page.getByTestId('v2-users-table')).toContainText('root');
    await expect(page.locator('[data-testid="v2-users-table"] tbody tr').first()).toBeVisible();

    await search.fill('no-such-email-xyz');
    await expect(page.getByText('No users match the current filters.')).toBeVisible();
  });

  test('creates a user and shows it in the table', async ({ page }) => {
    const email = `v2-user-${Date.now()}@gratia.mesh`;

    await page.getByTestId('v2-users-new').click();
    await page.getByTestId('v2-users-form-name').fill('V2 User');
    await page.getByTestId('v2-users-form-email').fill(email);
    await page.getByTestId('v2-users-form-password').fill('test-pass-123');
    await page.getByTestId('v2-form-role-admin').check();

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/users') && r.request().method() === 'POST',
    );
    await page.getByRole('button', { name: 'Create' }).click();
    const createResp = await createPromise;
    // El 409 es aceptable si el email ya existe de una corrida pasada.
    expect(createResp.ok() || createResp.status() === 409).toBeTruthy();

    await expect(page.getByText(email)).toBeVisible();
  });

  test('regenerates an API key and shows it in the dialog', async ({ page }) => {
    const row = page.locator('tbody tr', { hasText: 'root' }).first();
    await row.getByTestId('v2-users-apikey').click();

    await expect(page.getByRole('dialog', { name: 'API key' })).toBeVisible();
    await expect(page.locator('.g2-code')).toContainText(/sl_/);
    const apiDialog = page.getByRole('dialog', { name: 'API key' });
    await apiDialog.locator('footer.g2-dialog__footer').getByRole('button', { name: 'Close' }).click();
    await expect(apiDialog).toBeHidden();
  });

  test('deletes a user via the confirm dialog', async ({ page }) => {
    const email = `v2-user-${Date.now()}@gratia.mesh`;
    await page.getByTestId('v2-users-new').click();
    await page.getByTestId('v2-users-form-name').fill('V2 To Delete');
    await page.getByTestId('v2-users-form-email').fill(email);
    await page.getByTestId('v2-users-form-password').fill('test-pass-123');
    await page.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(email)).toBeVisible();

    const row = page.locator('tbody tr', { hasText: email });
    await row.getByTestId('v2-users-delete').click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete user' });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Delete' }).click();

    await expect(page.locator('tbody tr', { hasText: email })).toBeHidden({ timeout: 15000 });
  });

  test('edit user shows usage activity panel', async ({ page }) => {
    const row = page.locator('tbody tr', { hasText: 'root' }).first();
    const usagePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/users/') && r.url().includes('/usage') && r.request().method() === 'GET',
    );
    await row.getByTestId('v2-users-edit').click();
    await expect(page.getByTestId('v2-users-usage')).toBeVisible();
    const usageResp = await usagePromise;
    expect(usageResp.ok()).toBeTruthy();
    await expect(page.getByTestId('v2-users-usage-req')).toBeVisible();
    await expect(page.getByTestId('v2-users-usage-table')).toBeVisible();
  });
});
