import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test.describe('Responses API — multi-turn', () => {
  test('previous_response_id chains context', async ({ request }) => {
    const agentsRes = await request.get('/api/v1/agents');
    const agents = await agentsRes.json();
    const agent = (agents as Array<{ indicator: string; enabled: boolean }>).find(
      (a) => a.enabled && a.indicator === 'chat-assistant',
    );
    test.skip(!agent, 'chat-assistant agent not seeded');

    const model = `agent:${agent!.indicator}`;
    const turn1 = await request.post('/v1/responses', {
      data: {
        model,
        input: 'Remember this secret word: azure-mesh-42. Reply OK only.',
        max_output_tokens: 32,
      },
      timeout: 120_000,
    });
    if (!turn1.ok()) {
      test.skip(true, 'turn1 failed — upstream unavailable');
    }
    const first = await turn1.json();
    expect(first.id).toMatch(/^resp_/);

    const turn2 = await request.post('/v1/responses', {
      data: {
        model,
        input: 'What was the secret word I asked you to remember? Reply with the word only.',
        previous_response_id: first.id,
        max_output_tokens: 32,
      },
      timeout: 120_000,
    });
    expect(turn2.ok(), await turn2.text()).toBeTruthy();
    const second = await turn2.json();
    const text = JSON.stringify(second.output ?? []);
    expect(text.toLowerCase()).toContain('azure-mesh-42');
  });

  test('conversation id append + follow-up', async ({ request }) => {
    const convRes = await request.post('/v1/conversations', {
      data: { metadata: { e2e: 'multi-turn' } },
    });
    expect(convRes.ok()).toBeTruthy();
    const conv = await convRes.json();
    expect(conv.id).toMatch(/^conv_/);

    const agentsRes = await request.get('/api/v1/agents');
    const agents = await agentsRes.json();
    const agent = (agents as Array<{ indicator: string; enabled: boolean }>).find(
      (a) => a.enabled && a.indicator === 'chat-assistant',
    );
    test.skip(!agent, 'chat-assistant agent not seeded');

    const model = `agent:${agent!.indicator}`;
    const res = await request.post('/v1/responses', {
      data: {
        model,
        conversation: conv.id,
        input: 'Hello from conversation thread',
        max_output_tokens: 32,
      },
      timeout: 120_000,
    });
    if (!res.ok()) {
      test.skip(true, 'responses with conversation failed — upstream unavailable');
    }
    expect((await res.json()).id).toMatch(/^resp_/);

    const getConv = await request.get(`/v1/conversations/${conv.id}`);
    expect(getConv.ok()).toBeTruthy();
    const got = await getConv.json();
    expect(got.item_count).toBeGreaterThan(0);
  });
});
