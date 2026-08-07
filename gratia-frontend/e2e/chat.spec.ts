import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('PlayGround', () => {
  test('loads playground split layout', async ({ page }) => {
    await page.goto('/playground');
    await expect(page.getByTestId('nav-playground')).toBeVisible();
    await expect(page.locator('#sessions-list, #target-search, main').first()).toBeVisible();
  });

  test('agents PlayGround link preselects agent', async ({ page }) => {
    await page.goto('/agents');
    const link = page.locator('a[href*="/playground/"][href*="agent="]').first();
    await expect(link).toBeVisible();
    await expect(link).toContainText('PlayGround');
    const href = await link.getAttribute('href');
    await link.click();
    await expect(page).toHaveURL(/\/playground\/?\?agent=/);
    await expect(page.locator('#target-search')).not.toHaveValue('');
    await expect(page.locator('#start-btn')).toBeEnabled();
    expect(href).toMatch(/agent=/);
  });
});
