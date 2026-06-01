import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Agents page', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/agents');
  });

  test('loads agents page and list API', async ({ page }) => {
    const listRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents') && r.request().method() === 'GET',
    );
    await page.reload();
    const res = await listRes;
    expect(res.status()).toBe(200);

    await expect(page.getByTestId('page-header')).toContainText('Agents');
    await expect(page.getByTestId('agents-new')).toBeVisible();
    await expect(page.locator('#agents-loading')).toBeHidden({ timeout: 15000 });
  });

  test('create agent modal opens with styled actions', async ({ page }) => {
    await page.getByTestId('agents-new').click();
    const dialog = page.locator('#createAgentModal');
    await expect(dialog).toBeVisible();
    await expect(dialog.locator('button.btn-ghost')).toHaveText('Cancel');
    await expect(dialog.locator('button.btn-primary')).toHaveText('Create');
    await expect(dialog.locator('#name')).toBeVisible();
    await expect(dialog.locator('#indicator')).toHaveCount(0);
  });

  test('creates and deletes agent', async ({ page }) => {
    const agentName = `E2E Agent ${Date.now()}`;

    await page.getByTestId('agents-new').click();
    await expect(page.locator('#createAgentModal')).toBeVisible();

    await page.fill('#name', agentName);
    await page.selectOption('#agent_type', 'leaf');
    await page.fill('#system_prompt', 'You are a test agent.');

    const createPromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents') && r.request().method() === 'POST',
    );
    await page.locator('#createForm button[type="submit"]').click();
    const createResp = await createPromise;
    expect(createResp.status(), await createResp.text()).toBe(201);

    await expect(page.locator('#createAgentModal')).toBeHidden({ timeout: 10000 });
    await expect(page.getByText(agentName)).toBeVisible({ timeout: 15000 });

    const row = page.locator('tr', { hasText: agentName });
    await row.locator('button:has-text("\uD83D\uDDD1")').click();
    await expect(page.locator('#confirmAgentModal')).toBeVisible();
    const deletePromise = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents/') && r.request().method() === 'DELETE',
    );
    await page.locator('#confirmAgentModal button.btn-danger').click();
    const deleteResp = await deletePromise;
    expect(deleteResp.ok()).toBeTruthy();

    await expect(page.getByText(agentName)).toBeHidden({ timeout: 15000 });
  });
});
