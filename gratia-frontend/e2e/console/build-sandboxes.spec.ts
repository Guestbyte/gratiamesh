import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 build sandboxes', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/sandboxes');
    await ensureLocaleEn(page);
  });

  test('loads the sandboxes table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-sandboxes-new')).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-table')).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-new')).toContainText(/New sandbox/i);
  });

  test('opens the new sandbox form', async ({ page }) => {
    await page.getByTestId('v2-sandboxes-new').click();
    await expect(page.getByRole('dialog', { name: 'Sandbox form' })).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-form-script-policy')).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-form-egress')).toBeVisible();
    await expect(page.getByTestId('v2-sandboxes-form-script-policy')).toHaveValue('standard');
    await expect(page.getByTestId('v2-sandboxes-form-egress')).toHaveValue('internal');
    await expect(page.getByTestId('v2-sandboxes-form-script-policy')).toHaveAttribute(
      'title',
      /save a command or Publish/i,
    );
    await expect(page.getByTestId('v2-sandboxes-form-egress')).toHaveAttribute(
      'title',
      /NetworkPolicy|Deploy/i,
    );
  });

  test('remote URL form: probe button reports unreachable target cleanly', async ({ page }) => {
    await page.getByTestId('v2-sandboxes-new').click();
    const form = page.getByRole('dialog', { name: 'Sandbox form' });
    await expect(form).toBeVisible();
    const urlInput = page.getByTestId('v2-sandboxes-form-url');
    await expect(urlInput).toBeVisible();
    // Port 1 → connection refused, deterministic and CI-safe.
    await urlInput.fill('http://127.0.0.1:1/mcp');
    const probePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/sandboxes/probe-url') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-sandboxes-form-probe').click();
    const probeResp = await probePromise;
    expect(probeResp.ok()).toBeTruthy();
    const body = await probeResp.json();
    expect(body.probe.reachable).toBe(false);
    const badge = page.getByTestId('v2-sandboxes-form-probe-result');
    await expect(badge).toBeVisible();
    await expect(badge).toContainText(/Unreachable/i);
  });

  test('creates, persists and clears a remote URL, then cancels delete via gmConfirm', async ({ page }) => {
    const name = `e2e-sb-${Date.now()}`;
    const remoteUrl = 'http://127.0.0.1:9100/mcp';
    await page.getByTestId('v2-sandboxes-new').click();
    const form = page.getByRole('dialog', { name: 'Sandbox form' });
    await expect(form).toBeVisible();
    await page.getByTestId('v2-sandboxes-form-name').fill(name);
    await page.getByTestId('v2-sandboxes-form-runtime').selectOption('python');
    await page.getByTestId('v2-sandboxes-form-script-policy').selectOption('standard');
    await page.getByTestId('v2-sandboxes-form-egress').selectOption('web');
    await page.getByTestId('v2-sandboxes-form-url').fill(remoteUrl);

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/sandboxes') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-sandboxes-save').click();
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();
    const createBody = createResp.request().postDataJSON() as {
      config?: { script_policy?: string; egress?: string };
      internal_base_url?: string;
    };
    expect(createBody.config?.script_policy).toBe('standard');
    expect(createBody.config?.egress).toBe('web');
    expect(createBody.internal_base_url).toBe(remoteUrl);
    await expect(form).toBeHidden();
    // Refresh avoids racing an in-flight init() load() that can overwrite the post-create list.
    const listPromise = page.waitForResponse(
      (r) =>
        r.url().includes('/api/v1/sandboxes') &&
        !r.url().includes('/commands') &&
        !r.url().includes('runtime-stats') &&
        r.request().method() === 'GET' &&
        r.ok(),
    );
    await page.getByTestId('v2-sandboxes-refresh').click();
    await listPromise;
    await page.getByTestId('v2-sandboxes-search').fill(name);
    await expect(page.locator('.g2-cell-name', { hasText: name })).toBeVisible({ timeout: 30000 });

    const row = page.locator('tbody tr', { hasText: name });
    await expect(row).toContainText(remoteUrl);
    await row.getByTestId('v2-sandboxes-actions').click();
    await row.locator('.g2-menu__item', { hasText: /Edit sandbox/i }).click();
    await expect(page.getByTestId('v2-sandboxes-form-url')).toHaveValue(remoteUrl);
    await page.getByTestId('v2-sandboxes-form-url').fill('');
    const updatePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/sandboxes/') && r.request().method() === 'PUT',
    );
    await page.getByTestId('v2-sandboxes-save').click();
    const updateResp = await updatePromise;
    expect(updateResp.ok()).toBeTruthy();
    expect((updateResp.request().postDataJSON() as { internal_base_url?: string }).internal_base_url).toBe('');
    await expect(form).toBeHidden();
    await expect(row).not.toContainText(remoteUrl);

    await row.getByTestId('v2-sandboxes-actions').click();
    await row.locator('.g2-menu__item', { hasText: /Delete sandbox/i }).click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    await page.locator('#app-confirm-cancel').click();
    await expect(page.locator('#app-confirm-dialog')).toBeHidden();
    await expect(row).toBeVisible();

    // Cleanup: confirm delete
    await row.getByTestId('v2-sandboxes-actions').click();
    await row.locator('.g2-menu__item', { hasText: /Delete sandbox/i }).click();
    await expect(page.locator('#app-confirm-dialog')).toBeVisible();
    const delPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/sandboxes/') && r.request().method() === 'DELETE',
    );
    await page.locator('#app-confirm-ok').click();
    const delResp = await delPromise;
    expect(delResp.ok() || delResp.status() === 204).toBeTruthy();
    await page.getByTestId('v2-sandboxes-refresh').click();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });

  test('validates command source against script_policy before save', async ({ page }) => {
    const name = `e2e-sb-val-${Date.now()}`;
    await page.getByTestId('v2-sandboxes-new').click();
    await expect(page.getByRole('dialog', { name: 'Sandbox form' })).toBeVisible();
    await page.getByTestId('v2-sandboxes-form-name').fill(name);
    await page.getByTestId('v2-sandboxes-form-runtime').selectOption('python');
    await page.getByTestId('v2-sandboxes-form-script-policy').selectOption('standard');
    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/sandboxes') && r.request().method() === 'POST' && !r.url().includes('commands'),
    );
    await page.getByTestId('v2-sandboxes-save').click();
    expect((await createPromise).ok()).toBeTruthy();
    const listPromise = page.waitForResponse(
      (r) =>
        r.url().includes('/api/v1/sandboxes') &&
        !r.url().includes('/commands') &&
        !r.url().includes('runtime-stats') &&
        r.request().method() === 'GET' &&
        r.ok(),
    );
    await page.getByTestId('v2-sandboxes-refresh').click();
    await listPromise;
    await page.getByTestId('v2-sandboxes-search').fill(name);
    const row = page.locator('tbody tr', { hasText: name });
    await expect(row).toBeVisible({ timeout: 30000 });
    await row.getByTestId('v2-sandboxes-actions').click();
    await row.locator('.g2-menu__item', { hasText: /Manage commands/i }).click();
    await expect(page.getByRole('dialog', { name: /Sandbox commands/i })).toBeVisible();
    await page.getByTestId('v2-sandboxes-add-command').click();
    await expect(page.getByTestId('v2-sandboxes-cmd-validate')).toBeVisible();
    await expect
      .poll(async () =>
        page.evaluate(() => !!(window.GMCodeEditor && String(GMCodeEditor.getValue('v2-sb-source') || '').length > 0)),
      )
      .toBeTruthy();
    await page.evaluate(() => {
      window.GMCodeEditor.setValue(
        'v2-sb-source',
        'def execute(input):\n    import subprocess\n    return {}\n',
      );
    });
    await expect
      .poll(async () => page.evaluate(() => String(window.GMCodeEditor.getValue('v2-sb-source') || '')))
      .toContain('subprocess');
    const valPromise = page.waitForResponse(
      (r) => r.url().includes('/commands/validate') && r.request().method() === 'POST',
    );
    await page.getByTestId('v2-sandboxes-cmd-validate').click();
    expect((await valPromise).status()).toBe(400);
    await expect(page.getByTestId('v2-sandboxes-cmd-error')).toContainText(/subprocess/i);

    await page.getByRole('dialog', { name: 'Command form' }).getByRole('button', { name: /Cancel/i }).click();
    await page.getByRole('dialog', { name: /Sandbox commands/i }).locator('button', { hasText: /Close/i }).click();
    await row.getByTestId('v2-sandboxes-actions').click();
    await row.locator('.g2-menu__item', { hasText: /Delete sandbox/i }).click();
    await page.locator('#app-confirm-ok').click();
    await expect(page.locator('.g2-cell-name', { hasText: name })).toHaveCount(0, { timeout: 15000 });
  });

  test('filters sandboxes by search', async ({ page }) => {
    await expect(page.getByTestId('v2-sandboxes-search')).toBeVisible();
    // load() stays busy while fetching per-sandbox commands; wait for the table first.
    await expect(page.getByTestId('v2-sandboxes-table')).toBeVisible({ timeout: 60_000 });
    await page.getByTestId('v2-sandboxes-search').fill('___no-such-sandbox___');
    await expect(page.locator('[data-testid="v2-sandboxes-table"] tbody tr')).toHaveCount(0);
    await expect(page.locator('p.g2-empty').filter({ hasText: /No sandboxes match/i })).toBeVisible();
    await page.getByTestId('v2-sandboxes-search').fill('');
  });

  test('opens invocations panel', async ({ page }) => {
    await expect(page.getByTestId('v2-sandboxes-table')).toBeVisible({ timeout: 60_000 });
    await expect(page.locator('[data-testid="v2-sandboxes-table"] tbody tr').first()).toBeVisible({
      timeout: 60_000,
    });
    const invPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/tool-invocations') && r.request().method() === 'GET',
    );
    await page.getByTestId('v2-sandboxes-invocations').click();
    await expect(page.getByTestId('v2-sandboxes-invocations-modal')).toBeVisible();
    const invResp = await invPromise;
    expect(invResp.ok()).toBeTruthy();
    await expect(page.getByTestId('v2-sandboxes-invocations-table')).toBeVisible();
    await page
      .getByTestId('v2-sandboxes-invocations-modal')
      .locator('footer.g2-dialog__footer')
      .getByRole('button', { name: /Close|Cerrar/i })
      .click();
    await expect(page.getByTestId('v2-sandboxes-invocations-modal')).toBeHidden();
  });

  test('locale toggle switches sandboxes chrome to Spanish', async ({ page }) => {
    await expect(page.getByTestId('v2-sandboxes-new')).toContainText(/New sandbox/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
    await expect(page.getByTestId('v2-sandboxes-new')).toContainText(/Nuevo sandbox/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
  });
});
