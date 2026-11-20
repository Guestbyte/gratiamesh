# IM bridge (Telegram / Slack / Teams)

Native messaging channels are **not** product kinds yet (`agent_channels.kind` is only `api` | `web_embed`). Use a thin bot outside Gratia.

## Steps

1. Console → Build → Agents → edit → **Channels** → **Create API key** (`ch_*`, shown once).
2. Keep the IM bot token in your bot host (env/secret manager) — **never** in Gratia.
3. On each inbound IM message, call:

```bash
curl -sS https://<gratia-host>/v1/responses \
  -H "Authorization: Bearer ch_…" \
  -H "Content-Type: application/json" \
  -d '{"model":"<agent-indicator>","input":"<user text>"}'
```

4. Map `chat_id` / thread id to your own session store if you need multi-turn context beyond what you put in `input`.
5. Send the assistant text back with the IM provider API (`sendMessage`, `chat.postMessage`, …).

## Console

The Channels fold shows a **Messaging apps** callout with a copyable curl (`data-testid=v2-agent-channel-im-bridge`).

## Deferred

Native `kind=telegram|slack|teams` (sealed bot token, provider webhook verify, sticky session, outbound client). See [`PLAN_AGENT_CHANNELS.md`](PLAN_AGENT_CHANNELS.md) §2.8.1.
