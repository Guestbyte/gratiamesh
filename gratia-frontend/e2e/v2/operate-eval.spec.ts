import { test, expect } from '@playwright/test';

test.describe('v2 operate evaluation', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('datasets page loads and opens create modal', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/v2/operate/eval-datasets');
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

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('suites page loads create form with judges and thresholds', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/v2/operate/eval-suites');
    await expect(page.getByTestId('v2-eval-suites-create')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-link-runs')).toBeVisible();

    await page.getByTestId('v2-eval-suites-create').click();
    await expect(page.getByTestId('v2-eval-suites-form')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-name')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-judges')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-thresholds')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-dataset')).toBeVisible();
    await expect(page.getByTestId('v2-eval-suites-form-agent')).toBeVisible();

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('runs page shows KPIs and filters; opens detail when data exists', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/v2/operate/eval-runs');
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

  test('cross-nav between eval pages works', async ({ page }) => {
    await page.goto('/v2/operate/eval-datasets');
    await page.getByTestId('v2-eval-datasets-link-suites').click();
    await expect(page).toHaveURL(/\/v2\/operate\/eval-suites/);
    await page.getByTestId('v2-eval-suites-link-runs').click();
    await expect(page).toHaveURL(/\/v2\/operate\/eval-runs/);
    await page.getByTestId('v2-eval-runs-link-suites').click();
    await expect(page).toHaveURL(/\/v2\/operate\/eval-suites/);
  });

  test('operate overview has evaluation shortcut', async ({ page }) => {
    await page.goto('/v2/operate/overview');
    await expect(page.getByTestId('v2-operate-quick-eval')).toBeVisible();
  });
});
