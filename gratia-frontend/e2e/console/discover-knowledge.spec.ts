import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

async function openNewCollection(page: import('@playwright/test').Page) {
  await page.getByTestId('v2-knowledge-new').click();
  await expect(page).toHaveURL(/\/admin\/discover\/knowledge\/edit\?id=new/);
  await expect(page.getByTestId('v2-knowledge-edit-page')).toBeVisible();
  await expect(page.getByTestId('v2-knowledge-form-name')).toBeVisible();
}

async function waitEditWorkspace(page: import('@playwright/test').Page) {
  await expect(page).toHaveURL(/\/admin\/discover\/knowledge\/edit\?id=/);
  await expect(page.getByTestId('v2-knowledge-edit-page')).toBeVisible({ timeout: 15000 });
  await expect(page.getByTestId('v2-knowledge-detail-modal')).toBeVisible({ timeout: 15000 });
}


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

  test('opens the new collection edit page', async ({ page }) => {
    await openNewCollection(page);
    await expect(page.getByTestId('v2-knowledge-form-slug')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-form-source')).toBeVisible();
    await page.getByTestId('v2-knowledge-form-name').fill('My Collection');
    await expect(page.getByTestId('v2-knowledge-form-slug')).toHaveValue('my-collection');
  });

  test('creates a graph collection and cancels delete via gmConfirm', async ({ page }) => {
    const name = `e2e-kn-${Date.now()}`;
    await openNewCollection(page);
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    // graph skips embedding_llm (files filter misses extra.gm.type embeddings in this env).
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();
    await waitEditWorkspace(page);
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
    await expect(page).toHaveURL(/\/admin\/discover\/knowledge\/?$/);
    await expect(page.getByTestId('v2-knowledge-page')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-name').filter({ hasText: name })).toHaveCount(0, { timeout: 15000 });
  });

  test('graph collection detail shows graph panel tabs', async ({ page }) => {    const name = `e2e-kn-graph-${Date.now()}`;
    await openNewCollection(page);
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await waitEditWorkspace(page);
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
    await openNewCollection(page);
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await waitEditWorkspace(page);

    // Certified catalog is a closed WordPress fold — open via TOC.
    await expect(page.getByTestId('v2-knowledge-catalog-panel')).toBeVisible();
    await page.getByTestId('v2-knowledge-toc-catalog').click();
    await expect(page.getByTestId('v2-knowledge-catalog-empty')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-catalog-empty')).toContainText(/data product|discovery|schema|certify/i);

    await page.getByTestId('v2-knowledge-detail-delete').click();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await delPromise).ok() || (await delPromise).status() === 204).toBeTruthy();
  });

  test('catalog schema drawer, certify, records CRUD, glossary publish', async ({ page }) => {
    const { execFileSync } = await import('node:child_process');
    const stamp = Date.now();
    const name = `e2e-kn-rec-${stamp}`;
    const createKn = await page.request.post('/api/v1/knowledge', {
      data: { name, source_type: 'graph', description: 'e2e records' },
    });
    expect(createKn.ok()).toBeTruthy();
    const kn = await createKn.json();
    const kid = kn.id as string;

    const dpName = `e2e_party_${stamp}`;
    const term = `e2e_term_${stamp}`;
    const schemaJson = JSON.stringify({
      version: 1,
      primary_key: ['external_key'],
      fields: [
        { name: 'party_name', type: 'text', description: 'Party' },
        { name: 'amount_eur', type: 'numeric' },
      ],
    });
    const qualityJson = JSON.stringify([
      {
        id: 'freshness_knowledge_24h',
        type: 'freshness',
        enabled: true,
        config: { max_age_hours: 24 },
        on_violation: 'warn',
      },
    ]);
    // Seed DP + glossary via SQL (no public create endpoint for catalog rows).
    const seedSQL = `WITH dp AS (
  INSERT INTO gratia.data_products (
    name, display_name, version, status, kind, owner_function, source_type,
    source_config, knowledge_id, quality_rules, attribute_schema, records_enabled
  ) VALUES (
    '${dpName}', 'E2E Party', '1.0.0', 'in_review', 'entity', 'e2e-ops', 'knowledge',
    '{}'::jsonb, '${kid}'::uuid, $q$${qualityJson}$q$::jsonb, $s$${schemaJson}$s$::jsonb, true
  ) RETURNING id
)
INSERT INTO gratia.knowledge_data_products (knowledge_id, data_product_id, materialize_on_reindex)
SELECT '${kid}'::uuid, id, false FROM dp;
INSERT INTO gratia.glossary (term, definition, knowledge_id, owner_function, status, synonyms)
VALUES ('${term}', 'E2E glossary', '${kid}'::uuid, 'e2e-ops', 'in_review', '{}');
`;
    execFileSync(
      'docker',
      ['exec', '-i', 'gratiamesh-postgres', 'psql', '-U', 'gratiamesh', '-d', 'gratiamesh', '-v', 'ON_ERROR_STOP=1'],
      { input: seedSQL, encoding: 'utf8' },
    );

    await page.goto('/admin/discover/knowledge');
    await ensureLocaleEn(page);
    await page.getByTestId('v2-knowledge-search').fill(name);
    await page.getByTestId('v2-knowledge-name').filter({ hasText: name }).first().click();
    await waitEditWorkspace(page);
    await page.getByTestId('v2-knowledge-toc-catalog').click();
    await expect(page.getByTestId('v2-knowledge-catalog-item')).toBeVisible({ timeout: 15000 });

    // Schema drawer
    await page.getByTestId('v2-knowledge-catalog-schema').click();
    await expect(page.getByTestId('v2-knowledge-catalog-schema-editor')).toBeVisible();
    await page.getByTestId('v2-knowledge-schema-records-enabled').check();
    await page.getByTestId('v2-knowledge-schema-add').click();
    await page.getByTestId('v2-knowledge-schema-field-name-2').fill('region');
    const schemaSave = page.waitForResponse(
      (r) => r.url().includes('/attribute-schema') && r.request().method() === 'PUT',
    );
    await page.getByTestId('v2-knowledge-schema-save').click();
    expect((await schemaSave).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-catalog-schema-editor')).toBeHidden();

    // More menu + certify
    await page.getByTestId('v2-knowledge-catalog-more').click();
    await expect(page.getByTestId('v2-knowledge-catalog-more-panel')).toBeVisible();
    await page.getByTestId('v2-knowledge-catalog-lineage').click();
    await expect(page.getByTestId('v2-knowledge-catalog-lineage-body')).toBeVisible();

    await page.getByTestId('v2-knowledge-catalog-certify').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const certifyPromise = page.waitForResponse(
      (r) => r.url().includes('/certify') && r.request().method() === 'POST',
    );
    await page.locator('#app-confirm-ok').click();
    const certifyResp = await certifyPromise;
    expect(certifyResp.ok()).toBeTruthy();
    const certifyBody = await certifyResp.json();
    expect(certifyBody.gate?.passed).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-catalog-gate')).toBeVisible();
    await expect(page.getByTestId('v2-knowledge-catalog-relation')).toBeVisible({ timeout: 10000 });

    // Records CRUD
    await page.getByTestId('v2-knowledge-catalog-records').click();
    await expect(page.getByTestId('v2-knowledge-catalog-records-panel')).toBeVisible();
    await page.getByTestId('v2-knowledge-records-new').click();
    await page.getByTestId('v2-knowledge-records-ek').fill(`party-${stamp}`);
    await page.getByTestId('v2-knowledge-records-field-party_name').fill('Acme');
    await page.getByTestId('v2-knowledge-records-field-amount_eur').fill('42');
    const upsert = page.waitForResponse(
      (r) => r.url().includes('/records') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-records-save').click();
    expect((await upsert).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-records-table')).toContainText('Acme');

    await page.getByTestId('v2-knowledge-records-edit').first().click();
    await page.getByTestId('v2-knowledge-records-field-party_name').fill('Acme Corp');
    const patch = page.waitForResponse(
      (r) => r.url().includes('/records/') && r.request().method() === 'PATCH',
    );
    await page.getByTestId('v2-knowledge-records-save').click();
    expect((await patch).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-records-table')).toContainText('Acme Corp');

    await page.getByTestId('v2-knowledge-records-delete').first().click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const delRec = page.waitForResponse(
      (r) => r.url().includes('/records/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await delRec).ok() || (await delRec).status() === 204).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-records-empty')).toBeVisible({ timeout: 10000 });

    // Glossary publish
    await expect(page.getByTestId('v2-knowledge-glossary-item')).toBeVisible();
    await page.getByTestId('v2-knowledge-glossary-publish').click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const pub = page.waitForResponse(
      (r) => r.url().includes('/glossary/') && r.url().includes('/publish') && r.request().method() === 'POST',
    );
    const catalogReload = page.waitForResponse(
      (r) => r.url().includes(`/api/v1/knowledge/${kid}/catalog`) && r.request().method() === 'GET',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await pub).ok()).toBeTruthy();
    expect((await catalogReload).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-knowledge-glossary-item')).toContainText(/production/i);
    await expect(page.getByTestId('v2-knowledge-glossary-publish')).toBeHidden();

    await page.getByTestId('v2-knowledge-detail-delete').click();
    const delKn = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    expect((await delKn).ok() || (await delKn).status() === 204).toBeTruthy();
  });

  test('adds a graph node and persists extraction settings', async ({ page }) => {
    const name = `e2e-kn-node-${Date.now()}`;
    await openNewCollection(page);
    await page.getByTestId('v2-knowledge-form-name').fill(name);
    await page.getByTestId('v2-knowledge-form-source').selectOption('graph');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/knowledge') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-knowledge-form-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    await waitEditWorkspace(page);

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
