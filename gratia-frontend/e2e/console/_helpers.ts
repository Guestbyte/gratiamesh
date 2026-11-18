import type { Page } from '@playwright/test';

/** Ensure Console locale is English (product default). Reload if Spanish was sticky. */
export async function ensureLocaleEn(page: Page): Promise<void> {
  const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
  if (loc !== 'en') {
    await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
    await page.reload();
  }
}
