import { test, expect } from '@playwright/test';

const CASES: { from: string; to: RegExp }[] = [
  { from: '/', to: /\/v2\/?$/ },
  { from: '/login', to: /\/v2\/login\/?/ },
  { from: '/agents', to: /\/v2\/build\/agents\/?/ },
  { from: '/knowledge', to: /\/v2\/discover\/knowledge\/?/ },
  { from: '/admin/jobs', to: /\/v2\/operate\/jobs\/?/ },
  { from: '/chat?agent=x', to: /\/v2\/build\/playground\/?\?agent=x/ },
];

for (const { from, to } of CASES) {
  test(`legacy ${from} → Console`, async ({ page }) => {
    await page.goto(from);
    await expect(page).toHaveURL(to);
  });
}
