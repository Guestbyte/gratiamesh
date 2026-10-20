import { test, expect } from '@playwright/test';

test.describe('Responses API', () => {
  test('POST /v1/responses without auth returns 401', async ({ playwright }) => {
    const baseURL = process.env.PLAYWRIGHT_BASE_URL ?? 'http://localhost:8080';
    const anon = await playwright.request.newContext({
      baseURL,
      ignoreHTTPSErrors: true,
      storageState: { cookies: [], origins: [] },
    });
    try {
      const res = await anon.post('/v1/responses', { data: { model: 'any', input: 'hi' } });
      expect(res.status(), await res.text()).toBe(401);
    } finally {
      await anon.dispose();
    }
  });

  test.describe('authenticated', () => {
    test.use({ storageState: 'e2e/.auth/user.json' });

    test('invalid JSON returns 400', async ({ request }) => {
      const res = await request.post('/v1/responses', {
        headers: { 'Content-Type': 'application/json' },
        data: '{',
      });
      expect(res.status()).toBe(400);
    });

    test('missing model returns 400', async ({ request }) => {
      const res = await request.post('/v1/responses', {
        data: { input: 'hello' },
      });
      expect(res.status()).toBe(400);
      const body = await res.json();
      expect(body.error?.message || body.error).toBeTruthy();
    });

    test('unknown model returns 400', async ({ request }) => {
      const res = await request.post('/v1/responses', {
        data: { model: 'nonexistent-model-e2e', input: 'hello' },
      });
      expect(res.status()).toBe(400);
    });

    test('POST /v1/conversations creates conversation', async ({ request }) => {
      const res = await request.post('/v1/conversations', {
        data: { metadata: { e2e: true } },
      });
      expect(res.ok()).toBeTruthy();
      const body = await res.json();
      expect(body.id).toMatch(/^conv_/);
      expect(body.object).toBe('conversation');
    });
  });
});
