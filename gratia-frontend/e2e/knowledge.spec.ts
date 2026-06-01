import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Knowledge', () => {
  test('loads knowledge page', async ({ page }) => {
    await page.goto('/knowledge');
    await expect(page.getByTestId('page-header')).toContainText('Knowledge');
    await expect(page.getByTestId('knowledge-new')).toBeVisible();
  });

  test('create modal requires source selection', async ({ page }) => {
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await expect(page.locator('#createModal')).toBeVisible();
    const submit = page.locator('#create-submit-btn');
    await expect(submit).toBeDisabled();
    await page.locator('#create-source').selectOption('files');
    await page.locator('#create-name').fill('e2e-files-' + Date.now());
    const emb = page.locator('#create-embedding-llm option:not([value=""])').first();
    const embVal = await emb.getAttribute('value');
    if (!embVal) {
      test.skip(true, 'No embedding LLM configured');
    }
    await page.locator('#create-embedding-llm').selectOption(embVal!);
    await expect(submit).toBeEnabled();
  });

  test('s3 create flow shows probe before submit', async ({ page }) => {
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await page.locator('#create-source').selectOption('s3');
    await expect(page.locator('#create-s3-fields')).toBeVisible();
    await page.locator('#create-name').fill('e2e-s3-' + Date.now());
    const emb = page.locator('#create-embedding-llm option:not([value=""])').first();
    const embVal = await emb.getAttribute('value');
    if (!embVal) {
      test.skip(true, 'No embedding LLM configured');
    }
    await page.locator('#create-embedding-llm').selectOption(embVal!);
    const submit = page.locator('#create-submit-btn');
    await expect(submit).toBeDisabled();
    await page.locator('#create-s3-prefix').fill('e2e-test-prefix/');
    await page.locator('#create-s3-probe-btn').click();
    await expect(page.locator('#create-s3-probe-status')).not.toHaveText('', { timeout: 15000 });
    const status = await page.locator('#create-s3-probe-status').textContent();
    if (status && /failed|error/i.test(status)) {
      test.skip(true, 'S3 probe not available in this environment: ' + status);
    }
    await expect(submit).toBeEnabled();
  });
});
