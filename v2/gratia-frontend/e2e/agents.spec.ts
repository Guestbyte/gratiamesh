import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Agents CRUD', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/agents');
  });

  test('loads agents page', async ({ page }) => {
    await expect(page.locator('h2')).toHaveText('Agents');
    await expect(page.locator('#agents-table')).toBeVisible();
    await expect(page.locator('button:has-text("New Agent")')).toBeVisible();
  });

  test('create, edit and delete agent', async ({ page }) => {
    const indicator = `e2e-agent-${Date.now()}`;

    await page.click('button:has-text("New Agent")');
    await expect(page.locator('#createModal')).toBeVisible();

    await page.fill('#indicator', indicator);
    await page.fill('#name', 'E2E Test Agent');
    await page.selectOption('#agent_type', 'simple_chat');
    await page.fill('#system_prompt', 'You are a test agent.');

    const createPromise = page.waitForResponse(resp => resp.url().includes('/api/v1/agents') && resp.request().method() === 'POST');
    await page.click('#createForm button[type="submit"]');
    const createResp = await createPromise;
    expect(createResp.ok()).toBeTruthy();

    await expect(page.locator('#createModal')).toBeHidden({ timeout: 15000 });
    await expect(page.locator(`text=${indicator}`)).toBeVisible();

    const row = page.locator('tr', { hasText: indicator });
    await row.locator('button:has-text("\u270E")').click();
    await expect(page.locator('#editModal')).toBeVisible();

    await page.fill('#edit_name', 'E2E Updated Agent');
    await page.selectOption('#edit_agent_type', 'rag');
    await page.fill('#edit_system_prompt', 'Updated prompt');

    const editPromise = page.waitForResponse(resp => resp.url().includes('/api/v1/agents') && resp.request().method() === 'PUT');
    await page.click('#editForm button[type="submit"]');
    const editResp = await editPromise;
    expect(editResp.ok()).toBeTruthy();

    await expect(page.locator('#editModal')).toBeHidden({ timeout: 15000 });
    await expect(page.locator('text=E2E Updated Agent')).toBeVisible();

    const row2 = page.locator('tr', { hasText: 'E2E Updated Agent' });
    await row2.locator('button:has-text("\uD83D\uDDD1")').click();
    await expect(page.locator('#confirmDialog')).toBeVisible();
    await page.click('#confirmOk');

    await expect(page.locator(`text=E2E Updated Agent`)).toBeHidden({ timeout: 15000 });
  });
});
