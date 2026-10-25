import { test, expect } from '@playwright/test';

test.describe('v2 build data agents', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/data-agents');
  });

  test('loads the data agents page', async ({ page }) => {
    await expect(page.getByTestId('v2-data-agents-new')).toBeVisible();
    await expect(page.getByTestId('v2-data-agents-search')).toBeVisible();
  });

  test('opens the create form with LLM options', async ({ page }) => {
    await page.getByTestId('v2-data-agents-new').click();
    await expect(page.getByTestId('v2-data-agents-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-data-agents-form-source-type')).toBeVisible();
    await expect(page.getByTestId('v2-data-agents-form-llm')).toBeVisible();
    await expect
      .poll(async () => page.getByTestId('v2-data-agents-form-llm').locator('option').count())
      .toBeGreaterThan(0);
  });

  test('creates a data agent and deletes via gmConfirm', async ({ page }) => {
    const name = `e2e-da-${Date.now()}`;
    await page.getByTestId('v2-data-agents-new').click();
    await page.getByTestId('v2-data-agents-form-name').fill(name);
    await page.getByTestId('v2-data-agents-form-source-type').selectOption('parquet');
    await page.getByTestId('v2-data-agents-form-parquet-path').fill('/data-cache/e2e.parquet');
    const llm = page.getByTestId('v2-data-agents-form-llm');
    await expect
      .poll(async () => llm.locator('option').count(), { timeout: 15000 })
      .toBeGreaterThan(0);
    const llmOptions = llm.locator('option:not([value=""])');
    if ((await llmOptions.count()) === 0) {
      test.skip(true, 'No LLMs configured in this environment');
      return;
    }
    const llmVal = await llmOptions.first().getAttribute('value');
    if (!llmVal) {
      test.skip(true, 'No LLM option value');
      return;
    }
    await llm.selectOption(llmVal);

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/data-agents') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-data-agents-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 15000 });

    const row = page.locator('tbody tr', { hasText: name });
    await row.getByTestId('v2-data-agents-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible();

    await row.getByTestId('v2-data-agents-delete').click();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/data-agents/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });
});
