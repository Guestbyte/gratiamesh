import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 build playground', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/playground');
    await ensureLocaleEn(page);
  });

  test('loads the playground shell with target selector', async ({ page }) => {
    await expect(page.getByTestId('v2-playground-target')).toBeVisible();
    await expect(page.getByTestId('v2-playground-new')).toBeVisible();
    await expect(page.getByTestId('v2-playground-target')).toBeEnabled();
    await expect(page.getByTestId('v2-playground-new')).toContainText(/New conversation/i);
  });

  test('attach control is present after starting a conversation', async ({ page }) => {
    const target = page.getByTestId('v2-playground-target');
    const options = target.locator('option:not([value=""])');
    await expect(options.first()).toBeAttached({ timeout: 15000 });
    const value = await options.first().getAttribute('value');
    if (!value) test.skip();
    await target.selectOption(value!);
    const startPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/playground/sessions') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-playground-new').click();
    expect((await startPromise).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-playground-input')).toBeVisible({ timeout: 15000 });
    await expect(page.getByTestId('v2-playground-attach')).toBeVisible();
    await expect(page.getByTestId('v2-playground-file-input')).toBeAttached();
  });

  test('starts a conversation and cancels delete via gmConfirm', async ({ page }) => {
    const target = page.getByTestId('v2-playground-target');
    const options = target.locator('option:not([value=""])');
    await expect(options.first()).toBeAttached({ timeout: 15000 });
    const value = await options.first().getAttribute('value');
    if (!value) test.skip();
    await target.selectOption(value!);

    const startPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/playground/sessions') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-playground-new').click();
    const startResp = await startPromise;
    expect(startResp.ok()).toBeTruthy();

    const session = page.getByTestId('v2-playground-session').first();
    await expect(session).toBeVisible({ timeout: 15000 });
    await expect(page.getByTestId('v2-playground-input')).toBeVisible();
    await expect(page.getByTestId('v2-playground-send')).toBeVisible();

    await session.getByTestId('v2-playground-session-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    await expect(session).toBeVisible();

    // Cleanup
    await session.getByTestId('v2-playground-session-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-ok').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
  });

  test('locale toggle switches playground chrome to Spanish', async ({ page }) => {
    await expect(page.getByTestId('v2-playground-new')).toContainText(/New conversation/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
    await expect(page.getByTestId('v2-playground-new')).toContainText(/Nueva conversaci[oó]n/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
  });

  test('preselects agent from ?agent= deep link', async ({ page }) => {
    const agentId = await page.evaluate(async () => {
      const res = await fetch('/api/v1/agents', { credentials: 'include' });
      const rows = res.ok ? await res.json() : [];
      return Array.isArray(rows) && rows[0]?.id ? String(rows[0].id) : '';
    });
    if (!agentId) test.skip();
    await page.goto('/admin/build/playground?agent=' + encodeURIComponent(agentId));
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-playground-target')).toHaveValue('agent:' + agentId, {
      timeout: 15000,
    });
  });
});
