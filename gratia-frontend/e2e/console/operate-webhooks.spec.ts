import { test, expect } from '@playwright/test';

test.describe('v2 operate webhooks', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('loads inbound KPIs and table shell without Alpine errors', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/admin/operate/webhooks');

    await expect(page.getByTestId('v2-webhooks-summary')).toBeVisible();
    await expect(page.getByTestId('v2-webhooks-kpi-all')).toBeVisible();
    await expect(page.getByTestId('v2-webhooks-refresh')).toBeVisible();
    await expect(page.getByTestId('v2-webhooks-new')).toBeVisible();
    await expect(page.getByTestId('v2-webhooks-search')).toBeVisible();

    await page.waitForFunction(() => {
      const visible = (el: Element | null) => {
        if (!el || !(el instanceof HTMLElement)) return false;
        return el.offsetParent !== null || el.getClientRects().length > 0;
      };
      const table = document.querySelector('[data-testid="v2-webhooks-table"]');
      const empty = document.querySelector('[data-testid="v2-webhooks-summary"]')
        ?.closest('.g2-page')
        ?.querySelector('[x-show="!filtered.length"]');
      return visible(table) || visible(empty as Element | null);
    });

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('switches to outbound tab and shows subscription UI', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(String(err.message || err)));

    await page.goto('/admin/operate/webhooks');
    await page.getByRole('button', { name: /Outbound|Salientes/i }).click();

    await expect(page.getByTestId('v2-webhooks-outbound-summary')).toBeVisible();
    await expect(page.getByTestId('v2-webhooks-new-outbound')).toBeVisible();

    expect(
      pageErrors.filter((m) => /is not defined|Unexpected token|SyntaxError/i.test(m)),
      `page errors: ${pageErrors.join(' | ')}`,
    ).toEqual([]);
  });

  test('opens create inbound form', async ({ page }) => {
    await page.goto('/admin/operate/webhooks');
    await page.getByTestId('v2-webhooks-new').click();
    await expect(page.getByTestId('v2-webhooks-form')).toBeVisible();
    await expect(page.getByTestId('v2-webhooks-name')).toBeVisible();
  });
});
