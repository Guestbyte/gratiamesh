import type { Page } from '@playwright/test';

/** Force gm-locale to en and reload if the page was left in Spanish. */
export async function ensureLocaleEn(page: Page): Promise<void> {
  const loc = await page.evaluate(() => localStorage.getItem('gm-locale') || 'en');
  if (loc === 'es') {
    await page.evaluate(() => localStorage.setItem('gm-locale', 'en'));
    await page.reload();
  }
}
