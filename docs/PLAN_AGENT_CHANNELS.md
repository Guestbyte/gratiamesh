# Technical plan — Agent channels (API + Embed)

> Status: **implemented (MVP)** · 2026-11-17 · API `ch_*` + web embed.  
> Context: [`CHANNELS_RESEARCH.md`](CHANNELS_RESEARCH.md) · webhooks already in product (`Operate → Webhooks`, [`FLOWS.md`](FLOWS.md)).

## 0. “Webhook channel” vs what already exists

**There is no pending webhook plan.** The product already has:

| Already exists | Where |
|-----------|--------|
| Inbound trigger (`agent_prompt` / `tool_invoke`) | `POST /api/v1/hooks/{id}` · HMAC · rate · allowlist |
| Admin UI | `/admin/operate/webhooks` · “+ New inbound trigger” |
| Outbound subscriptions | Same flows / worker `WebhookDeliveryJob` |
| Platform tools | `gm_create_webhook_trigger`, etc. |

What the research called “channel 3” **is not new engine work**: at most a shortcut on the agent page (“Create inbound trigger for this agent”) reusing current CRUD with pre-filled `agent_id`.

| | Webhooks (today) | “Webhook channel” (idea) |
|--|----------------|------------------------|
| Engine | Complete | The same |
| UX | Operate → Webhooks (global) | Entry from the agent |
| Value | Event governance | Discoverability |
| Channel MVP? | **Out** — already solved | Optional UX later, does not block 1–2 |

---

## 1. API channel — technical plan

### 1.1 Functional goal

From the agent, admin gets in one click:

- URL (`/v1/responses` or `/v1/chat/completions`)
- `model` = agent public id (already resolves via `resolveChatTarget`)
- usable credential
- curl snippet / minimal example
- ability to **pause** or **rotate** that credential without touching the agent

Today: `sl_*` is **per user** (Manage → Users), not “agent channel”. The HTTP pipe already exists.

### 1.2 MVP scope (recommended)

**Option A — UI pack only (minimum)**  
No migration. Agent page → Channels tab → “API”:

- Shows base URL + `model=<agent public id>`
- “Use / regenerate my `sl_*`” (existing user key flow) **or** “paste a service user key”
- curl snippet + docs link
- Status: “documented / ready to integrate” (no `channel` object in DB)

Complexity: **S** · ~80–150 LOC (UI + i18n + E2E smoke) · **low** risk · surface `gratia-frontend` agents UI.

**Option B — Scoped channel credential (real product)**  
Light table `agent_channels` (or `agent_api_channels`):

| Field | Note |
|-------|------|
| `id`, `agent_id`, `name` | |
| `kind` = `api` | |
| `key_hash` / `key_prefix` | show-once on create/rotate |
| `enabled`, `created_by`, timestamps | |
| optional `expires_at`, `last_used_at` | |

Auth: middleware on `/v1/*` accepts `ch_*` (or reuses `sl_*` with `agent_id` claim) and **rejects** if requested `model` ≠ channel agent (or disallowed LLM).

Complexity: **M** · ~250–400 LOC (migration + auth + handlers + UI + tests) · **medium** risk (auth path) · surface `migrations/`, `auth/middleware`, `handlers/responses*`, `handlers/chat_completions*`, agent UI.

### 1.3 Plan decision

**MVP = Option A now; B when isolating keys per agent/integrator is needed.**  
A unlocks “admin creates API channel” without touching trust boundary. B is the upgrade when multiple integrators must not share one user's `sl_*`.

### 1.4 Out of scope (API)

- Per-channel rate limit distinct from global  
- FinOps quotas per channel  
- OAuth client credentials  
- Browser→`/v1` CORS proxy (browser must not carry secret; that is Embed)

### 1.5 Verification

- E2E: open agent → Channels → snippet visible  
- Manual: curl with `sl_*` + `model=<agent>` → 200 on `/v1/responses`  
- If B: auth test “agent A key cannot call agent B model”

---

## 2. Embed channel — technical plan

### 2.1 Functional goal

Admin gets an **HTML snippet** (iframe) to paste on another site. Visitor chats with that agent without entering the Console. Branding reuses brand pack / agent avatar.

### 2.2 Pieces

```
External site
  └─ <iframe src="https://<host>/embed/{channel_id}?…">
        └─ minimal shell (composer + threads)
              └─ chat API (sessions/run SSE) authenticated by channel token
```

### 2.3 Data model

Table `agent_channels` (shared with API B) or embed-only:

| Field | Note |
|-------|------|
| `id` (public uuid in URL) | |
| `agent_id` | fixed; embed does not allow changing agent |
| `kind` = `web_embed` | |
| `name`, `enabled` | |
| `token_hash` / secret | for session token minting |
| `allowed_origins` | list; validate `Origin`/`Referer` or CSP `frame-ancestors` |
| `require_auth` | MVP: `false` = guest token; `true` = Gratia session required (phase 2) |
| optional branding overrides | title, welcome; color from brand pack |

### 2.4 Auth (minimum secure MVP)

1. Admin creates channel → receives `channel_id` + **secret** (show-once) **or** signed URL only.  
2. Public embed page **does not** include the secret in HTML.  
3. Flow:
   - iframe loads `/embed/{id}` (static HTML)
   - JS calls `POST /api/v1/embed/{id}/session` (no secret in browser)
   - API issues short-lived **channel guest** JWT/cookie if:
     - channel `enabled`
     - origin in `allowed_origins` (if list non-empty)
     - rate limit OK
   - That token may only: create session **for that agent_id**, send messages, SSE

Same lesson as Copilot Studio Direct Line: **server-side secret / short token**, not secret in the iframe.

Even lazier variant (demo only): opaque token in query URL, rotatable, no `allowed_origins`. Document as **unsafe for the public internet**.

### 2.5 UI shell

- Astro route `src/pages/embed/[id].astro` (prerender + inline JS) **or** API-served route with minimal SPA.
- Reuse `/app` composer/SSE minimally (no AdminLayout, no multi-agent selector).
- `X-Frame-Options` / CSP: allow framing only when origins are OK.

### 2.6 Admin UX

Agent page → Channels → Embed:

1. Name + allowed origins  
2. Create → show iframe snippet + “copy”  
3. Enable/disable · rotate token · view last_used  

### 2.7 Complexity

| Slice | Complexity | ~LOC | Risk | Surface |
|-------|-------------|------|--------|------------|
| 2a Data + session mint + deny cross-agent | **M** | ~300–450 | medium (guest auth) | migration, auth, embed handlers |
| 2b `/embed` shell + admin snippet | **M** | ~250–400 | medium (XSS/clickjacking) | frontend embed + agent UI + CSP |
| 2a+2b together (usable MVP) | **L** | ~550–850 | medium | above + E2E |
| SSO in embed / real users | **L+** | — | high | OIDC + deep link | **out of MVP** |

### 2.8 Out of scope (Embed MVP)

- Teams / Slack / Telegram / WhatsApp as **native** `agent_channels.kind`  
- Adaptive cards  
- Multi-agent selector in iframe  
- HITL inbox  
- Anonymous without rate limit or origins (prod)

### 2.8.1 IM bridge (shipped docs + Console hint)

Until a native IM kind exists, operators connect messaging apps with a **thin external bot**:

1. Create an **API** channel on the agent (`ch_*`, show-once).
2. Bot receives IM updates (Telegram/Slack/…) and keeps `chat_id` ↔ conversation state **outside** Gratia.
3. Bot calls `POST /v1/responses` with `Authorization: Bearer ch_…` and `model=<agent indicator>`.
4. Bot posts the assistant text back via the IM provider API.

**Do not** store IM bot tokens in Gratia. Console: Agent → Channels → “Messaging apps” callout + copyable curl (`data-testid=v2-agent-channel-im-bridge`).

Native `kind=telegram|slack|teams` remains **deferred** (secrets sealing, webhook verify, sticky session, outbound client).

### 2.9 Verification

- Unit: mint token; disallowed origin → 403; disabled channel → 404/403  
- E2E: create channel → open `/embed/{id}` → send message → SSE responds  
- Manual: local HTML page with iframe + origin allowlist  

---

## 3. Implementation order

| Step | What | Complexity / ~LOC / risk |
|------|-----|------------------------------|
| **P0** | API channel Option A (UI pack on agent page) | **S** / ~100 / low |
| **P1** | Embed channel 2a+2b | **L** / ~600–800 / medium |
| **P2** | API Option B (scoped `ch_*` keys) if A is insufficient | **M** / ~300 / medium |
| **—** | Webhook shortcut from agent | **S** / ~50 UI / low — **does not block**; webhooks live in Operate |

Single `agent_channels` entity from P1 avoids two schemas; P0 can live without a table.

## 4. Definition of done

1. Admin copies API channel curl and gets an agent response.  
2. Admin pastes iframe on a test page and chats (that agent only).  
3. Disabling the channel stops embed and (if B) the channel API key.  
4. Webhooks remain in Operate; engine is not duplicated.

## 5. Relation to Azure / Foundry

Does not require Azure resources. Parallelism is **product** (Studio Channels / Foundry publish), not landing zone. Teams = later phase (Activity + Entra).

---

## 6. Post-MVP gaps — closed (waves 2026-11-17)

| Area | Status |
|------|--------|
| **Audit** | `audit.Record` on create/update/rotate/delete (handler + `gm_*`). |
| **KPIs** | `platform.channels` / `channels_enabled` + Operate/Manage overview cards. |
| **Prometheus** | `gratia_agent_channel_events_total{event,kind}`. |
| **Grafana** | Views `gratia_metrics.v_agent_channels*` (mig `00117`) + Overview/Agent panels. |
| **Assistant** | `gm_agent_channels_*` (+ tool_core summary/list). |
| **CLI** | `gratiamesh get agent-channels <agent>`; CRUD via `api`. |
| **Usage** | `usage_log` metadata `channel_id` / `channel_kind` from scope. |
| **Docs** | PRODUCT_MAP / CLI / PLATFORM_ASSISTANT / this §. |

Process skill (for new features): `.cursor/skills/gratiamesh-feature-surface/SKILL.md`.