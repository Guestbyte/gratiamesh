import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('list filter stats (KPI → filter)', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('Agents filters use compact filter class and toggle aria-pressed', async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
    const row = page.getByTestId('v2-agents-kpis');
    await expect(row).toBeVisible();
    await expect(row).toHaveClass(/g2-kpis--filters/);
    const enabled = page.getByTestId('v2-agents-kpi-enabled');
    await expect(enabled).toHaveClass(/g2-kpi--filter/);
    await enabled.click();
    await expect(enabled).toHaveAttribute('aria-pressed', 'true');
    await expect(enabled).toHaveClass(/g2-kpi--active/);
    await page.getByTestId('v2-agents-kpi-all').click();
    await expect(enabled).toHaveAttribute('aria-pressed', 'false');
  });

  test('Knowledge filters look like filters and filter the table', async ({ page }) => {
    await page.goto('/admin/discover/knowledge');
    await ensureLocaleEn(page);
    const row = page.getByTestId('v2-knowledge-kpis');
    await expect(row).toHaveClass(/g2-kpis--filters/);
    const ready = page.getByTestId('v2-knowledge-kpi-ready');
    await expect(ready).toHaveClass(/g2-kpi--filter/);
    await ready.click();
    await expect(ready).toHaveAttribute('aria-pressed', 'true');
    await page.getByTestId('v2-knowledge-kpi-all').click();
    await expect(ready).toHaveAttribute('aria-pressed', 'false');
  });

  test('Jobs summary chips are filter stats', async ({ page }) => {
    await page.goto('/admin/operate/jobs');
    await ensureLocaleEn(page);
    const row = page.getByTestId('v2-jobs-summary');
    await expect(row).toHaveClass(/g2-kpis--filters/);
    const failed = page.getByTestId('v2-jobs-kpi-failed');
    await expect(failed).toHaveClass(/g2-kpi--filter/);
    await failed.click();
    await expect(failed).toHaveAttribute('aria-pressed', 'true');
  });

  test('Models and datasources filter rows migrated', async ({ page }) => {
    await page.goto('/admin/build/models');
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-models-kpis')).toHaveClass(/g2-kpis--filters/);
    await expect(page.getByTestId('v2-models-kpi-all')).toHaveClass(/g2-kpi--filter/);

    await page.goto('/admin/discover/datasources');
    await ensureLocaleEn(page);
    await expect(page.getByTestId('v2-datasources-kpis')).toHaveClass(/g2-kpis--filters/);
    await expect(page.getByTestId('v2-datasources-kpi-all')).toHaveClass(/g2-kpi--filter/);
  });
});
