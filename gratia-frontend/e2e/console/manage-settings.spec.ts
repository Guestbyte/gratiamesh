import { test, expect } from '@playwright/test';

test.describe('v2 manage settings', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/manage/settings');
  });

  test('loads settings and shows the save action disabled', async ({ page }) => {
    await expect(page.getByTestId('v2-settings-name')).toBeVisible();
    const save = page.getByTestId('v2-settings-save');
    await expect(save).toBeVisible();
    // Sin cambios: reiniciado el form con la carga, Save quedó disabled.
    await expect(save).toBeDisabled();
  });

  test('edit value flags unsaved changes and saves', async ({ page }) => {
    const name = page.getByTestId('v2-settings-name');
    const original = await name.inputValue();
    const next = original === 'GratiaMesh' ? 'GratiaMesh QA' : 'GratiaMesh';

    await name.fill(next);
    // Espera reacción reactiva de Alpine (x-model → dirty).
    await expect(page.getByTestId('v2-settings-unsaved')).toBeVisible({ timeout: 5000 });

    const savePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/app-settings') && r.request().method() === 'PATCH',
    );
    await page.getByTestId('v2-settings-save').click();
    const saveResp = await savePromise;
    expect(saveResp.ok()).toBeTruthy();

    await expect(page.getByTestId('v2-settings-unsaved')).toBeHidden();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();

    // Restaurar el valor original para no alterar el estado del entorno E2E.
    await name.fill(original);
    await page.getByTestId('v2-settings-save').click();
    await savePromise;
    await expect(page.getByTestId('v2-settings-unsaved')).toBeHidden();
  });

  test('runtime safety controls require explicit confirmation before a global change', async ({ page }) => {
    const toggle = page.getByTestId('v2-settings-runtime-toggle');
    await expect(toggle).toBeVisible();
    await expect(page.getByTestId('v2-settings-breaker-enabled')).toBeAttached();
    await expect(page.getByTestId('v2-settings-breaker-threshold')).toBeAttached();

    let patches = 0;
    page.on('request', (request) => {
      if (request.url().includes('/api/v1/admin/runtime-config') && request.method() === 'PATCH') patches++;
    });
    await toggle.click();
    await expect(page.getByTestId('app-confirm-dialog')).toBeVisible();
    await expect(page.locator('#app-confirm-message')).toContainText('agent runs');
    await page.locator('#app-confirm-cancel').click();
    await expect(page.getByTestId('app-confirm-dialog')).toBeHidden();
    expect(patches).toBe(0);
  });

  test('runtime switch persists and is restored after the cutoff smoke', async ({ page }) => {
    const api = page.context().request;
    const beforeResponse = await api.get('/api/v1/admin/runtime-config');
    expect(beforeResponse.ok()).toBeTruthy();
    const before = await beforeResponse.json();
    const desired = !before.enabled;

    try {
      const patchPromise = page.waitForResponse(
        (r) => r.url().includes('/api/v1/admin/runtime-config') && r.request().method() === 'PATCH',
      );
      await page.getByTestId('v2-settings-runtime-toggle').click();
      await expect(page.getByTestId('app-confirm-dialog')).toBeVisible();
      await page.locator('#app-confirm-ok').click();
      const patchResponse = await patchPromise;
      expect(patchResponse.ok()).toBeTruthy();
      expect((await patchResponse.json()).enabled).toBe(desired);

      const readback = await api.get('/api/v1/admin/runtime-config');
      expect(readback.ok()).toBeTruthy();
      expect((await readback.json()).enabled).toBe(desired);
    } finally {
      const currentResponse = await api.get('/api/v1/admin/runtime-config');
      const current = await currentResponse.json();
      if (current.enabled !== before.enabled) {
        const restoreResponse = await api.patch('/api/v1/admin/runtime-config', {
          data: { enabled: before.enabled },
        });
        expect(restoreResponse.ok()).toBeTruthy();
        const restored = await api.get('/api/v1/admin/runtime-config');
        expect((await restored.json()).enabled).toBe(before.enabled);
      }
    }
  });

  test('navigation and scroll-spy highlight the active section', async ({ page }) => {
    const navItem = page
      .locator('.g2-settings__nav .g2-nav-item')
      .filter({ hasText: 'Extraction' });
    await navItem.click();

    await expect(navItem).toHaveClass(/g2-nav-item--active/);
    await expect(navItem).toBeInViewport();
  });

  test('token quota defaults section is editable', async ({ page }) => {
    const navItem = page
      .locator('.g2-settings__nav .g2-nav-item')
      .filter({ hasText: /Token quotas/i });
    await navItem.click();
    await expect(page.locator('#section-quota')).toBeInViewport();
    // Native checkbox is visually hidden inside .g2-switch.
    await expect(page.getByTestId('v2-settings-quota-user-enabled')).toBeAttached();
    await expect(page.getByTestId('v2-settings-quota-agent-enabled')).toBeAttached();
    await expect(page.getByTestId('v2-settings-quota-llm-enabled')).toBeAttached();
    await expect(page.getByTestId('v2-settings-quota-user-limit')).toBeAttached();
    await expect(page.getByTestId('v2-settings-quota-user-period')).toBeAttached();
  });
});
