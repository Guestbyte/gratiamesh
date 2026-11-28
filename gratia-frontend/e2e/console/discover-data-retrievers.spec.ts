import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

test.describe('v2 discover data retrievers (redirected)', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test('old data-retrievers URL redirects to Knowledge', async ({ page }) => {
    await page.goto('/admin/discover/data-retrievers');
    await ensureLocaleEn(page);
    await expect(page).toHaveURL(/\/admin\/discover\/knowledge\/?/, { timeout: 15000 });
    await expect(page.getByTestId('v2-knowledge-page').or(page.getByTestId('v2-knowledge-new'))).toBeVisible({
      timeout: 15000,
    });
  });
});
