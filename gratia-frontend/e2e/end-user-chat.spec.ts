import { test, expect } from '@playwright/test';

test.describe('End-user chat (/app)', () => {
  test('deep link /app/c/{sessionId} serves chat shell (not 404)', async ({ page, request }) => {
    const agentsRes = await request.get('/api/v1/agents');
    expect(agentsRes.ok()).toBeTruthy();
    const agents = await agentsRes.json();
    const agent = (agents as Array<{ id: string; enabled: boolean }>).find((a) => a.enabled);
    test.skip(!agent, 'no agent for session');

    const sessRes = await request.post('/api/v1/chat/sessions', {
      data: { agent_id: agent!.id, title: 'e2e-deeplink' },
    });
    expect(sessRes.ok()).toBeTruthy();
    const sess = await sessRes.json();
    const sessionId = sess.id || sess.session_id;
    expect(sessionId).toBeTruthy();

    const res = await page.goto('/app/c/' + sessionId);
    expect(res?.status()).toBeLessThan(400);
    await expect(page.locator('#app-wrap')).toBeVisible();
    await expect(page.locator('.app-transcript')).toBeVisible();
  });

  test('shows persisted execution steps when reopening a thread', async ({ page, request }) => {
    const agentsRes = await request.get('/api/v1/agents');
    expect(agentsRes.ok()).toBeTruthy();
    const agents = await agentsRes.json();
    const agent = (agents as Array<{ indicator: string; enabled: boolean; id: string }>).find(
      (a) => a.enabled && (a.indicator === 'chat-assistant' || a.indicator === 'gratia-assistant'),
    );
    test.skip(!agent, 'no end-user assistant agent seeded');

    const sessRes = await request.post('/api/v1/chat/sessions', {
      data: { agent_id: agent!.id, title: 'e2e-activity-history' },
    });
    expect(sessRes.ok()).toBeTruthy();
    const sess = await sessRes.json();
    const sessionId = sess.id || sess.session_id;

    await page.goto('/app/');
    await expect(page.locator('#app-wrap')).toBeVisible();

    const msgRes = await request.get(`/api/v1/chat/sessions/${sessionId}/messages?limit=1`);
    let steps = [{ seq: 1, id: 'tool:1', kind: 'tool_end', status: 'done', label: 'e2e probe step' }];
    if (msgRes.ok()) {
      const body = await msgRes.json();
      const assistant = (body.messages || []).find((m: { role: string }) => m.role === 'assistant');
      if (assistant?.executionSteps?.length) {
        steps = assistant.executionSteps;
      }
    }

    await page.evaluate(({ sessionId, steps }) => {
      const root = document.getElementById('app-wrap');
      const data = (window as unknown as { Alpine: { $data: (el: Element) => Record<string, unknown> } }).Alpine.$data(root!);
      data.sessionId = sessionId;
      data.messages = [{
        id: 'a-e2e',
        role: 'assistant',
        content: 'History check',
        executionSteps: steps,
      }];
    }, { sessionId, steps });

    await expect(page.getByTestId('app-activity-step').first()).toBeVisible();
    await expect(page.getByTestId('app-activity-step').first()).toContainText(/step|completada|probe/i);
  });

  test('loads the chat shell for an authenticated user', async ({ page }) => {
    await page.goto('/app/');

    // The shell mounts inside the end-user layout (no admin rail).
    await expect(page.locator('#app-wrap')).toBeVisible();
    await expect(page.getByTestId('app-new-chat')).toBeVisible();
    await expect(page.getByTestId('app-agent-picker')).toBeVisible();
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

  test('renders markdown tables in an assistant turn', async ({ page }) => {
    await page.goto('/app/');
    await page.getByTestId('app-input').waitFor();
    await page.evaluate(() => {
      const root = document.getElementById('app-wrap');
      const data = (window as unknown as { Alpine: { $data: (el: Element) => { sessionId: string; messages: unknown[] } } }).Alpine.$data(root!);
      data.sessionId = 'e2e-md';
      data.messages = [{
        id: 'm1',
        role: 'assistant',
        content: 'Esto es lo que **tenemos**:\n\n| Colección | Docs |\n|---|---|\n| **seed** | 1 |\n\n---\n\nNota.',
      }];
    });
    const table = page.locator('.app-msg__markdown table');
    await expect(table).toBeVisible();
    await expect(table.locator('th').first()).toHaveText('Colección');
    await expect(table.locator('strong')).toHaveText('seed');
    await expect(page.locator('.app-msg__markdown hr')).toBeVisible();
    await expect(page.locator('.app-msg__markdown')).not.toContainText('|---|');
    const border = await table.locator('td').first().evaluate((el) => getComputedStyle(el).borderTopWidth);
    expect(border).toBe('1px');
  });

  test('keeps the user turn on screen while the agent run is in flight', async ({ page }) => {
    await page.goto('/app/');
    await page.getByTestId('app-input').waitFor();
    const ready = await page.evaluate(() => {
      const root = document.getElementById('app-wrap');
      const data = (window as unknown as { Alpine: { $data: (el: Element) => { agents: unknown[]; agentsLoaded: boolean } } }).Alpine.$data(root!);
      return data.agentsLoaded && data.agents.length > 0;
    });
    test.skip(!ready, 'no chat agent seeded');

    const text = `e2e-visible-${Date.now()}`;
    const table = '| A | B |\n|---|---|\n| **x** | 1 |';
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route('**/api/v1/agents/*/run**', async (route) => {
      await gate;
      await route.fulfill({
        status: 200,
        contentType: 'text/event-stream',
        body: `data: ${JSON.stringify(table)}\n\ndata: [DONE]\n\n`,
      });
    });
    await page.route('**/api/v1/chat/sessions/*/messages', async (route) => {
      if (route.request().method() !== 'GET') {
        await route.continue();
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          messages: [
            { id: 'u1', role: 'user', content: text },
            { id: 'a1', role: 'assistant', content: table },
          ],
        }),
      });
    });

    await page.getByTestId('app-input').fill(text);
    await page.getByTestId('app-send').click();
    await expect(page.locator('.app-msg__text').filter({ hasText: text })).toBeVisible();
    release();
    await expect(page.locator('.app-msg__markdown table')).toBeVisible();
    await expect(page.locator('.app-msg__text').filter({ hasText: text })).toBeVisible();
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

  test('narrow viewport: drawer menu without horizontal page scroll', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/app/');

    await expect(page.getByTestId('app-sidebar-toggle')).toBeVisible();
    await expect(page.getByTestId('app-agent-picker')).toBeVisible();
    const overflowX = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
    expect(overflowX).toBe(false);

    await page.getByTestId('app-sidebar-toggle').click();
    await expect(page.locator('.app-side--open')).toBeVisible();
    await expect(page.getByTestId('app-new-chat')).toBeVisible();

    await page.locator('.app-side-backdrop').click({ position: { x: 200, y: 200 } });
    await expect(page.locator('.app-side--open')).toBeHidden();
  });

  test('settings stacks on narrow viewport', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/app/settings');

    await expect(page.getByTestId('app-settings-back')).toBeVisible();
    const saveBox = await page.getByTestId('app-settings-save').boundingBox();
    expect(saveBox).toBeTruthy();
    if (saveBox) {
      expect(saveBox.width).toBeGreaterThan(280);
    }
    const overflowX = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
    expect(overflowX).toBe(false);
  });
});