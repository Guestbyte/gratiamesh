import { test as setup, expect } from '@playwright/test';

const authFile = 'e2e/.auth/user.json';

setup('authenticate', async ({ request }) => {
  const register = await request.post('/api/v1/auth/register', {
    data: {
      email: 'playwright@gratia.mesh',
      password: 'e2e-test-pass-123',
      name: 'E2E Test',
    },
  });
  if (!register.ok() && register.status() !== 409) {
    console.log('Register failed:', register.status(), await register.text());
  }

  const login = await request.post('/api/v1/auth/login', {
    data: {
      email: 'playwright@gratia.mesh',
      password: 'e2e-test-pass-123',
    },
  });
  expect(login.ok()).toBeTruthy();

  await request.storageState({ path: authFile });
});
