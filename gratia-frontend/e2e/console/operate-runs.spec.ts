import { test, expect } from '@playwright/test';

const runID = '73ee8092-8f3f-4c22-90c0-3fc8a70a3341';

test.describe('v2 operate agent runs', () => {
  test.use({ storageState: 'e2e/.auth/user.json' });

  test.beforeEach(async ({ page }) => {
    await page.route('**/api/v1/auth/me', async (route) => {
      await route.fulfill({ json: { id: 'user-1', permissions: ['ui.admin_access', 'agents.read'] } });
    });
    await page.route('**/api/v1/agent-runs**', async (route) => {
      if (route.request().url().endsWith('/trace')) {
        await route.fulfill({ json: {
          run_id: runID,
          status: 'failed',
          error_class: 'transient_timeout',
          trace: {
            tools: [{ name: 'search_knowledge', args: '{"query":"manual"}', result: 'timed out', latency_ms: 1200 }],
            knowledge_hits: [{ ID: 'kb-1', Chunks: 2, BestScore: 0.81, Via: 'tool' }],
            error_class: 'transient_timeout',
          },
        } });
        return;
      }
      await route.fulfill({ json: {
        items: [{ id: runID, agent_id: 'bdca1d7d-4f9a-4d0b-8653-5b2c6de20827', agent_name: 'Support', status: 'failed', tokens_in: 4, tokens_out: 0, created_at: '2026-10-10T12:00:00Z', error_class: 'transient_timeout' }],
        total: 1,
        limit: 50,
        offset: 0,
      } });
    });
    await page.goto('/admin/operate/runs');
  });

  test('shows run outcomes and opens the native tool and error trace', async ({ page }) => {
    await expect(page.getByTestId('v2-operate-runs-table')).toBeVisible();
    await expect(page.getByTestId('v2-operate-runs-error-class').first()).toHaveText('transient_timeout');
    await page.getByTestId('v2-operate-runs-detail').click();
    await expect(page.getByTestId('v2-operate-runs-trace-dialog')).toBeVisible();
    await expect(page.getByTestId('v2-operate-runs-tool-name')).toHaveText('search_knowledge');
    await expect(page.getByTestId('v2-operate-runs-tool-latency')).toHaveText('1200 ms');
    await expect(page.getByTestId('v2-operate-runs-knowledge-hit')).toContainText('kb-1');
    await expect(page.getByTestId('v2-operate-runs-trace-error')).toHaveText('transient_timeout');
  });
});
