import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 discover knowledge', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/discover/knowledge');
    await ensureLocaleEn(page);
  });

  test('loads the knowledge table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-knowledge-new')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-search')).toBeVisible();
  });

  test('opens the new collection modal', async ({ page }) => {
    await page.getByTestId('v2-knowledge-new').click();
    await expect(page.getByTestId('v2-knowledge-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-form-slug')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-form-source')).toBeVisible();
    await page.getByTestId('v2-knowledge-form-name').fill('My Collection');
    await expect(page.getByTestId('v2-knowledge-form-slug')).toHaveValue('my-collection');
  });

  test('creates a graph collection and cancels delete via gmConfirm', async ({ page }) => {
    const name = `e2e-kn-${Date.now()}`;
    await page.getByTestId('v2-knowledge-new').click();
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    // graph skips embedding_llm (files filter misses extra.gm.type embeddings in this env).
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();
    // Create opens the detail overlay — delete from there (or close first).
    await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible({ timeout: 15000 });
    await page.getByTestId('v2-knowledge-detail-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible();

    await page.getByTestId('v2-knowledge-detail-delete').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeHidden();
    await expect(page.getByTestId('v2-knowledge-name').filter({ hasText: name })).toHaveCount(0, { timeout: 15000 });
  });

  test('graph collection detail shows graph panel tabs', async ({ page }) => {    const name = `e2e-kn-graph-${Date.now()}`;
    await page.getByTestId('v2-knowledge-new').click();
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible({ timeout: 15000 });
    await expect(page.getByTestId('v2-knowledge-graph-panel')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-graph-tab-nodes')).toBeVisible();
    await page.getByTestId('v2-knowledge-graph-tab-edges').click();
    await expect(page.getByTestId('v2-knowledge-graph-edges')).toBeVisible();
    await page.getByTestId('v2-knowledge-graph-tab-mutations').click();
    await expect(page.getByTestId('v2-knowledge-graph-mutations')).toBeVisible();
    await page.getByTestId('v2-knowledge-graph-tab-view').click();
    await expect(page.getByTestId('v2-knowledge-graph-view')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-graph-canvas')).toBeVisible();
    await page.getByTestId('v2-knowledge-graph-tab-settings').click();
    await expect(page.getByTestId('v2-knowledge-graph-settings')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-graph-write-enabled')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-extraction-prompt')).toBeVisible();

    await page.getByTestId('v2-knowledge-detail-delete').click();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
  });

  test('catalog panel renders on detail with empty state', async ({ page }) => {
    const name = `e2e-kn-cat-${Date.now()}`;
    await page.getByTestId('v2-knowledge-new').click();
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible({ timeout: 15000 });

    // Certified catalog panel (data contracts) is present for any detail.
    await expect(page.getByTestId('v2-knowledge-catalog-panel')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-catalog-empty')).toBeVisible();

    await page.getByTestId('v2-knowledge-detail-delete').click();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await delPromise).ok() || (await delPromise).status() === 204).toBeTruthy();
  });

  test('adds a graph node and persists extraction settings', async ({ page }) => {
    const name = `e2e-kn-node-${Date.now()}`;
    await page.getByTestId('v2-knowledge-new').click();
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible({ timeout: 15000 });

    await page.getByTestId('v2-knowledge-graph-add-node').click();
    await expect(page.getByTestId('v2-knowledge-graph-add-node-form')).toBeVisible();
    await page.getByTestId('v2-knowledge-graph-node-name').fill('E2ENode');
    await page.getByTestId('v2-knowledge-graph-node-label').fill('Entity');
    const nodePromise = page.waitForResponse(
      (r) => r.url().includes('/graph/nodes') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-graph-node-save').click();
    expect((await nodePromise).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-graph-nodes-table')).toContainText('E2ENode', {
      timeout: 10000,
    });

    await page.getByTestId('v2-knowledge-graph-tab-settings').click();
    await expect(page.getByTestId('v2-knowledge-extraction-prompt')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-extraction-shaped')).toBeVisible();
    await page.getByTestId('v2-knowledge-extraction-shaped').check();
    await page.getByTestId('v2-knowledge-extraction-entities').fill('Person, Organization');
    await page.getByTestId('v2-knowledge-extraction-rels').fill('works_at, related_to');
    const saveExt = page.waitForResponse(
      (r) => r.url().includes('/graph/extraction-config') && r.request().method() === 'PUT',
    );
    await page.getByTestId('v2-knowledge-extraction-save').click();
    expect((await saveExt).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-extraction-msg')).toContainText(/saved|guardad/i);

    await page.getByTestId('v2-knowledge-extraction-reload').click();
    await expect(page.getByTestId('v2-knowledge-extraction-entities')).toHaveValue(/Person/);
    await expect(page.getByTestId('v2-knowledge-extraction-shaped')).toBeChecked();
    await page.getByTestId('v2-knowledge-detail-delete').click();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
  });

  test('left rail navigate from overview to knowledge', async ({ page }) => {
    await page.goto('/admin/discover/overview');
    const rail = page.locator('.g2-rail');
    await rail.getByRole('link', { name: 'Knowledge', exact: true }).click();
    await page.waitForURL('/admin/discover/knowledge/');
    await expect(page.getByTestId('v2-knowledge-new')).toBeVisible();
  });
});
