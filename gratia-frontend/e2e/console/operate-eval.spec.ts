import { test, expect } from '@playwright/test';

test.describe('v2 operate evaluation', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('datasets page loads and opens create modal', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/admin/operate/eval-datasets');
    await expect(page.getByTestId('v2-eval-datasets-refresh')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-create')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-link-suites')).toBeVisible();

    await page.waitForFunction(() => {
      const visible = (el: Element | null) => {
        if (!el || !(el instanceof HTMLElement)) return false;
        return el.offsetParent !== null || el.getClientRects().length > 0;
      };
      const table = document.querySelector('[data-testid="v2-eval-datasets-table"]');
      const empty = document.querySelector('.g2-empty');
      return visible(table) || visible(empty);
    });

    await page.getByTestId('v2-eval-datasets-create').click();
    await expect(page.getByTestId('v2-eval-datasets-form')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-form-name')).toBeVisible();

    // Close create, open publish to assert template UX (needs at least one dataset row or create+skip).
    await page.keyboard.press('Escape');

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('publish dialog exposes templates and disables empty publish', async ({ page }) => {
    await page.goto('/admin/operate/eval-datasets');
    const publishBtn = page.getByTestId('v2-eval-datasets-publish').first();
    test.skip(!(await publishBtn.count()), 'no datasets to open publish');
    await publishBtn.click();
    await expect(page.getByTestId('v2-eval-datasets-publish-form')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-template-csv')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-template-jsonl')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-publish-save')).toBeDisabled();
  });

  test('suites page loads create form with judges and thresholds', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/admin/operate/eval-suites');
    await expect(page.getByTestId('v2-eval-suites-create')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-link-runs')).toBeVisible();

    await page.getByTestId('v2-eval-suites-create').click();
    await expect(page.getByTestId('v2-eval-suites-form')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-judges')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-thresholds')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-dataset')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-agent')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-cron')).toBeHidden();
    await page.getByTestId('v2-eval-suites-form-sched-en').check();
    await expect(page.getByTestId('v2-eval-suites-form-cron')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-cron').locator('option[value="7d"]')).toHaveCount(1);
    await expect(page.getByTestId('v2-eval-suites-form-cron').locator('option[value="1h"]')).toHaveCount(0);

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('runs page shows KPIs and filters; opens detail when data exists', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/admin/operate/eval-runs');
    await expect(page.getByTestId('v2-eval-runs-refresh')).toBeVisible();
    await expect(page.getByTestId('v2-eval-runs-kpis')).toBeVisible();
    await expect(page.getByTestId('v2-eval-runs-status')).toBeVisible();
    await expect(page.getByTestId('v2-eval-runs-suite')).toBeVisible();

    const status = page.getByTestId('v2-eval-runs-status');
    await expect(status.locator('option[value="pending"]')).toHaveCount(1);
    await expect(status.locator('option[value="cancelled"]')).toHaveCount(1);
    await expect(status.locator('option[value="queued"]')).toHaveCount(0);

    const detailBtn = page.getByTestId('v2-eval-runs-detail').first();
    const suiteNameBtn = page.getByTestId('v2-eval-runs-suite-name').first();
    if (await detailBtn.count()) {
      await detailBtn.click();
    } else if (await suiteNameBtn.count()) {
      await suiteNameBtn.click();
    }
    if ((await detailBtn.count()) || (await suiteNameBtn.count())) {
      await expect(page.getByTestId('v2-eval-runs-detail-dialog')).toBeVisible();
      await expect(page.getByTestId('v2-eval-runs-comparison')).toBeVisible();
      await expect(page.getByTestId('v2-eval-runs-detail-kpis')).toBeVisible();
    }

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('header templates and import/export controls', async ({ page }) => {
    await page.goto('/admin/operate/eval-datasets');
    await expect(page.getByTestId('v2-eval-datasets-header-template-csv')).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-header-template-jsonl')).toBeVisible();

    const importBtn = page.getByTestId('v2-eval-datasets-publish').first();
    test.skip(!(await importBtn.count()), 'no datasets for import/export smoke');
    await expect(importBtn).toHaveText(/Import/i);

    await page.getByTestId('v2-eval-datasets-name').first().click();
    await expect(page.getByTestId('v2-eval-datasets-detail')).toBeVisible();
    const exportCsv = page.getByTestId('v2-eval-datasets-export-csv').first();
    test.skip(!(await exportCsv.count()), 'no versions to export');
    await expect(exportCsv).toBeVisible();
    await expect(page.getByTestId('v2-eval-datasets-export-jsonl').first()).toBeVisible();
  });

  test('suites expose prompt-improve dialog controls', async ({ page }) => {
    await page.goto('/admin/operate/eval-suites');
    const nameBtn = page.getByTestId('v2-eval-suites-name').first();
    test.skip(!(await nameBtn.count()), 'no suites');
    await nameBtn.click();
    await expect(page.getByTestId('v2-eval-suites-detail')).toBeVisible();
    const improveBtn = page.getByTestId('v2-eval-suites-detail-improve');
    await expect(improveBtn).toBeVisible();
    await improveBtn.click();
    await expect(page.getByTestId('v2-eval-suites-improve-form')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-improve-cycles')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-improve-llm')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-improve-start')).toBeVisible();
  });

  test('runs detail offers PDF export when a run exists', async ({ page }) => {
    await page.goto('/admin/operate/eval-runs');
    const detailBtn = page.getByTestId('v2-eval-runs-detail').first();
    test.skip(!(await detailBtn.count()), 'no eval runs');
    await detailBtn.click();
    await expect(page.getByTestId('v2-eval-runs-detail-dialog')).toBeVisible();
    await expect(page.getByTestId('v2-eval-runs-export-pdf')).toBeVisible();
  });

  test('cross-nav between eval pages works', async ({ page }) => {
    await page.goto('/admin/operate/eval-datasets');
    await page.getByTestId('v2-eval-datasets-link-suites').click();
    await expect(page).toHaveURL(/\/admin\/operate\/eval-suites/);
    await page.getByTestId('v2-eval-suites-link-runs').click();
    await expect(page).toHaveURL(/\/admin\/operate\/eval-runs/);
    await page.getByTestId('v2-eval-runs-link-suites').click();
    await expect(page).toHaveURL(/\/admin\/operate\/eval-suites/);
  });

  test('operate overview has evaluation shortcut', async ({ page }) => {
    await page.goto('/admin/operate/overview');
    await expect(page.getByTestId('v2-operate-quick-eval')).toBeVisible();
  });
});
