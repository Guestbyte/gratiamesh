# Manual test plan — Responses API + Playground

> **When to use:** after deploying on k3s-dev (`make dev`) with migrations `00038`/`00039` applied.  
> **Reference:** [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · OpenAPI: https://gratiamesh.local/docs

There are **two distinct chat UIs**:

| UI | Route | API |
|----|------|-----|
| **LLM Playground** (tab on LLMs) | `/llms` → **Playground** tab | `POST /v1/responses` ✅ |
| **PlayGround sessions** | `/playground` | `POST /api/v1/playground/sessions/{id}/run` (internal) |

This plan validates **`/v1/responses`** (curl + LLMs Playground tab) and **`/playground` session regression**.

> **Important:** UI is served from `go:embed` (`internal/static/web/dist/`). After changing `gratia-frontend/src/` or `public/lib/`, run `make frontend-embed` (requires **Node ≥ 22.12**). Without embed, the browser may keep loading old JS with `/v1/chat/completions`.

---

## 0. Preparation (5 min)

```bash
cd deploy/k3s-dev
make dev                    # cluster + air
make seed                   # optional: demo agent + LLM (OPENROUTER_API_KEY in .env)
curl -fsSk https://gratiamesh.local/health   # status ok, bifrost ok, db ok
# After frontend changes (only if you touched src/):
# PATH="$HOME/.nvm/versions/node/v22.12.0/bin:$PATH" make frontend-embed
```

Seed credentials: `root` / `root` (rotate in prod).

Get programmatic API key (recommended for `/v1/*`):

1. Login UI → https://gratiamesh.local/login  
2. **Users** → user `root` → copy/regenerate API key (`sl_...`).

Export:

```bash
export GM=https://gratiamesh.local
export KEY='sl_...'   # or use JWT cookie via browser
```

---

## 1. Auth and basic routes

| # | Action | Expected |
|---|--------|----------|
| 1.1 | `POST /v1/responses` without `Authorization` | **401** |
| 1.2 | `GET /openapi.json` → find `createResponse` | Routes `/v1/responses`, `/v1/conversations` |
| 1.3 | Swagger https://gratiamesh.local/docs | **Responses** section visible |

```bash
curl -sk -o /dev/null -w '%{http_code}\n' -X POST "$GM/v1/responses" \
  -H 'Content-Type: application/json' -d '{"model":"x","input":"hi"}'
# → 401
```

---

## 2. LLM passthrough (W1)

Requirement: at least one LLM in **LLMs** with API key and `enabled=true` (or `make seed`).

| # | Action | Expected |
|---|--------|----------|
| 2.1 | Non-stream LLM | **200**, `object: response`, `usage.input_tokens` ≥ 0 |
| 2.2 | Stream LLM | SSE `response.completed` with usage |
| 2.3 | GET Bifrost response (id not `resp_`) | Passthrough 200 or consistent 404 |
| 2.4 | Low user quota (Settings) | **403** `token_quota_exceeded` after several POSTs |

```bash
curl -sk "$GM/v1/responses" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"model":"LLM_NAME","input":"Say hello in one word","max_output_tokens":32}'
```

Check **Metrics** / **Dashboard activity**: row `source=responses`, `operation=chat`.

---

## 3. Native agent (W2)

Requirement: enabled agent (e.g. `gratia-assistant`; legacy seed `chat-assistant`); model `agent:INDICATOR` or `INDICATOR` (legacy without prefix also resolves).

| # | Action | Expected |
|---|--------|----------|
| 3.1 | `POST` agent non-stream | **200**, `id` prefix `resp_`, `output[]` with `message` |
| 3.2 | `GET /v1/responses/{resp_...}` | JSON from PG (same output) |
| 3.3 | `DELETE /v1/responses/{resp_...}` | `deleted: true`; later GET 404 |
| 3.4 | Body with `tools: [...]` | **400** (tools come from agent, not body) |
| 3.5 | Agent with `require_rag_citation` without hits | **422** (chat parity) |
| 3.6 | Agent with low `spend_cap` on long run | Abort by supervisor (not confused with 403 quota) |

```bash
curl -sk "$GM/v1/responses" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"model":"agent:INDICATOR","input":"ping","max_output_tokens":256}'
```

Activity: `source=responses_agent`, `agent_id` populated.

---

## 4. Multi-turn (W3)

| # | Action | Expected |
|---|--------|----------|
| 4.1 | Turn 1 agent → save `id` (`resp_...`) | 200 |
| 4.2 | Turn 2 same agent + `previous_response_id` | Response uses context (mentions turn 1 data) |
| 4.3 | Turn 2 different agent | **400** model mismatch |
| 4.4 | `POST /v1/conversations` → `conv_...` | 200 |
| 4.5 | `POST /v1/responses` + `"conversation":"conv_..."` | Items append; coherent multi-turn |

```bash
R1=$(curl -sk "$GM/v1/responses" -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"model":"agent:INDICATOR","input":"My favorite color is blue."}' | jq -r .id)

curl -sk "$GM/v1/responses" -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d "{\"model\":\"agent:INDICATOR\",\"input\":\"What is my favorite color?\",\"previous_response_id\":\"$R1\"}"
```

---

## 5. LLM Playground UI (`/llms` → Playground tab)

| # | Action | Expected |
|---|--------|----------|
| 5.1 | Login → **LLMs** → **Playground** tab | Subtitle `via POST /v1/responses` |
| 5.2 | DevTools → Network → send message | `POST /v1/responses` **200** (not `/v1/chat/completions`) |
| 5.3 | Seed model `lfm-2.5-1.2b-instruct-free`, non-stream | Assistant message in chat |
| 5.4 | Enable **Streaming** → send message | SSE `response.*`; text in chat |
| 5.5 | Hard refresh (Ctrl+Shift+R) if you do not see `/v1/responses` | Stale embedded JS → `make frontend-embed` |

Verify request body: `{"model":"<llm.name>","input":"...","stream":false}` (+ `instructions` if system prompt).

---

## 6. PlayGround sessions regression (`/playground`)

Session UI still uses internal API; validate no regression.

| # | Action | Expected |
|---|--------|----------|
| 6.1 | Login → **Playground** → new LLM session | Assistant message OK |
| 6.2 | New **agent** session | Run OK, tokens in dashboard |
| 6.3 | Image attachment (if vision agent) | No 502 |
| 6.4 | Delete session | `gmConfirm` modal, session removed |
| 6.5 | Legacy **Chat** `/v1/chat/completions` same agent | Still **200** (compat) |

---

## 7. Cross FinOps

| # | Action | Expected |
|---|--------|----------|
| 7.1 | User quota 500/day → mix LLM Playground tab + curl `/v1/responses` | Same pool; 403 when `used+estimated ≥ limit` |
| 7.2 | LLM-only quota | `subject=llm` in 403 Responses |
| 7.3 | Agent quota | `subject=agent` on agent Responses path |
| 7.4 | After 403 | No new usage row for blocked request |

Settings → Default user token quota → Save. Repeat POST until 403.

---

## 8. Closing checklist

- [ ] 1.x Auth/OpenAPI OK  
- [ ] 2.x LLM Responses OK (+ quota)  
- [ ] 3.x Native agent OK (+ GET/DELETE PG)  
- [ ] 4.x Multi-turn `previous_response_id` OK  
- [ ] 5.x LLM Playground `/llms` → `POST /v1/responses` in Network  
- [ ] 6.x PlayGround sessions `/playground` regression OK  
- [ ] 7.x FinOps same pool OK  

Note in issue/PR: LLM model, agent indicator, Dashboard activity screenshots (`responses` / `responses_agent`).

---

## 9. Troubleshooting

| Symptom | Likely cause |
|---------|----------------|
| Network shows `/v1/chat/completions` on LLM Playground tab | Stale embed → `make frontend-embed` (Node ≥ 22.12) + hard refresh |
| `model not found` | No seed; create LLM/agent in UI |
| `401 missing token` | Use `Bearer sl_*` or cookie after login |
| Bifrost 502 on LLM | LLM without API key / provider down |
| Agent 502 | Agent LLM misconfigured |
| `response not found` on GET `resp_*` | 30d TTL or deleted; different user |
| Health `storage unavailable` | SeaweedFS starting; retry in 1 min |
| `make seed` SSL fails | Install mkcert CA (`make mkcert-install`) or seed via `http://localhost:8080` with port-forward |