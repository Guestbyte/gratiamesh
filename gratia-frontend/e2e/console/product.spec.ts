import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Product menu (v2)', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/');
  });

  test('banner exposes Product section with Overview, Chat and My Documents', async ({ page }) => {
    const productLink = page.locator('.g2-banner__nav .g2-section', { hasText: 'Product' });
    await expect(productLink).toBeVisible();
    await productLink.hover();

    const flyout = page.locator('.g2-section', { hasText: 'Product' }).locator('.g2-flyout');
    await expect(flyout).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'Overview' })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'Chat' })).toBeVisible();
    await expect(flyout.getByRole('menuitem', { name: 'My Documents' })).toBeVisible();
  });

  test('Overview page renders chat KPIs from live metrics', async ({ page }) => {
    await page.goto('/admin/product/overview');
    await expect(page.getByTestId('v2-product-chat-kpis')).toBeVisible({ timeout: 15000 });
    await expect(page.getByTestId('v2-product-refresh')).toBeVisible();

    const kpis = page.getByTestId('v2-product-chat-kpis').locator('.g2-kpi');
    await expect(kpis.first()).toContainText(/Active sessions|Sesiones activas|Sessions|Sesiones/);
    await expect(page.getByTestId('v2-product-docs-kpis')).toBeVisible();
  });

  test('My Documents page renders uploader and empty table gracefully', async ({ page }) => {
    await page.goto('/admin/product/my-documents');
    await expect(page.getByTestId('v2-mydocs-upload')).toBeVisible({ timeout: 15000 });
    await expect(page.getByTestId('v2-mydocs-ready-note')).toBeVisible();
    // Endpoint future: la tabla existe pero permanece oculta hasta que haya documentos.
    await expect(page.getByTestId('v2-mydocs-table')).toBeHidden();
  });
});