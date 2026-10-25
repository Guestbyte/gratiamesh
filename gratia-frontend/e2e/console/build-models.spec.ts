import { test, expect } from '@playwright/test';

test.describe('v2 build models', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/models');
  });

  test('loads the models table', async ({ page }) => {
    await expect(page.getByTestId('v2-models-new')).toBeVisible();
    await expect(page.getByTestId('v2-models-table')).toBeVisible();
  });

  test('open modal lists providers from Bifrost or fallback', async ({ page }) => {
    await page.getByTestId('v2-models-new').click();
    await expect(page.getByRole('dialog', { name: 'Model form' })).toBeVisible();
    const provider = page.getByTestId('v2-models-form-provider');
    await expect(provider).toBeVisible();
    // Placeholder + al menos un provider (Bifrost o fallback estático).
    expect(await provider.locator('option').count()).toBeGreaterThan(1);
    await expect(page.getByTestId('v2-models-form-reasoning')).toBeVisible();
    await expect(page.getByTestId('v2-models-form-reasoning')).toHaveValue('');
  });

  test('create form requires provider credential and posts reasoning_effort to the LLM API', async ({ page }) => {
    test.setTimeout(60_000);
    const name = `v2-model-${Date.now()}`;
    await page.getByTestId('v2-models-new').click();
    await page.getByTestId('v2-models-form-name').fill(name);
    await page.getByTestId('v2-models-form-provider').selectOption({ index: 1 });
    await page.getByTestId('v2-models-form-model-name').fill('gpt-4o-test');
    await page.getByTestId('v2-models-form-reasoning').selectOption('medium');

    // Los secrets viven solo en llm_providers (migración 00094): si el
    // provider seleccionado no tiene credencial compartida, el front
    // bloquea el envío.
    await page.getByTestId('v2-models-save').click();
    await expect(
      page.getByText('This provider has no active credential; create it on the Providers tab first.'),
    ).toBeVisible();

    // Assert the POST is issued; Bifrost sync may keep the response open for a long time.
    const createReq = page.waitForRequest(
      (r) => r.url().includes('/api/v1/llm') && r.method() === 'POST',
    );
    await page.getByTestId('v2-models-form-provider').selectOption({ value: 'openrouter' });
    await page.getByTestId('v2-models-save').click();
    const req = await createReq;
    expect(req).toBeTruthy();
    const body = req.postDataJSON() as { reasoning_effort?: string };
    expect(body.reasoning_effort).toBe('medium');
  });

  test('edit modal opens with pre-filled values', async ({ page }) => {
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible();
    const row = rows.first();
    const name = (await row.locator('.g2-cell-name').textContent())?.trim() || '';
    await row.getByTestId('v2-models-edit').click();
    await expect(page.getByRole('dialog', { name: 'Model form' })).toBeVisible();
    await expect(page.getByTestId('v2-models-form-name')).toHaveValue(name);
    await expect(page.getByTestId('v2-models-form-reasoning')).toBeVisible();
  });

  test('providers tab lists Gratia shared credentials panel', async ({ page }) => {
    await expect(page.getByTestId('v2-models-tab-providers')).toBeVisible();
    await page.getByTestId('v2-models-tab-providers').click();
    await expect(page.getByTestId('v2-providers-panel')).toBeVisible();
    await expect(page.getByTestId('v2-providers-new')).toBeVisible();
    await expect(page.getByTestId('v2-providers-refresh')).toBeVisible();
    await expect
      .poll(async () => {
        const table = await page.getByTestId('v2-providers-table').count();
        const empty = await page.getByTestId('v2-providers-empty').count();
        const err = await page.getByTestId('v2-providers-error').count();
        return table + empty + err;
      })
      .toBeGreaterThan(0);
    await page.getByTestId('v2-models-tab-models').click();
    await expect(page.getByTestId('v2-models-table')).toBeVisible();
  });

  test('help button opens the models help dialog', async ({ page }) => {
    await page.getByTestId('v2-models-help').click();
    await expect(page.getByTestId('v2-models-help-modal')).toBeVisible();
    await expect(page.locator('#models-help-title')).not.toHaveText('');
    await page.getByTestId('v2-models-help-close').click();
    await expect(page.getByTestId('v2-models-help-modal')).toBeHidden();
  });

  test('test connection shows a loading label until the probe returns', async ({ page }) => {
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route('**/api/v1/llm/test-connection', async (route) => {
      await gate;
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ success: true }),
      });
    });
    await page.getByTestId('v2-models-new').click();
    await page.getByTestId('v2-models-form-provider').selectOption({ index: 1 });
    await page.getByTestId('v2-models-form-model-name').fill('gpt-4o-test');
    await page.getByTestId('v2-models-test-connection').click();
    await expect(page.getByTestId('v2-models-test-connection')).toHaveText('Testing…');
    release();
    await expect(page.locator('.g2-test-result')).toContainText('Connection OK');
    await expect(page.getByTestId('v2-models-test-connection')).toHaveText('Test connection');
  });

  test('provider display name is what the model form shows, and the id stays', async ({ page, request }) => {
    const list = await request.get('/api/v1/llm/providers');
    expect(list.ok()).toBeTruthy();
    const providers = (await list.json()) as Array<{
      id: string;
      name: string;
      display_name?: string;
      kind?: string;
      enabled?: boolean;
    }>;
    const provider = providers.find((p) => p.id && p.name);
    test.skip(!provider, 'no shared provider credential');
    const original = provider!.display_name || '';
    const marker = `E2E Name ${Date.now()}`;
    const restore = () =>
      request.put(`/api/v1/llm/providers/${provider!.id}`, {
        data: {
          name: provider!.name,
          display_name: original,
          kind: provider!.kind || '',
          enabled: provider!.enabled !== false,
        },
      });
    try {
      await page.getByTestId('v2-models-tab-providers').click();
      const row = page.getByTestId('v2-providers-row').filter({ hasText: original || provider!.name }).first();
      await row.getByTestId('v2-providers-edit').click();
      const nameInput = page.getByTestId('v2-providers-form-display-name');
      await expect(nameInput).toHaveValue(original || provider!.name);
      await nameInput.fill(marker);
      await page.locator('form').filter({ has: nameInput }).getByTestId('v2-providers-form-save').click();
      await expect(page.getByTestId('v2-providers-row').filter({ hasText: marker })).toBeVisible();

      const after = await request.get('/api/v1/llm/providers');
      const saved = ((await after.json()) as typeof providers).find((p) => p.id === provider!.id);
      expect(saved?.name).toBe(provider!.name);
      expect(saved?.display_name).toBe(marker);

      await page.getByTestId('v2-models-tab-models').click();
      await page.getByTestId('v2-models-new').click();
      const opt = page.getByTestId('v2-models-form-provider').locator(`option[value="${provider!.name}"]`);
      await expect(opt).toHaveText(marker);
      await page.getByRole('button', { name: 'Cancel' }).click();
      await expect(page.getByTestId('v2-models-provider').locator(`option[value="${provider!.name}"]`)).toHaveText(marker);
    } finally {
      await restore();
    }
  });

  test('discover tab loads upstream catalog panel', async ({ page }) => {
    await page.getByTestId('v2-models-tab-discover').click();
    await expect(page.getByTestId('v2-discover-panel')).toBeVisible();
    await expect(page.getByTestId('v2-catalog-search')).toBeVisible();
    await expect(page.getByTestId('v2-catalog-provider')).toBeVisible();
    await expect
      .poll(async () => {
        const rows = await page.getByTestId('v2-catalog-row').count();
        const empty = await page.getByText('No upstream models match the filters.').count();
        const loading = await page.getByText('Loading…').count();
        const err = await page.locator('.g2-error').count();
        return rows + empty + err + (loading ? 0 : 1);
      })
      .toBeGreaterThan(0);
  });
});
