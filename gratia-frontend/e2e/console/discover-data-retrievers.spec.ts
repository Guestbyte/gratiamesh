import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 discover data retrievers', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/discover/data-retrievers');
    await ensureLocaleEn(page);
  });

  test('loads the data retrievers table with KPIs', async ({ page }) => {
    await expect(page.getByTestId('v2-data-retrievers-new')).toBeVisible();
    await expect(page.getByTestId('v2-data-retrievers-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-data-retrievers-search')).toBeVisible();
  });

  test('opens the new retriever modal', async ({ page }) => {
    await page.getByTestId('v2-data-retrievers-new').click();
    await expect(page.getByTestId('v2-data-retrievers-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-data-retrievers-form-type')).toBeVisible();
  });

  test('locale toggle switches retrievers chrome to Spanish', async ({ page }) => {
    await expect(page.locator('h1.g2-page__title')).toContainText(/Data Retrievers|Buscadores de datos/i);
    await expect(page.getByTestId('v2-data-retrievers-new')).toContainText(/New retriever|Nuevo buscador/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('ES');
    await expect(page.locator('h1.g2-page__title')).toContainText(/Buscadores de datos/i);
    await expect(page.getByTestId('v2-data-retrievers-new')).toContainText(/Nuevo buscador/i);
    await page.getByTestId('v2-locale-toggle').click();
    await page.waitForLoadState('domcontentloaded');
    await expect(page.getByTestId('v2-locale-toggle')).toContainText('EN');
  });
});
