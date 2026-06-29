import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

// Fase 4 (T4.7): end-to-end coverage for the new graph view +
// extraction-config tabs. These tests assume the standard dev stack
// (Postgres + gratiamesh + frontend) is running. They follow the
// patterns of the existing knowledge-graph.spec.ts: create a graph
// collection, exercise the new tabs, assert no fatal errors.

test.describe('Knowledge graph (Fase 4)', () => {
  test('graph collection shows the 5 tabs (nodes, edges, graph view, settings, mutations)', async ({ page }) => {
    const name = 'e2e-fase4-' + Date.now();
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await page.locator('#create-source').selectOption('graph');
    await page.locator('#create-name').fill(name);
    await page.locator('#create-graph-schema-hint').fill('Person -[works_at]-> Company');
    await page.getByTestId('create-submit').click();
    await page.waitForLoadState('networkidle');

    // Open the new collection.
    await page.locator(`[data-knowledge-name="${name}"]`).click();
    await page.waitForLoadState('networkidle');

    // All 5 tab buttons present.
    for (const tab of ['nodes', 'edges', 'graphview', 'settings', 'mutations']) {
      await expect(page.locator(`button[data-graph-tab="${tab}"]`)).toBeVisible();
    }

    // Switch to graphview: canvas appears, stats line shows nodes/edges count.
    await page.locator('button[data-graph-tab="graphview"]').click();
    await expect(page.locator('#detail-graph-canvas')).toBeVisible();
    await expect(page.locator('#detail-graph-render-stats')).toBeVisible();

    // Switch to settings: prompt textarea + chips present.
    await page.locator('button[data-graph-tab="settings"]').click();
    await expect(page.locator('#extraction-prompt')).toBeVisible();
    await expect(page.locator('#extraction-entity-types')).toBeVisible();
    await expect(page.locator('#extraction-rel-types')).toBeVisible();
    await expect(page.locator('#extraction-entity-embed')).toBeVisible();
    await expect(page.locator('#extraction-save')).toBeVisible();
  });

  test('settings save with a non-default prompt persists', async ({ page }) => {
    const name = 'e2e-fase4-save-' + Date.now();
    await page.goto('/knowledge');
    await page.getByTestId('knowledge-new').click();
    await page.locator('#create-source').selectOption('graph');
    await page.locator('#create-name').fill(name);
    await page.getByTestId('create-submit').click();
    await page.waitForLoadState('networkidle');

    await page.locator(`[data-knowledge-name="${name}"]`).click();
    await page.waitForLoadState('networkidle');

    await page.locator('button[data-graph-tab="settings"]').click();

    // Custom prompt: short and clean. The server-side validator will
    // reject anything containing 'system:' or 'ignore previous' so
    // the test text stays well clear of those.
    const customPrompt = 'You are a custom extractor.\nReturn JSON only.\nAllowed: Person, Org.\n---CHUNK---\n';
    await page.locator('#extraction-prompt').fill(customPrompt);
    await page.locator('#extraction-save').click();

    // Status line should reflect success.
    await expect(page.locator('#extraction-save-status')).toContainText(/Saved/i, { timeout: 5000 });

    // Reload the page; the custom prompt should still be there.
    await page.reload();
    await page.locator(`[data-knowledge-name="${name}"]`).click();
    await page.waitForLoadState('networkidle');
    await page.locator('button[data-graph-tab="settings"]').click();
    await expect(page.locator('#extraction-prompt')).toHaveValue(customPrompt);
  });
});
