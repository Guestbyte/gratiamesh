import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

async function expectPageApiOk(
  page: import('@playwright/test').Page,
  path: string,
  apiPattern: RegExp,
) {
  const apiHit = page.waitForResponse(
    (r) => apiPattern.test(r.url()) && r.request().method() === 'GET',
    { timeout: 20000 },
  );
  await page.goto(path);
  const res = await apiHit;
  expect(res.status(), `${path} ${res.url()} → ${res.status()}`).toBeLessThan(500);
  expect(res.ok(), await res.text().catch(() => '')).toBeTruthy();
}

test.describe('Page API smoke', () => {
  test('dashboard stats API', async ({ page }) => {
    await expectPageApiOk(page, '/', /\/api\/v1\/dashboard\/stats/);
    await expect(page.getByTestId('kpi-inventory')).toBeVisible();
  });

  test('agents page', async ({ page }) => {
    await expectPageApiOk(page, '/agents', /\/api\/v1\/agents(?!\/)/);
    await expect(page.getByTestId('page-header')).toContainText('Agents');
  });

  test('users page', async ({ page }) => {
    await expectPageApiOk(page, '/users', /\/api\/v1\/users/);
    await expect(page.getByTestId('page-header')).toContainText('Users');
  });

  test('llms page', async ({ page }) => {
    await expectPageApiOk(page, '/llms', /\/api\/v1\/llm(?!\/)/);
    await expect(page.getByTestId('page-header')).toContainText('Language Models');
  });

  test('knowledge page', async ({ page }) => {
    await expectPageApiOk(page, '/knowledge', /\/api\/v1\/knowledge(?!\/)/);
    await expect(page.getByTestId('page-header')).toContainText('Knowledge');
  });

  test('datasources page', async ({ page }) => {
    await expectPageApiOk(page, '/datasources', /\/api\/v1\/datasources/);
    await expect(page.getByTestId('page-header')).toContainText('Datasources');
  });

  test('settings page', async ({ page }) => {
    await expectPageApiOk(page, '/settings', /\/api\/v1\/version/);
    await expect(page.getByTestId('page-header')).toContainText('Settings');
  });

  test('dlq page', async ({ page }) => {
    await expectPageApiOk(page, '/admin/dlq', /\/api\/v1\/admin\/dlq/);
    await expect(page.getByTestId('page-header')).toContainText('Dead Letter Queue');
  });

  test('chat page', async ({ page }) => {
    const agentsRes = page.waitForResponse(
      (r) => /\/api\/v1\/agents(?!\/)/.test(r.url()) && r.request().method() === 'GET',
      { timeout: 20000 },
    );
    const sessionsRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/chat/sessions') && r.request().method() === 'GET',
      { timeout: 20000 },
    );
    await page.goto('/chat');
    expect((await agentsRes).status()).toBeLessThan(500);
    expect((await agentsRes).ok()).toBeTruthy();
    expect((await sessionsRes).status()).toBeLessThan(500);
    expect((await sessionsRes).ok()).toBeTruthy();
    await expect(page.getByTestId('page-header')).toContainText('Chat');
  });
});

test('POST /api/v1/agents does not return 500 for valid body', async ({ request }) => {
  const indicator = `e2e-api-${Date.now()}`;
  const res = await request.post('/api/v1/agents', {
    data: {
      indicator,
      name: 'API smoke agent',
      agent_type: 'simple_chat',
      system_prompt: 'test',
      enabled: true,
      chat_memory_limit: 20,
    },
  });
  expect(res.status(), await res.text()).not.toBe(500);
  expect(res.status()).toBe(201);
  const body = await res.json();
  await request.delete(`/api/v1/agents/${body.id}`);
});
