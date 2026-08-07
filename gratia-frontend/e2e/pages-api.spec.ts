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

  test('jobs page', async ({ page }) => {
    await expectPageApiOk(page, '/admin/jobs', /\/api\/v1\/admin\/background-jobs/);
    await expect(page.getByTestId('page-header')).toContainText('Background Jobs');
  });

  test('playground page', async ({ page }) => {
    const agentsRes = page.waitForResponse(
      (r) => /\/api\/v1\/agents(?!\/)/.test(r.url()) && r.request().method() === 'GET',
      { timeout: 20000 },
    );
    const sessionsRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/playground/sessions') && r.request().method() === 'GET',
      { timeout: 20000 },
    );
    await page.goto('/playground');
    expect((await agentsRes).status()).toBeLessThan(500);
    expect((await agentsRes).ok()).toBeTruthy();
    expect((await sessionsRes).status()).toBeLessThan(500);
    expect((await sessionsRes).ok()).toBeTruthy();
    await expect(page.getByTestId('page-header')).toContainText('PlayGround');
  });
});
test('POST /api/v1/agents does not return 500 for valid body', async ({ request }) => {
  const res = await request.post('/api/v1/agents', {
    data: {
      name: `API smoke agent ${Date.now()}`,
      agent_type: 'leaf',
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
