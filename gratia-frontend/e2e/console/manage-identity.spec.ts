import { test, expect } from '@playwright/test';

test.describe('v2 manage identity (OIDC)', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('lists identity page and creates then deletes a provider', async ({ page }) => {
    await page.goto('/admin/manage/identity');
    await expect(page.getByTestId('v2-identity-new')).toBeVisible({ timeout: 20000 });
    await expect(page.getByTestId('v2-identity-redirect')).toContainText('/api/v1/auth/oidc/callback');

    const slug = `e2e-idp-${Date.now().toString(36)}`;
    await page.getByTestId('v2-identity-new').click();
    await expect(page.getByTestId('v2-identity-modal')).toBeVisible();
    await page.getByTestId('v2-identity-name').fill(slug);
    await page.getByTestId('v2-identity-display').fill('E2E Keycloak');
    await page.getByTestId('v2-identity-issuer').fill('https://idp.example.test/realms/gratia');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByTestId('v2-identity-client-id').fill('gratiamesh');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByTestId('v2-identity-domains').fill('empresa.test');
    await expect(page.getByTestId('v2-identity-jit')).toBeChecked();
    await page.getByRole('button', { name: 'Next' }).click();

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/admin/oidc/providers') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-identity-save').click();
    const created = await createPromise;
    expect(created.ok()).toBeTruthy();

    await expect(page.getByTestId('v2-identity-table')).toContainText(slug);

    const row = page.locator('tbody tr', { hasText: slug });
    await row.getByTestId('v2-identity-delete').click();
    await page.locator('#app-confirm-ok').click();
    await expect(page.locator('tbody tr', { hasText: slug })).toHaveCount(0, { timeout: 15000 });
  });
});
