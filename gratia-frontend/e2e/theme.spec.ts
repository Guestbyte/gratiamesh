import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Theme toggle', () => {
  test('toggles dark/light and persists in localStorage', async ({ page }) => {
    await page.goto('/');
    const html = page.locator('html');
    await expect(html).toHaveAttribute('data-theme', /dark|light/);

    await page.getByTestId('theme-toggle').click();
    const after = await html.getAttribute('data-theme');
    expect(after === 'dark' || after === 'light').toBeTruthy();

    const stored = await page.evaluate(() => localStorage.getItem('gratia-mesh-theme'));
    expect(stored).toBe(after);
  });
});
