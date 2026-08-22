import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

async function embeddingLLMValue(page: import('@playwright/test').Page): Promise<string | null> {
  const emb = page.locator('#create-embedding-llm option:not([value=""])').first();
  return emb.getAttribute('value');
}

async function createFilesCollection(page: import('@playwright/test').Page, name: string) {
  await page.goto('/knowledge');
  await page.getByTestId('knowledge-new').click();
  await page.locator('#create-source').selectOption('files');
  await page.locator('#create-name').fill(name);
  const embVal = await embeddingLLMValue(page);
  if (!embVal) {
    test.skip(true, 'No embedding LLM configured');
  }
  await page.locator('#create-embedding-llm').selectOption(embVal!);
  await page.getByTestId('create-submit').click();
  await page.waitForLoadState('networkidle');
}

test.describe('Knowledge detail (files)', () => {
  test('detail modal shows documents table and pagination controls', async ({ page }) => {
    const name = 'e2e-detail-docs-' + Date.now();
    await createFilesCollection(page, name);

    await page.locator(`[data-knowledge-name="${name}"]`).click();
    await expect(page.locator('#detailModal')).toBeVisible();
    await expect(page.locator('#detail-documents-section')).toBeVisible();
    await expect(page.locator('#detail-docs')).toBeVisible();
    await expect(page.locator('#detail-doc-prev')).toBeVisible();
    await expect(page.locator('#detail-doc-next')).toBeVisible();
    await expect(page.getByTestId('knowledge-reindex')).toBeVisible();
    await expect(page.getByTestId('knowledge-edit')).toBeVisible();
  });

  test('reindex all opens confirm dialog and can cancel', async ({ page }) => {
    const name = 'e2e-detail-reindex-' + Date.now();
    await createFilesCollection(page, name);

    await page.locator(`[data-knowledge-name="${name}"]`).click();
    await expect(page.locator('#detailModal')).toBeVisible();
    await page.getByTestId('knowledge-reindex').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
  });
});

test.describe('Knowledge graph detail (nodes tab)', () => {
  test('nodes tab loads search and empty list without error', async ({ page }) => {
    const name = 'e2e-graph-nodes-' + Date.now();
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await page.locator('#create-source').selectOption('graph');
    await page.locator('#create-name').fill(name);
    await page.getByTestId('create-submit').click();
    await page.waitForLoadState('networkidle');

    await page.locator(`[data-knowledge-name="${name}"]`).click();
    await page.waitForLoadState('networkidle');
    await page.locator('button[data-graph-tab="nodes"]').click();
    await expect(page.locator('#detail-graph-node-search')).toBeVisible();
    await expect(page.locator('#detail-graph-nodes-body')).toBeVisible();
    await expect(page.locator('#detail-graph-nodes-body')).not.toContainText(/Could not load/i);
  });
});
