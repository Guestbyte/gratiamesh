import { test as setup, expect } from '@playwright/test';

const authFile = 'e2e/.auth/user.json';

setup('authenticate', async ({ request }) => {
  const login = await request.post('/api/v1/auth/login', {
    data: {
      email: 'root',
      password: 'root',
    },
  });
  expect(login.ok(), `login failed: ${login.status()} ${await login.text()}`).toBeTruthy();

  const state = await request.storageState();
  const host = new URL(process.env.PLAYWRIGHT_BASE_URL ?? 'http://localhost:8080').hostname;
  for (const c of state.cookies) {
    c.domain = host;
  }
  const fs = await import('node:fs/promises');
  await fs.writeFile(authFile, JSON.stringify(state, null, 2));
});
