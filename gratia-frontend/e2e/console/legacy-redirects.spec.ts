import { test, expect } from '@playwright/test';

const CASES: { from: string; to: RegExp }[] = [
  { from: '/login', to: /\/admin\/login\/?/ },
  { from: '/agents', to: /\/admin\/build\/agents\/?/ },
  { from: '/knowledge', to: /\/admin\/discover\/knowledge\/?/ },
  { from: '/admin/jobs', to: /\/admin\/operate\/jobs\/?/ },
  { from: '/chat?agent=x', to: /\/admin\/build\/playground\/?\?agent=x/ },
  { from: '/admin/build/agents', to: /\/admin\/build\/agents\/?/ },
];

for (const { from, to } of CASES) {
  test(`legacy ${from} → Console`, async ({ page }) => {
    await page.goto(from);
    await expect(page).toHaveURL(to);
  });
}
