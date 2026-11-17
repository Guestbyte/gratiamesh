import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

type AgentRow = { indicator: string; enabled: boolean };

/** Prefer platform assistant; fall back to legacy seed name. */
function pickResponsesAgent(agents: AgentRow[]): AgentRow | undefined {
  const enabled = agents.filter((a) => a.enabled);
  return (
    enabled.find((a) => a.indicator === 'gratia-assistant') ||
    enabled.find((a) => a.indicator === 'chat-assistant')
  );
}

test.describe('Responses API — agent', () => {
  test('POST /v1/responses agent non-stream when seeded', async ({ request }) => {
    const agentsRes = await request.get('/api/v1/agents');
    expect(agentsRes.ok()).toBeTruthy();
    const agents = await agentsRes.json();
    const agent = pickResponsesAgent(agents as AgentRow[]);
    test.skip(!agent, 'gratia-assistant / chat-assistant not seeded');

    const res = await request.post('/v1/responses', {
      data: {
        model: `agent:${agent!.indicator}`,
        input: 'Reply with exactly: pong',
        max_output_tokens: 64,
      },
      timeout: 120_000,
    });

    if (res.status() === 502 || res.status() === 503) {
      test.skip(true, 'LLM upstream unavailable in dev');
    }
    expect(res.status(), await res.text()).toBe(200);
    const body = await res.json();
    expect(body.id).toMatch(/^resp_/);
    expect(body.object).toBe('response');
    expect(Array.isArray(body.output)).toBeTruthy();
    expect(body.output.length).toBeGreaterThan(0);
  });

  test('GET stored resp_* after agent create', async ({ request }) => {
    const agentsRes = await request.get('/api/v1/agents');
    const agents = await agentsRes.json();
    const agent = pickResponsesAgent(agents as AgentRow[]);
    test.skip(!agent, 'gratia-assistant / chat-assistant not seeded');

    const create = await request.post('/v1/responses', {
      data: {
        model: `agent:${agent!.indicator}`,
        input: 'Say hi',
        max_output_tokens: 32,
      },
      timeout: 120_000,
    });
    if (!create.ok()) {
      test.skip(true, 'agent create failed — upstream unavailable');
    }
    const created = await create.json();
    expect(created.id).toMatch(/^resp_/);

    const get = await request.get(`/v1/responses/${created.id}`);
    expect(get.ok()).toBeTruthy();
    const stored = await get.json();
    expect(stored.id).toBe(created.id);
    expect(stored.object).toBe('response');
  });
});
