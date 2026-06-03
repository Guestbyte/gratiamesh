import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('LLMs CRUD', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/llms');
  });

  test('loads LLMs page', async ({ page }) => {
    await expect(page.getByTestId('page-header')).toContainText('Language Models');
    await expect(page.getByTestId('llms-new')).toBeVisible();
  });

  test('edit modal shows test connection button', async ({ page }) => {
    await page.getByTestId('llms-new').click();
    await expect(page.getByTestId('llm-test-connection-btn')).toBeVisible();
    await page.getByRole('button', { name: 'Cancel' }).click();
  });

  test.skip('create and delete LLM', async ({ page }) => {
    const name = `e2e-llm-${Date.now()}`;

    await page.click('button:has-text("New LLM")');
    await page.fill('#llm-name', name);
    await page.selectOption('#llm-provider', 'openai');
    await page.fill('#llm-model-name', 'gpt-4o-mini');
    await page.check('#llm-enabled');

    const createPromise = page.waitForResponse(resp => resp.url().includes('/api/v1/llm') && resp.request().method() === 'POST');
    await page.click('#llmForm button[type="submit"]');
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();

    await expect(page.locator(`text=${name}`)).toBeVisible();

    page.on('dialog', dialog => dialog.accept());

    const row = page.locator('tr', { hasText: name });
    await row.locator('button:has-text("🗑")').click();

    await expect(page.locator(`text=${name}`)).toBeHidden({ timeout: 15000 });
  });
});
