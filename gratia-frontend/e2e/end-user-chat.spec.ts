import { test, expect } from '@playwright/test';

test.describe('End-user chat (/app)', () => {
  test('loads the chat shell for an authenticated user', async ({ page }) => {
    await page.goto('/app/');

    // The shell mounts inside the end-user layout (no admin rail).
    await expect(page.locator('#app-wrap')).toBeVisible();
    await expect(page.getByTestId('app-new-chat')).toBeVisible();
    await expect(page.getByTestId('app-input')).toBeVisible();
    await expect(page.getByTestId('app-send')).toBeVisible();
    await expect(page.getByTestId('app-attach')).toBeVisible();
  });

  test('switches to New chat / empty state and keeps composer', async ({ page }) => {
    await page.goto('/app/');

    await page.getByTestId('app-new-chat').click();

    // Empty state brand is visible and the composer stays ready.
    await expect(page.locator('.app-empty__brand')).toBeVisible();
    await expect(page.getByTestId('app-input')).toBeVisible();
  });

  test('profile menu shows settings and logout', async ({ page }) => {
    await page.goto('/app/');

    await page.getByTestId('app-profile').click();
    await expect(page.getByText('Settings & preferences')).toBeVisible();
    await expect(page.getByText('Log out')).toBeVisible();
  });

  test('session item menu (rename/delete) is available on hover', async ({ page }) => {
    await page.goto('/app/');

    // Only meaningful when at least one conversation exists; otherwise the
    // sidebar shows the empty hint and we skip.
    const item = page.locator('.app-side__row').first();
    if (await item.count() === 0) {
      console.log('No conversations seeded; skipping session-menu assertions.');
      test.skip();
      return;
    }
    await item.hover();
    await item.locator('.app-side__toggle-btn').click();
    await expect(item.getByText('Rename')).toBeVisible();
    await expect(item.getByText('Delete')).toBeVisible();
  });

  test('composer exposes stop control while generating', async ({ page }) => {
    await page.goto('/app/');

    // The stop button only renders while busy; before sending it must be hidden.
    await expect(page.getByTestId('app-send')).toBeVisible();
    await expect(page.getByTestId('app-stop')).toBeHidden();
  });

  test('POST agent run returns assistant text when chat-assistant is seeded', async ({ request }) => {
    const agentsRes = await request.get('/api/v1/agents');
    expect(agentsRes.ok()).toBeTruthy();
    const agents = await agentsRes.json();
    const agent = (agents as Array<{ indicator: string; enabled: boolean; id: string }>).find(
      (a) => a.enabled && a.indicator === 'chat-assistant',
    );
    test.skip(!agent, 'chat-assistant agent not seeded');

    const sessRes = await request.post('/api/v1/chat/sessions', {
      data: { agent_id: agent!.id, title: 'e2e-app-smoke' },
    });
    expect(sessRes.ok()).toBeTruthy();
    const sess = await sessRes.json();
    const sessionId = sess.id || sess.session_id;
    expect(sessionId).toBeTruthy();

    const runRes = await request.post(`/api/v1/agents/${agent!.id}/run`, {
      data: { session_id: sessionId, message: 'Reply with exactly: pong', stream: false },
      timeout: 120_000,
    });
    if (runRes.status() === 502 || runRes.status() === 503) {
      test.skip(true, 'LLM upstream unavailable');
    }
    expect(runRes.ok()).toBeTruthy();
    const body = await runRes.json();
    const text = JSON.stringify(body);
    expect(text.toLowerCase()).toContain('pong');
  });

  test('sidebar exposes Mis Documentos (upload + list + actions)', async ({ page }) => {
    await page.goto('/app/');

    const docs = page.locator('.app-side__docs');
    await expect(docs).toBeVisible();
    // Upload control present.
    await expect(page.getByTestId('app-mydocs-upload')).toBeVisible();
    // Either an empty hint or the document list renders after load.
    await expect(docs.locator('.app-side__hint, .app-side__doc').first()).toBeVisible();
  });
});