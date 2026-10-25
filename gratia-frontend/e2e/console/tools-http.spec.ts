import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Tools external HTTP (v2)', () => {
  test('tools page loads and HTTP endpoints summary is fetched', async ({ page }) => {
    const toolsRes = page.waitForResponse(
      (r) => /\/api\/v1\/tools(?!\/)/.test(r.url()) && r.request().method() === 'GET',
      { timeout: 20000 },
    );
    const httpRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/tools/http-endpoints') && r.request().method() === 'GET',
      { timeout: 20000 },
    );
    await page.goto('/admin/build/tools');
    expect((await toolsRes).ok()).toBeTruthy();
    expect((await httpRes).ok()).toBeTruthy();
    await expect(page.getByTestId('v2-tools-new')).toBeVisible();
  });

  test('MCP tool edit shows External access section', async ({ page }) => {
    await page.goto('/admin/build/tools');
    await expect(page.getByTestId('v2-tools-new')).toBeVisible({ timeout: 20000 });

    // Prefer an MCP row; fall back to first edit button.
    const mcpEdit = page.locator('tr', { hasText: /MCP/i }).getByTestId('v2-tools-edit').first();
    const anyEdit = page.getByTestId('v2-tools-edit').first();
    if (await mcpEdit.count()) {
      await mcpEdit.click();
    } else {
      await anyEdit.click();
    }

    const httpSection = page.getByTestId('v2-tools-http');
    // Section only for tool_type=mcp; if missing, open create mcp and assert save-first hint.
    if (await httpSection.isVisible().catch(() => false)) {
      await page.getByTestId('v2-tools-http-toggle').click();
      // Checkbox lives inside .g2-switch (CSS-hidden); assert panel via try UI instead.
      await expect(page.getByTestId('v2-tools-try-args')).toBeVisible();
      await expect(page.getByTestId('v2-tools-try-run')).toBeVisible();
      // Keys UI is gated on http.enabled; checkbox is CSS-hidden in .g2-switch.
      const keys = page.getByTestId('v2-tools-http-keys');
      if (!(await keys.isVisible().catch(() => false))) {
        await page.locator('[data-testid="v2-tools-http"] .g2-switch__track').scrollIntoViewIfNeeded();
        await page.locator('[data-testid="v2-tools-http"] .g2-switch__track').click();
      }
      await expect(keys).toBeVisible();
      await expect(page.getByTestId('v2-tools-http-key-create')).toBeVisible();
    } else {
      await page.getByRole('button', { name: /Cancel|Cancelar/i }).click();
      await page.getByTestId('v2-tools-new').click();
      await expect(page.getByText(/Save the tool first|Guarda la tool primero/i)).toBeVisible();
    }
  });
});
