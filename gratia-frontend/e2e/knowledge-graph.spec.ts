import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Knowledge graph', () => {
  test('create graph collection without embedding', async ({ page }) => {
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await page.locator('#create-source').selectOption('graph');
    await expect(page.locator('#create-graph-fields')).toBeVisible();
    await expect(page.locator('#create-embedding-wrap')).toBeHidden();

    const name = 'e2e-graph-' + Date.now();
    await page.locator('#create-name').fill(name);
    await page.locator('#create-graph-schema-hint').fill('Person -[works_at]-> Company');
    const submit = page.locator('#create-submit-btn');
    await expect(submit).toBeEnabled();
    await submit.click();

    await expect(page.locator('#detailModal')).toBeVisible({ timeout: 15000 });
    await expect(page.locator('#detail-source')).toContainText('Graph');
    await expect(page.locator('#detail-graph-panel')).toBeVisible();
    await expect(page.locator('#detail-documents-section')).toBeHidden();
  });

  test('add node in graph detail', async ({ page }) => {
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await page.locator('#create-source').selectOption('graph');
    const name = 'e2e-graph-nodes-' + Date.now();
    await page.locator('#create-name').fill(name);
    await page.locator('#create-submit-btn').click();
    await expect(page.locator('#detailModal')).toBeVisible({ timeout: 15000 });

    await page.locator('button:has-text("Add node")').click();
    await expect(page.locator('#detail-graph-add-node')).toBeVisible();
    await page.locator('#detail-graph-new-name').fill('E2ENode');
    await page.locator('#detail-graph-add-node button:has-text("Create")').click();

    await expect(page.locator('#detail-graph-nodes-body')).toContainText('E2ENode', { timeout: 10000 });
  });
});
