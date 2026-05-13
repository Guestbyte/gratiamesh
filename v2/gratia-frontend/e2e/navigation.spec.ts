import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Navigation', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
  });

  test('sidebar navigates to all pages', async ({ page }) => {
    const pages = [
      { path: '/agents', title: 'Agents' },
      { path: '/chat', title: 'Select an agent', selector: '#chat-agent-name' },
      { path: '/knowledge', title: 'Knowledge' },
      { path: '/datasources', title: 'Datasources' },
      { path: '/llms', title: 'Language Models' },
      { path: '/users', title: 'Users' },
      { path: '/settings', title: 'Settings' },
      { path: '/admin/dlq', title: 'Dead Letter Queue' },
      { path: '/metrics', title: 'gratia_uptime_seconds', selector: 'body' },
    ];

    for (const p of pages) {
      await page.click(`nav a[href="${p.path}"]`);
      await expect(page).toHaveURL(new RegExp(`http://localhost:8080${p.path}/?$`));
      const sel = p.selector || 'h2';
      await expect(page.locator(sel)).toContainText(p.title);
    }
  });

  test('mobile menu toggle works', async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 667 });
    await page.goto('/');

    const toggle = page.locator('button[aria-label="Menu"]');
    if (await toggle.isVisible().catch(() => false)) {
      await toggle.click();
      await expect(page.locator('nav')).toBeVisible();
    }
  });
});
