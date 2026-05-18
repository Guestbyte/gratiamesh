import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Users CRUD', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/users');
  });

  test('loads users page', async ({ page }) => {
    await expect(page.getByTestId('page-header')).toContainText('Users');
    await expect(page.getByTestId('users-new')).toBeVisible();
  });

  test.skip('create, edit and delete user', async ({ page }) => {
    const email = `e2e-user-${Date.now()}@gratia.mesh`;

    await page.click('button:has-text("New User")');
    await page.fill('#email', email);
    await page.fill('#name', 'E2E User');
    await page.fill('#password', 'test-pass-123');

    const createPromise = page.waitForResponse(resp => resp.url().includes('/api/v1/auth/register') && resp.request().method() === 'POST');
    await page.click('#createForm button[type="submit"]');
    const createResp = await createPromise;
    if (!createResp.ok() && createResp.status() !== 409) {
      console.log('Create user failed:', createResp.status(), await createResp.text());
    }
    expect(createResp.ok() || createResp.status() === 409).toBeTruthy();

    await expect(page.locator(`text=${email}`)).toBeVisible();

    const row = page.locator('tr', { hasText: email });
    await row.locator('button:has-text("\u270E")').click();
    await expect(page.locator('#editModal')).toBeVisible();

    await page.fill('#edit_name', 'E2E Updated');
    await page.check('input[name="edit_role"][value="admin"]');
    await page.check('#edit_enabled');

    const editPromise = page.waitForResponse(resp => resp.url().includes('/api/v1/users') && resp.request().method() === 'PUT');
    await page.click('#editForm button[type="submit"]');
    const editResp = await editPromise;
    expect(editResp.ok()).toBeTruthy();

    await expect(page.locator('#editModal')).toBeHidden({ timeout: 15000 });
    await expect(page.locator('text=E2E Updated')).toBeVisible();
    await expect(page.locator('tr', { hasText: email }).locator('text=admin')).toBeVisible();

    const row2 = page.locator('tr', { hasText: 'E2E Updated' });
    await row2.locator('button:has-text("\uD83D\uDDD1")').click();
    await expect(page.locator('#confirmDialog')).toBeVisible();
    await page.click('#confirmOk');

    await expect(page.locator(`text=${email}`)).toBeHidden({ timeout: 15000 });
  });
});
