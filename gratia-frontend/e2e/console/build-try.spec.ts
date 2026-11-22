import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('contextual Try (playground retired)', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('Build rail has no Playground link', async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
    await expect(page.getByRole('link', { name: /^Playground$/i })).toHaveCount(0);
  });

  test('playground URL redirects agent deep-link to editor Try', async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible({ timeout: 15000 });
    await rows.first().getByTestId('v2-agents-edit').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    const id = new URL(page.url()).searchParams.get('id');
    expect(id).toBeTruthy();
    await page.goto('/admin/build/playground?agent=' + encodeURIComponent(id!));
    await page.waitForURL(new RegExp(`/admin/build/agents/edit/\\?id=${id}.*try=1`));
    await expect(page.getByTestId('v2-agent-edit-try-panel')).toBeVisible({ timeout: 15000 });
    await expect(page.getByTestId('v2-agent-edit-try-attach')).toBeVisible();
  });

  test('Models list shows Try for enabled chat models and opens drawer', async ({ page }) => {
    await page.goto('/admin/build/models');
    await ensureLocaleEn(page);
    const tryBtn = page.getByTestId('v2-models-try').first();
    test.skip(!(await tryBtn.count()), 'no enabled chat model');
    await tryBtn.click();
    await expect(page.getByTestId('v2-models-try-panel')).toBeVisible();
    await expect(page.getByTestId('v2-models-try-attach')).toBeVisible();
    await expect(page.getByTestId('v2-models-try-input')).toBeVisible();
  });

  test('agent list has no playground run button', async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-agents-run')).toHaveCount(0);
  });
});
