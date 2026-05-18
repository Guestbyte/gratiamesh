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

  await request.storageState({ path: authFile });
});
