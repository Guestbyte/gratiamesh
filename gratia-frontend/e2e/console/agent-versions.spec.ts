import { test, expect } from '@playwright/test';
import { ensureLocaleEn } from './_helpers';

// Agent versioning (docs/PLAN_AGENT_VERSIONING.md): version list in the
// editor side rail, publish flow (v1 on create), restore (creates next
// version). API-driven where the UI flow would be redundant.
test.describe('v2 agent versions', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.goto('/admin/build/agents');
    await ensureLocaleEn(page);
  });

  test('created agent has v1 and versions endpoint lists it', async ({ page }) => {
    const name = `e2e-ver-${Date.now()}`;
    await page.getByTestId('v2-agents-new').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=new/);
    await page.getByTestId('v2-agent-edit-name').fill(name);
    const createRes = page.waitForResponse(
      (r) => r.url().includes('/api/v1/agents') && r.request().method() === 'POST' && r.status() === 201,
    );
    await page.getByTestId('v2-agent-edit-save').click();
    const resp = await createRes;
    const created = (await resp.json()) as { id: string };
    await expect(page.getByTestId('v2-agent-edit-live-version')).toContainText('v1', { timeout: 10000 });

    // Versions API: exactly one entry, source create.
    const list = await page.request.get(`/api/v1/agents/${created.id}/versions`);
    expect(list.ok()).toBeTruthy();
    const data = await list.json();
    expect(data.liveVersionNumber).toBe(1);
    expect(data.hasPendingDraft).toBe(false);
    expect(data.versions).toHaveLength(1);
    expect(data.versions[0].versionNumber).toBe(1);
    expect(data.versions[0].source).toBe('create');
  });

  test('publish flow: save → PUT keeps live version; draft endpoint round-trips', async ({ page }) => {
    const name = `e2e-ver-${Date.now()}`;
    await page.goto('/admin/build/agents/edit?id=new');
    await page.getByTestId('v2-agent-edit-name').fill(name);
    const createRes = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/api/v1/agents') && r.status() === 201,
    );
    await page.getByTestId('v2-agent-edit-save').click();
    const created = (await (await createRes).json()) as { id: string };
    await expect(page.getByTestId('v2-agent-edit-live-version')).toBeVisible({ timeout: 10000 });

    // Draft round-trip: PUT /draft stores, DELETE /draft clears.
    const draftRes = await page.request.put(`/api/v1/agents/${created.id}/draft`, {
      data: { name: `${name}-draft`, system_prompt: 'draft prompt' },
    });
    expect(draftRes.ok()).toBeTruthy();
    const list1 = await (await page.request.get(`/api/v1/agents/${created.id}/versions`)).json();
    expect(list1.hasPendingDraft).toBe(true);
    expect(list1.liveVersionNumber).toBe(1);

    const discard = await page.request.delete(`/api/v1/agents/${created.id}/draft`);
    expect(discard.ok()).toBeTruthy();
    const list2 = await (await page.request.get(`/api/v1/agents/${created.id}/versions`)).json();
    expect(list2.hasPendingDraft).toBe(false);
  });

  test('restore endpoint creates next version from v1', async ({ page }) => {
    const name = `e2e-ver-${Date.now()}`;
    await page.goto('/admin/build/agents/edit?id=new');
    await page.getByTestId('v2-agent-edit-name').fill(name);
    const createRes = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/api/v1/agents') && r.status() === 201,
    );
    await page.getByTestId('v2-agent-edit-save').click();
    const created = (await (await createRes).json()) as { id: string };
    await expect(page.getByTestId('v2-agent-edit-live-version')).toBeVisible({ timeout: 10000 });

    // Publish a draft (new prompt) → v2; then restore v1 → v3.
    await page.request.put(`/api/v1/agents/${created.id}/draft`, {
      data: { name, system_prompt: 'changed prompt' },
    });
    const pub = await page.request.post(`/api/v1/agents/${created.id}/publish`, { data: {} });
    expect(pub.status()).toBe(200);

    const restore = await page.request.post(`/api/v1/agents/${created.id}/versions/1/restore`, {
      data: {},
    });
    expect(restore.status()).toBe(200);
    const restored = await restore.json();
    expect(restored.liveVersion).toBe(3);
    expect(restored.source).toBe('restore');

    // History: v3 (restore, newest), v2 (publish), v1 (create).
    const list = await (await page.request.get(`/api/v1/agents/${created.id}/versions`)).json();
    expect(list.liveVersionNumber).toBe(3);
    expect(list.versions).toHaveLength(3);
    expect(list.versions[0].versionNumber).toBe(3);
    expect(list.versions[0].source).toBe('restore');
    expect(list.versions[1].source).toBe('publish');
    expect(list.versions[2].source).toBe('create');
    // The restore applied v1 content: prompt went back to empty.
    const agent = await (await page.request.get(`/api/v1/agents/${created.id}`)).json();
    expect(agent.systemPrompt?.String ?? agent.systemPrompt ?? '').not.toBe('changed prompt');
  });

  test('side rail versions section renders rows with live badge', async ({ page }) => {
    // Pick any existing agent from the console seed.
    const rows = page.locator('tbody tr');
    await expect(rows.first()).toBeVisible({ timeout: 15000 });
    await rows.first().getByTestId('v2-agents-edit').click();
    await page.waitForURL(/\/admin\/build\/agents\/edit\/\?id=/);
    await expect(page.getByTestId('v2-agent-edit-live-version')).toBeVisible({ timeout: 15000 });
    const versions = page.getByTestId('v2-agent-edit-versions');
    await versions.locator('summary').click();
    await expect(page.getByTestId('v2-agent-edit-versions-list')).toBeVisible();
    // At least one version row exists (v1 backfill/create).
    await expect(versions.locator('.g2-aedit__version-row').first()).toBeVisible();
    await expect(page.getByTestId('v2-agent-edit-live-version')).toContainText(/v\d+/);
  });
});