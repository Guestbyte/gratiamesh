# Plan de implementación — OpenAI Responses API (nativo)

> **Estado:** **implementado W1–W4 (ago 2026)** · tab Playground `/llms` → `/v1/responses`; `/playground` sesiones = API interna · embed: `make frontend-embed` (Node ≥ 22.12)  
> **North star:** Responses como API agentic **primaria** (modelo Azure Foundry Agents v2), no solo passthrough LLM  
> **Dependencia:** Bifrost OSS ≥ v1.3.0 · Eino runtime interno (sin cambio de boundary)  
> **Referencias:** [Foundry runtime components](https://learn.microsoft.com/en-us/azure/foundry/agents/concepts/runtime-components) · SofIA `proxy/src/endpoints/responses.py` (solo LLM; GM va más lejos)  
> **Relacionado:** [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`EINO_RESEARCH_AND_PLAN.md`](EINO_RESEARCH_AND_PLAN.md)

---

## 1. Objetivo y north star

### 1.1 Hoy vs objetivo

| | Hoy (GM) | Objetivo **nativo** |
|---|----------|---------------------|
| API agentic externa | `POST /v1/chat/completions` (`model: agent:*`) | **`POST /v1/responses`** (mismo `model: agent:*`) |
| API LLM externa | chat completions | **Responses** (Bifrost passthrough) |
| Estado conversación | `chat_sessions` + messages (playground) | **`conversation` + `previous_response_id`** gobernado en PG |
| Recurso agente | `gratia.agents` | Igual — **Agent** en terminología Foundry |
| Unidad de ejecución | 1 request chat completion | **Response** (1 turno; puede encadenar vía conversation) |
| Chat completions | Canónico | **Compat legacy** — mantener, no promover en docs nuevas |

### 1.2 Modelo Foundry → GratiaMesh

```mermaid
flowchart TB
  subgraph foundry["Azure Foundry (referencia)"]
    FA[Agent resource]
    FC[Conversation]
    FR[Response POST /v1/responses]
    FA --> FR
    FC --> FR
  end

  subgraph gm["GratiaMesh (objetivo)"]
    GA["gratia.agents"]
    GC["gratia.conversations + items"]
    GR["handlers.Responses"]
    GA --> GR
    GC --> GR
    GR -->|LLM| BF[Bifrost /v1/responses]
    GR -->|agent| ER[agentrun.Run → Eino]
  end
```

| Foundry | GratiaMesh | Fase |
|---------|------------|------|
| **Agent** (instrucciones, tools, model) | `gratia.agents` + tools/knowledge links | Ya existe |
| **Conversation** (historial server-side) | `gratia.conversations` + `conversation_items` | **W3 (R6)** |
| **Response** (ejecución) | Handler `CreateResponse` + store `response_records` | **W1–W2** |
| Hosted agent `/responses` | Mismo endpoint `/v1/responses` | **W2** |
| Platform tools (file search, MCP…) | Tools GM + MCP servers | Parcial hoy |

**Principio:** el runtime Eino **no** pasa a Responses upstream; Responses es la **fachada OpenAI** hacia el cliente. Por dentro, agentes siguen en `BifrostChatModel` → `/v1/chat/completions` (igual que Foundry orquesta tools en su capa de plataforma).

### 1.3 Qué significa “nativo” (Definition of Done)

Checklist de cierre del programa **W1–W4**:

- [x] `POST /v1/responses` con `model: agent:*` → **200** (nativo vía `agentrun.Run`).
- [x] `previous_response_id` o `conversation` continúa el hilo **en PG** (`response_records`, `conversations`).
- [x] `GET/DELETE /v1/responses/{id}` devuelve/borra **registros GM** para `resp_*`; passthrough Bifrost para LLM.
- [x] Streaming Responses LLM (SSE passthrough) y agente (`response.*` events).
- [x] Tool calls del agente en `output[]` como `function_call` (codec output).
- [x] Guardrails: `token_quota` pre-check; `spend_cap`/`require_rag_citation` vía supervisor en path agente.
- [x] OpenAPI + README promover Responses como recommended.
- [x] Test E2E Playwright dedicado (`e2e/responses.spec.ts`).
- [x] Playground UI LLM migrado a SDK Responses (tab Playground en `/llms`).

---

## 2. Referencia SofIA vs Foundry vs GM

| | SofIA | Azure Foundry | Gratia (objetivo) |
|---|-------|---------------|-------------------|
| Responses + LLM | ✅ LiteLLM | ✅ | ✅ Bifrost W1 |
| Responses + agente | ❌ **501** | ✅ **nativo** | ✅ W2 (adapter Eino) |
| Conversations | ❌ | ✅ | ✅ W3 |
| Assistants → Responses | N/A | Migración oficial | N/A (no hubo Assistants) |
| Agent = recurso persistido | Copilot en PG | Agent version | `gratia.agents` |

**Bootstrap W1:** paridad SofIA (501 agentes) solo mientras no exista W2 — **no es el estado final**.

---

## 3. Arquitectura

### 3.1 Bifrost-first para LLM; GM-native para agentes

| Path | Upstream | Complejidad |
|------|----------|-------------|
| LLM | Bifrost `POST /v1/responses` | `M` |
| Agente | `agentrun.Run` + codecs Responses | `L`–`XL` |
| Traducción multi-provider | **Nunca en GM** | — |

### 3.2 Paquetes (estado final)

```
gratia-backend/internal/
├── responses/                    # NEW dominio puro (testeable sin HTTP)
│   ├── codec_input.go            # input → []*schema.Message
│   ├── codec_output.go           # agentrun.Result → Response JSON
│   ├── codec_stream.go           # chat SSE → response.* events
│   ├── store.go                  # response_records CRUD
│   └── conversation.go           # W3: merge conversation items
├── llmgateway/
│   ├── responses.go              # Bifrost passthrough + OTel
│   └── responses_usage.go
├── handlers/
│   ├── responses.go              # CreateResponse (router LLM|agent)
│   ├── responses_lifecycle.go    # GET/DELETE
│   └── responses_conversations.go # W3: optional /v1/conversations
└── server/routes_providers.go
```

Migración SQL (W2–W3):

```sql
-- W2: cada Response ejecutada (LLM o agente)
CREATE TABLE gratia.response_records (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    public_id       TEXT NOT NULL UNIQUE,       -- resp_<ulid> cliente
    user_id         UUID NOT NULL REFERENCES gratia.users(id),
    agent_id        UUID NULL REFERENCES gratia.agents(id),
    llm_id          UUID NULL REFERENCES gratia.llms(id),
    conversation_id UUID NULL,                  -- W3 FK
    model_public    TEXT NOT NULL,
    status          TEXT NOT NULL,                -- completed|failed|in_progress
    input_json      JSONB NOT NULL,
    output_json     JSONB NOT NULL,
    usage_json      JSONB NOT NULL DEFAULT '{}',
    messages_after  JSONB NOT NULL DEFAULT '[]', -- historial Eino post-run (agentes)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL
);

-- W3: Conversation (Foundry-aligned)
CREATE TABLE gratia.conversations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    public_id       TEXT NOT NULL UNIQUE,       -- conv_<ulid>
    user_id         UUID NOT NULL REFERENCES gratia.users(id),
    agent_id        UUID NULL REFERENCES gratia.agents(id),
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.conversation_items (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES gratia.conversations(id) ON DELETE CASCADE,
    item_json       JSONB NOT NULL,             -- input/output items OpenAI shape
    response_id     UUID NULL REFERENCES gratia.response_records(id),
    seq             INT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (conversation_id, seq)
);
```

Reutilización: `chat_sessions` / playground **no se borran**; W4 puede mapear session ↔ conversation o converger UI.

---

## 4. Waves — roadmap completo

```mermaid
gantt
  title Responses nativo — waves
  dateFormat YYYY-MM-DD
  section W1 Fundación
    R0 Spike           :r0, 2026-08-01, 3d
    R1 LLM passthrough :r1, after r0, 10d
    R2 Stream+OTel     :r2, after r1, 7d
  section W2 Agentes nativos
    R4 Codecs+agent    :r4, after r2, 14d
    R4.3 Stream agent  :r43, after r4, 10d
  section W3 Conversaciones
    R6 Conversations   :r6, after r43, 12d
  section W4 Producto
    R8 UI playground   :r8, after r6, 10d
    Docs deprecación   :doc, after r8, 3d
```

### Matriz de complejidad (programa completo)

| Wave | Fases | Complejidad | ~LOC neto | Riesgo | Superficie | Verificación |
|------|-------|-------------|-----------|--------|------------|--------------|
| **W1** Fundación LLM | R0–R2 | `M` | ~650 | medio | `handlers/`, `llmgateway/`, routes | curl + unit + stream test |
| **W2** Agentes nativos | R4.0–R4.3 | `L`–`XL` | ~900–1200 | **alto** | `responses/`, handlers, agentrun hook | E2E agent non-stream + stream |
| **W3** Conversaciones | R6 | `L` | ~600–800 | medio | migración, sqlc, handlers | test multi-turn `previous_response_id` |
| **W4** Producto | R8 + docs | `M` | ~300–500 | bajo | frontend, docs | E2E Playwright |
| **Total** | W1–W4 | **`XL`** | **~2.5–3.2k** | alto | backend+SQL+UI | suite Responses |

*Sin estimar duración; solo dimensiones del repo.*

### 4.5 FinOps — límites de tokens (paridad obligatoria)

**Regla:** Responses **no abre un pool de tokens aparte**. Todo consumo vía `/v1/responses` entra en las mismas cuotas FinOps que chat completions: filas `usage_log` con `operation = 'chat'`; las queries `SumUsageTokensForUserSince` / `Agent` / `LLM` **no filtran por `source`**, así que `responses` y `responses_agent` cuentan automáticamente hacia el periodo activo.

Referencia implementación actual: [`handlers/token_quota.go`](../gratia-backend/internal/handlers/token_quota.go), [`guardrails/evaluate.go`](../gratia-backend/internal/guardrails/evaluate.go), [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md).

#### Pre-check (antes de Bifrost / agentrun)

Reutilizar **`enforceTokenQuotas`** — mismo JSON **403** que chat (`error: token_quota_exceeded`, `subject`, `used`, `limit`, `period`, `resets_at`, opcional `estimated_input`):

| Ruta | Subjects evaluados | Reserva de input |
|------|-------------------|------------------|
| `POST /v1/responses` (LLM) | `user` + `llm` | `EstimateResponsesInputTokens(body)` |
| `POST /v1/responses` (agent, W2+) | `user` + `agent` + `llm` | idem |
| `GET` / `DELETE` `/v1/responses/{id}` | — | **Sin** pre-check (solo lectura/borrado) |

**Nuevo helper** `EstimateResponsesInputTokens(raw []byte)` (`handlers/responses_meta.go`):

- `input` string → `guardrails.EstimateInputTokens(input)`.
- `input[]` → concatenar `input_text.text`, URLs de `input_image` (sin decodificar base64), `function_call_output.output`.
- `instructions` en body → incluir en la reserva.
- **`previous_response_id` / historial server-side (W3):** no reservar el historial completo en V1 (misma limitación documentada en FinOps: solo el body visible del request; ver [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) §6 fuera de V1).

Auth: middleware **`withChatAuth`** (JWT cookie o `Authorization: Bearer sl_*`) — idéntico a `/v1/chat/completions`. Sin credenciales → **401** antes de evaluar cuota.

Orden de bloqueo: `EvaluateTokenQuotas` recorre **user → agent → llm**; la primera cuota excedida define el `subject` del 403.

#### Post-check (contabilidad)

| Path | `source` | `agent_id` | Helper |
|------|----------|------------|--------|
| LLM non-stream | `responses` | — | `logResponsesUsage` |
| LLM stream | `responses` | — | usage del evento `response.completed` |
| Agent non-stream (W2) | `responses_agent` | ✓ | `logResponsesAgentUsage` |
| Agent stream (W2 R4.3) | `responses_agent` | ✓ | accumulator en completed event |

Siempre `operation = 'chat'` (no crear `operation='responses'`) — evita migración SQL y mantiene FinOps/dashboard existentes.

#### Casos límite (heredados + Responses)

| Caso | Comportamiento esperado | Wave |
|------|-------------------------|------|
| 403 por cuota | **No** insertar fila en `usage_log` | W1 |
| Segundo request tras agotar cuota | 403 aunque el primero fue stream incompleto | W1 |
| Cuota solo en `llm` con modelo agent | Evaluar `llm` del agente enlazado | W2 |
| Stream sin usage parseable | Fila 0/0 + metadata `usage_untracked: true` (paridad chat agent-tools passthrough) | W1–W2 |
| API key programática | Mismo user que emitió `sl_*`; cuota user aplica | W1 |
| Playground + Responses en paralelo | Mismo pool user (`source=session` + `responses*`) | W4 |
| `spend_cap` / `max_retries` | Solo path **agente** vía `agentrun.Run` → supervisor (no reimplementar en handler) | W2 |
| `require_rag_citation` | Post-run en supervisor; 422 si falla (igual chat agent) | W2 |

#### Pipeline compartido (DRY)

Extraer de `ChatCompletions` y reutilizar en `CreateResponse`:

```go
// handlers/inference_governance.go (nuevo)
func buildQuotaSubjects(target chatTarget) guardrails.Subjects { ... }

func runTokenQuotaPreCheck(w http.ResponseWriter, ctx context.Context, q *db.Queries, target chatTarget, reserved int64) bool {
    return enforceTokenQuotas(w, ctx, q, buildQuotaSubjects(target), reserved)
}
```

Refactor opcional de chat completions hacia el mismo helper **post-W1** (no bloqueante para W1).

#### Dashboard / métricas

| Superficie | Cambio |
|------------|--------|
| Activity / usage_log list | Mostrar `source=responses` / `responses_agent` |
| `GET /api/v1/metrics` | Bloque opcional Responses (W4); bloque `all` ya incluye nuevos sources |
| `GET /api/v1/token-quota/status` | Sin cambio de contrato; `used` sube tras Responses |

---

### 4.6 Matriz de casos de uso (regresión)

Cada fila debe seguir funcionando **durante y después** del rollout Responses. Columna **Test** apunta a §15 o spec E2E existente.

| # | Caso de uso | API hoy | API objetivo | Cuota | Auth | Test ID |
|---|-------------|---------|--------------|-------|------|---------|
| U1 | Cliente OpenAI LLM directo | `POST /v1/chat/completions` | `POST /v1/responses` | user+llm | Bearer `sl_*` | W1-R1, `responses.spec.ts` |
| U2 | Cliente OpenAI agente | chat + `model: agent:*` | Responses + `model: agent:*` | user+agent+llm | Bearer | W2-R4.1, `responses-agent.spec.ts` |
| U3 | Roo Code / Open WebUI legacy | chat completions | **Sin cambio** (compat) | igual | Bearer | `e2e/chat.spec.ts` regresión |
| U4 | Playground sesión LLM | `POST .../playground/sessions/{id}/run` | W4: opcional SDK Responses | user+llm | cookie JWT | `playground.spec.ts` |
| U5 | Playground sesión agente | idem | W4 opcional | user+agent+llm | cookie | idem |
| U6 | Agent run programático | `POST /api/v1/agents/{id}/run` | **Sin cambio** | user+agent+llm | cookie/API | tests agentrun existentes |
| U7 | Chat multimodal (imagen) | chat `content[]` | Responses `input_image` | user+llm/agent | Bearer | W2-R4.4 |
| U8 | Tool loop cliente (function_call) | chat messages | Responses `function_call` + `function_call_output` | por turno | Bearer | W2-R4.2 |
| U9 | Tool loop interno agente | chat agent (tools en runtime) | Responses agent (tools **no** en body) | por run | Bearer | W2-R4.1 + spend_cap |
| U10 | Streaming LLM | chat `stream:true` | Responses `stream:true` SSE | pre-check turno | Bearer | W1-R2 |
| U11 | Streaming agente | chat agent stream | Responses `response.*` events | pre-check | Bearer | W2-R4.3 |
| U12 | Multi-turn stateful | `chat_sessions` (playground) | `previous_response_id` + PG (W3) | por POST | Bearer | W3-R6 |
| U13 | Lifecycle respuesta LLM | — | GET/DELETE Bifrost passthrough | — | Bearer | W1-R1 |
| U14 | Lifecycle respuesta agente | — | GET/DELETE desde `response_records` | — | Bearer | W2-R4.1 |
| U15 | Cuota agotada | 403 chat | 403 Responses **mismo body** | block | Bearer | §15.9 |
| U16 | Dashboard tokens 24h | metrics chat | incluye Responses sources | — | admin | W4 |
| U17 | Embeddings / audio / images gen | out of scope | out of scope | — | — | — |
| U18 | Rate limit HTTP (Settings) | independiente de token_quota | idem | — | — | settings E2E |

**Gate de regresión global (post-W2):** `make test` + `make test-e2e-targeted E2E_ARGS='e2e/chat.spec.ts e2e/responses.spec.ts e2e/responses-agent.spec.ts'` verdes; manual §12 curls cuota user+llm.

---

## 5. W1 — Fundación LLM (R0–R2)

### R0 — Spike (`S` / ~0 LOC / bajo)

Checklist Bifrost: non-stream, stream, usage, alias modelo Gratia.

### R1 — Passthrough LLM + lifecycle (`M` / ~450 LOC / medio)

| Método | Ruta | Comportamiento |
|--------|------|----------------|
| `POST` | `/v1/responses` | LLM → Bifrost |
| `GET/DELETE` | `/v1/responses/{id}` | Passthrough Bifrost (LLM); **W2** añade lookup GM |

**Bootstrap temporal:** `model: agent:*` → **501** hasta W2 (1 sprint máximo; test `TestCreateResponse_AgentModel_Returns501` se **elimina** en W2).

Reglas SofIA: `store` solo si `true`; temperature default; `max_output_tokens` ≥ 16.

Flujo:

```text
POST /v1/responses
  → withChatAuth (401 si falta)
  → resolveChatTarget
  → runTokenQuotaPreCheck(subjects, EstimateResponsesInputTokens(body))  # §4.5
  → if agent && W1 → 501
  → if agent → runAgentResponses → agentrun.Run (W2; spend_cap vía supervisor)
  → if llm → prepareResponsesBifrost → Bifrost
  → usage_log(operation=chat, source=responses|responses_agent)
```

### R2 — Streaming + OTel (`M` / ~200 LOC / medio)

- SSE `io.Copy` para LLM.
- Spans `responses.create`; parser usage stream.

### R3 — Extras Bifrost (`S` / ~80 LOC / bajo) — opcional en W1

`/v1/responses/compact`, headers `x-bf-async*`.

---

## 6. W2 — Agentes nativos (R4)

> **Objetivo:** eliminar 501 y feature flags; `model: agent:*` es first-class en Responses.

### 6.1 Router unificado

```go
func CreateResponse(w, r) {
    target := resolveChatTarget(model)
    switch target.kind {
    case chatTargetAgent:
        runAgentResponses(ctx, w, rawBody, target.agent)
    case chatTargetLLM:
        runLLMResponses(ctx, w, rawBody, target.llm)
    }
}
```

### 6.2 Sub-fases R4

| Sub | Entregable | Complejidad | ~LOC | Riesgo |
|-----|------------|-------------|------|--------|
| **R4.0** | `responses/codec_input.go`, `codec_output.go` + tests fixtures | `M` | ~250 | bajo |
| **R4.1** | Non-stream agent; `response_records` insert; GET devuelve GM store | `M` | ~300 | medio |
| **R4.2** | `function_call` / `function_call_output` en input/output | `M` | ~200 | medio |
| **R4.3** | Streaming `response.*` SSE desde ADK/Emit | `L` | ~350 | **alto** |
| **R4.4** | Multimodal `input_image` | `M` | ~150 | medio |

### 6.3 Pipeline agente (detalle)

```mermaid
sequenceDiagram
  participant C as Cliente
  participant H as CreateResponse
  participant S as response_store
  participant A as responses/codec
  participant R as agentrun.Run

  C->>H: POST model=agent:legal-bot input=...
  H->>H: auth + enforceTokenQuotas (§4.5)
  H->>S: load previous_response_id / conversation (W3)
  H->>A: input + history → []*schema.Message
  H->>R: Run(agent, Store)
  R-->>H: agentrun.Result
  H->>A: Result → Response JSON
  H->>S: persist response_records + messages_after
  H-->>C: resp_xxx + output[] + usage
```

**Reutilización chat:**

| Existente | Responses nativo |
|-----------|------------------|
| `resolveChatTarget` | Igual |
| `parseOpenAIChatMessages` | Inspiración para items con `role` |
| `agentrun.Run` | Igual |
| `marshalAgentChatCompletion` | → `codec_output.MarshalAgentResponse` |
| `streamAgentChatCompletions` | → `codec_stream` traductor |

### 6.4 Input codec

```go
func BuildMessagesFromResponseInput(
    input json.RawMessage,
    history []*schema.Message, // from previous_response_id / conversation
) ([]*schema.Message, error)
```

| Input shape | Mapeo |
|-------------|-------|
| `string` | User message |
| `[{type:input_text}]` | Concat → user |
| `[{role,user,content:[]}]` | Multimodal vía `openAIContentToMultiParts` |
| `[{type:function_call_output,call_id,output}]` | `schema.ToolMessage` |
| `instructions` en body | **Merge** con system del agente (agent wins on conflict) o 400 |
| `tools` en body | **400** — tools vienen de `gratia.agents` + MCP |

### 6.5 Output codec

Response mínima:

```json
{
  "id": "resp_01H...",
  "object": "response",
  "status": "completed",
  "model": "agent:legal-bot",
  "output": [
    { "type": "message", "role": "assistant", "content": [{ "type": "output_text", "text": "..." }] },
    { "type": "function_call", "call_id": "call_1", "name": "search_knowledge", "arguments": "{...}" }
  ],
  "usage": { "input_tokens": 100, "output_tokens": 40, "total_tokens": 140 }
}
```

Persistir en `response_records`; `GET /v1/responses/{id}` lee PG si `public_id` prefix `resp_` y owner = user.

### 6.6 GET/DELETE dual-mode (W2)

| `response_id` | Origen | GET |
|---------------|--------|-----|
| `resp_*` (GM) | Agente / store local | PG `response_records` |
| otro | LLM Bifrost/OpenAI store | Passthrough Bifrost |

### 6.7 Guardrails agente

Igual que chat completions: `token_quota` (user+agent+llm), `spend_cap`, `max_retries`.  
`usage_log.source` = `responses_agent`.  
Futuro [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md): actor/trigger/sponsor en metadata.

### 6.8 Tests W2

- Unit codecs (fixtures `testdata/responses/`).
- Integration: mock `agentrun`.
- E2E: `e2e/responses-agent.spec.ts`.
- **Eliminar** test 501 agente; añadir `TestCreateResponse_Agent_200`.

---

## 7. W3 — Conversaciones nativas (R6)

> Foundry: *"Add a conversation when later turns need server-side history."*

### 7.1 API surface

| Método | Ruta | Fase |
|--------|------|------|
| `POST` | `/v1/conversations` | Crear `conv_*` (opcional `agent_id`) |
| `GET` | `/v1/conversations/{id}` | Metadata + item count |
| `DELETE` | `/v1/conversations/{id}` | Borrar items |
| `POST` | `/v1/responses` + `"conversation": "conv_*"` | Append items + run |

Alternativa compatible OpenAI: solo `previous_response_id` encadenando `response_records.messages_after`.

### 7.2 Flujo multi-turn

```text
Turn 1: POST /v1/responses { model, input, store: true }
  → resp_A; messages_after persisted

Turn 2: POST /v1/responses { model, input, previous_response_id: "resp_A" }
  → load messages_after from resp_A
  → append new input items
  → agentrun.Run
  → resp_B
```

Validaciones:

- Mismo `user_id` que creó la cadena.
- Mismo `agent_id` / `model` (o 400).
- TTL `expires_at` (default 30 días, configurable `app_settings`).

### 7.3 Complejidad R6

| Ítem | Complejidad | ~LOC |
|------|-------------|------|
| Migración + sqlc | `M` | ~120 SQL + generado |
| `conversation.go` merge items | `M` | ~200 |
| Handlers conversations (opcional) | `S`–`M` | ~150 |
| Wire `previous_response_id` en CreateResponse | `M` | ~180 |
| Tests multi-turn | `M` | ~150 |

**Total W3:** `L` / ~600–800 LOC / riesgo medio.

### 7.4 Relación con playground

| | Playground sesiones (`/playground`) | LLM tab (`/llms`) + Responses W3 |
|---|-----------------------------------|----------------------------------|
| Storage | `chat_sessions` + messages | `conversations` + items |
| UI | `/playground/sessions` (interno) | `/llms` tab → `POST /v1/responses` ✅ |
| Bridge W3.5 | Header `X-Gratia-Conversation-Id` ↔ session UUID | Opcional (futuro) |

---

## 8. W4 — Producto y deprecación suave (R8) ✅

| Ítem | Estado |
|------|--------|
| Tab Playground `/llms` → `POST /v1/responses` | ✅ `public/lib/llms/page.js` + embed dist |
| README/AGENTS/STATUS/OpenAPI: Responses **recommended** | ✅ |
| E2E `e2e/responses.spec.ts` | ✅ |
| Settings: TTL conversations | ⬜ futuro |
| Dashboard métricas bloque dedicado Responses | 🟡 usage `source=responses*` en metrics existente |

Chat completions: **mantener** indefinidamente para Roo Code, Open WebUI, SofIA-parity clients.

---

## 9. Lo que NO cambia (límites explícitos)

| Tema | Decisión |
|------|----------|
| Eino boundary | Sin imports DB en `internal/agents/*`; adapter en `responses/` + handlers |
| Bifrost para agentes | **No** — inferencia interna chat/completions |
| Platform tools Foundry (SharePoint, CUA…) | Out of scope; tools GM/MCP sí vía agente |
| Assistants API | Nunca existió en GM — no migrar |
| Reemplazar chat en un release | No — dual API con Responses preferred |

---

## 10. Dependencias y orden

```mermaid
flowchart LR
  R0 --> R1 --> R2
  R2 --> R4_0[R4.0 codecs]
  R4_0 --> R4_1[R4.1 agent NS]
  R4_1 --> R4_2[R4.2 tools]
  R4_2 --> R4_3[R4.3 stream]
  R4_3 --> R6[R6 conversations]
  R6 --> R8[R8 UI]
  RBAC[PLAN_RBAC Keycloak] -.-> R6
  NHI[PLAN_AGENT_IDENTITY] -.-> R4_2
```

| Dependencia | Bloquea | Notas |
|-------------|---------|-------|
| Bifrost ≥ v1.3 | W1 | Ya en cluster |
| `token_quota` + `enforceTokenQuotas` | W1 | §4.5 paridad obligatoria; tests §15.9 |
| Agent identity / OBO | W2+ audit rico | Soft — metadata optional V1 |
| RBAC fino | W3 multi-tenant | Conversations aisladas por user |

---

## 11. Riesgos

| Riesgo | Impacto | Mitigación |
|--------|---------|------------|
| Dual API confunde integradores | Medio | Docs "Responses recommended"; ejemplos SDK |
| Stream agent R4.3 | Alto | Entregar R4.1 non-stream antes; stream en sub-release |
| GET dual LLM/agent | Medio | Prefix `resp_` + routing claro |
| Historial diverge playground vs Responses | Medio | W3 bridge o convergencia W4 |
| Tool loop cliente vs agente interno | Alto | R4.2 documentar: tools internas no re-expuestas salvo `function_call` resultado |
| Tamaño `messages_after` JSONB | Medio | TTL + compaction job (futuro) |

---

## 12. Verificación por wave

```bash
# W1 — LLM
curl -sk https://gratiamesh.local/v1/responses \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"my-llm","input":"ping","max_output_tokens":32}'

# W2 — agente nativo (ya no 501)
curl -sk https://gratiamesh.local/v1/responses \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"agent:demo","input":"ping","max_output_tokens":256}'

# W3 — multi-turn
R1=$(curl ... -d '{"model":"agent:demo","input":"Hola"}' | jq -r .id)
curl ... -d "{\"model\":\"agent:demo\",\"input\":\"Segundo turno\",\"previous_response_id\":\"$R1\"}"

# W1 — cuota (requiere user con límite bajo en Settings)
# Repetir hasta 403; verificar subject=user y estimated_input
curl -sk https://gratiamesh.local/v1/responses \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model":"my-llm","input":"long prompt...","max_output_tokens":32}'

make test ARGS='./internal/handlers/... -run Response'
make test-e2e-targeted E2E_ARGS='e2e/responses-agent.spec.ts'
```

---

## 13. Resumen ejecutivo

| Pregunta | Respuesta |
|----------|-----------|
| ¿Objetivo final? | **Responses nativo** para LLM **y** agentes (modelo Foundry) |
| ¿501 agentes? | Solo **bootstrap W1**; eliminado en **W2** |
| ¿Feature flag? | **No** en estado final |
| ¿Eino cambia? | **No** — codecs + store en capa HTTP/dominio |
| ¿Conversaciones? | **W3** — `previous_response_id` + tablas PG |
| ¿Complejidad total? | **`XL`** / **~2.5–3.2k LOC** / riesgo alto / backend+SQL+UI |
| ¿W1 alone (SofIA parity)? | **`M`** ~650 LOC — insufficient for native |
| ¿Chat completions? | Compat legacy; Responses = recommended |
| ¿Cuotas de tokens? | **Mismo pool** que chat; §4.5 + tests §15.9 |
| ¿Plan de tests? | §15 — ~65+ unit, integration PG, 3 specs E2E + regresión §4.6 |

### Desglose LOC por wave

| Wave | LOC aprox. | Complejidad |
|------|------------|-------------|
| W1 (R0–R2) | 650 | `M` |
| W2 (R4) | 900–1200 | `L`–`XL` |
| W3 (R6) | 600–800 | `L` |
| W4 (R8) | 300–500 | `M` |
| **Total** | **2450–3150** | **`XL`** |

### Desglose tests por wave (LOC test ~800–1100)

| Wave | Unit | Integration | E2E | Gate clave |
|------|------|-------------|-----|------------|
| W1 | ~22 | 2 + llmmock | — | 501 agente; LLM 200; **403 cuota** |
| W2 | ~22 | ~8 PG | 1 spec | quitar 501; `resp_*` GET |
| W3 | ~8 | ~5 PG | 1 spec | multi-turn; cross-user 403 |
| W4 | — | 1 metrics | 1 spec + regresión | playground + chat OK |

---

## 14. Checklist FinOps + regresión (antes de cerrar cada wave)

Usar junto con §12 (smoke curl) y §15 (tests automatizados).

### W1 — LLM + cuotas

- [ ] Usuario con cuota baja (Settings → default user 500/día): `POST /v1/responses` LLM hasta **403** con `subject=user`, `estimated_input` presente.
- [ ] Mismo escenario con cuota en **LLM** (no user) → `subject=llm`.
- [ ] Tras 403, `usage_log` **no** tiene fila nueva para ese request fallido.
- [ ] Tras 200 OK, fila `source=responses`, `operation=chat`; `SumUsageTokensForUserSince` sube.
- [ ] Bearer `sl_*` y cookie JWT: mismo comportamiento de cuota.
- [ ] `POST /v1/chat/completions` sigue OK (U3 regresión).

### W2 — Agente + run budget

- [ ] Cuota **agent** bloquea antes de `agentrun.Run` → 403 `subject=agent`.
- [ ] `spend_cap` en agente: run largo aborta vía supervisor (no 403 cuota periodo).
- [ ] `require_rag_citation`: agente sin hits → 422 (paridad chat).
- [ ] Usage `source=responses_agent`, `agent_id` poblado.

### W3 — Multi-turn

- [ ] Dos POST con `previous_response_id`: **cada uno** hace pre-check independiente.
- [ ] Historial cargado server-side no infla `estimated_input` (limitación V1 documentada).

### W4 — Producto

- [x] Tab `/llms` Playground llama `POST /v1/responses` (embed dist sincronizado).
- [x] `e2e/responses.spec.ts` + regresión chat legacy documentada.
- [x] Metrics incluye sources `responses` / `responses_agent` vía usage_log existente.

---

## 15. Plan de tests por wave

> **Convenciones GM:** unit sin DB (`go test ./internal/...`); integración con Postgres (`DATABASE_URL` + `make test`); E2E Playwright (`make test-e2e-targeted`); mocks HTTP vía `httptest` / extensión `llmmock`.  
> **Referencia SofIA:** `proxy/tests/test_responses.py` (401, 501 agente, 200 LLM, GET/DELETE).  
> **Gate:** ninguna wave se cierra sin cumplir su fila en §15.6.

### 15.1 Pirámide por capa

```text
                    ┌─────────────┐
                    │ E2E (W4)    │  Playwright + curl smoke k3s
                    ├─────────────┤
                    │ Integration │  handler + PG / llmmock Bifrost
                    ├─────────────┤
                    │ Unit        │  codecs, parsers, routing, guardrails
                    └─────────────┘
```

| Capa | Herramienta | Requiere Postgres | Requiere cluster |
|------|-------------|-------------------|------------------|
| Unit | `testing` + `httptest` | No | No |
| Integration handler | `httptest` + sqlc o stub queries | Opcional | No |
| Integration DB | `go test` con `db.Pool` | **Sí** | No (port-forward) |
| Integration Bifrost | `llmmock` extendido | No | No |
| E2E API | Playwright `request` o curl | Sí | Sí (k3s-dev) |
| E2E UI | Playwright browser | Sí | Sí |

**Comandos CI por wave:**

```bash
# Siempre (unit + parsers)
cd gratia-backend && go test -count=1 ./internal/responses/... ./internal/handlers/... -run 'Response|Responses'

# Tras W1
make test-llmgateway
DATABASE_URL='...' make test ARGS='./internal/handlers/... -run Responses'

# Tras W2–W3 (DB)
DATABASE_URL='...' make test ARGS='./internal/responses/... ./internal/handlers/...'

# E2E
make port-forward-api   # k3s-dev
make frontend-embed test-e2e-targeted E2E_ARGS='e2e/responses.spec.ts'
make frontend-embed test-e2e-targeted E2E_ARGS='e2e/responses-agent.spec.ts'   # W2
make frontend-embed test-e2e-targeted E2E_ARGS='e2e/responses-conversation.spec.ts'  # W3
```

### 15.2 Fixtures y mocks compartidos

**Directorio fixtures:**

```
gratia-backend/internal/handlers/testdata/responses/
├── llm_completed.json           # Bifrost non-stream OK
├── llm_stream_events.sse        # líneas SSE golden
├── llm_error_region.json        # 501 upstream body
├── agent_input_string.json
├── agent_input_blocks.json
├── agent_output_text.json
├── agent_output_with_tools.json
├── function_call_output_input.json
├── conversation_turn1.json
└── conversation_turn2_previous_id.json
```

**Extensión `llmmock` (W1):** añadir rutas `POST /v1/responses`, `GET/DELETE /v1/responses/{id}` al stub existente (`internal/llmmock/server.go` hoy solo chat/models). Registrar requests en `RecordedRequest` con campo `API: "responses"`.

**Helpers handler (nuevo `responses_testhelpers_test.go`):**

```go
func responsesRouterRequest(method, path string, body io.Reader, authToken string) *http.Request
func mountResponsesRoutes() *chi.Mux  // CreateResponse + lifecycle para httptest
func withMockBifrost(t *testing.T, handler http.HandlerFunc) *httptest.Server
```

Patrón existente a reutilizar: `chat_agent_proxy_test.go` (table-driven codecs), `data_agents_testhelpers_test.go` (chi + auth context), `bifrost_test.go` (httptest upstream).

---

### 15.3 W1 — Fundación LLM (R0–R2)

#### R0 — Spike (manual, sin CI)

| # | Verificación | Tipo |
|---|--------------|------|
| R0.1 | curl Bifrost interno non-stream 200 | Manual / script `scripts/smoke-responses.sh` |
| R0.2 | curl `stream: true` SSE válido | Manual |
| R0.3 | Modelo Gratia alias → Bifrost id | Manual |

#### R1 — Unit (`M` / ~25 tests)

| Test | Paquete | Qué valida |
|------|---------|------------|
| `TestNormalizeResponsesBody_StoreTrue` | `handlers` | `store: true` pasa; `false` omitido |
| `TestNormalizeResponsesBody_StoreFalseOmitted` | `handlers` | body upstream sin `store` |
| `TestPrepareResponsesBifrost_RewritesModel` | `handlers` | alias LLM → `provider/model` |
| `TestPrepareResponsesBifrost_DisabledLLM` | `handlers` | error si `enabled=false` |
| `TestParseResponsesMeta_StreamAndPreview` | `handlers` | extrae model, stream, input preview |
| `TestParseResponsesUsage_OpenAIShape` | `llmgateway` | `input_tokens` / `output_tokens` |
| `TestParseResponsesUsage_MissingUsage` | `llmgateway` | 0/0 sin panic |
| `TestExtractOutputPreview_FromOutputArray` | `llmgateway` | preview para usage_log |
| `TestCreateResponse_NoAuth_401` | `handlers` | sin cookie/Bearer |
| `TestCreateResponse_AgentModel_501` | `handlers` | **bootstrap W1**; **eliminar en W2** |
| `TestCreateResponse_InvalidJSON_400` | `handlers` | |
| `TestCreateResponse_QuotaExceeded_403` | `handlers` | mock `EvaluateTokenQuotas`; body §4.5 |
| `TestCreateResponse_QuotaExceeded_NoUsageRow` | integration PG | 403 → count usage_log unchanged |
| `TestCreateResponse_QuotaSubjectLLM` | `handlers` | mock used; `subject=llm` |
| `TestCreateResponse_QuotaSubjectUser` | `handlers` | mock used; `subject=user` |
| `TestEstimateResponsesInputTokens_String` | `handlers` | string `input` |
| `TestEstimateResponsesInputTokens_Blocks` | `handlers` | `input[]` multimodal text |
| `TestEstimateResponsesInputTokens_FunctionCallOutput` | `handlers` | tool output blocks |
| `TestCreateResponse_QuotaUsesSamePoolAsChat` | integration PG | chat usage + responses usage → 403 |
| `TestCreateResponse_LLMUpstream502` | `handlers` | mock Bifrost 502 |
| `TestCreateResponse_LLMOK_200` | `handlers` | mock Bifrost + body fixture |
| `TestGetResponse_Passthrough` | `handlers` | GET proxied |
| `TestDeleteResponse_Passthrough` | `handlers` | DELETE proxied |
| `TestLogResponsesUsage_Metadata` | `handlers` | `source=responses` (mock queries o spy) |

Paridad SofIA explícita: 401, 501 agente (W1), 200 LLM, GET 401/404/200.

#### R1 — Integration

| Test | Tags | Qué valida |
|------|------|------------|
| `TestResponsesLLM_EndToEndWithLLMMock` | unit | `llmmock` `/v1/responses` + handler real |
| `TestResponsesUsageLog_InsertsRow` | integration + PG | fila en `usage_log` tras POST OK |

#### R2 — Streaming

| Test | Qué valida |
|------|------------|
| `TestStreamResponsesBifrost_ForwardsSSE` | headers `text/event-stream`; body contiene eventos fixture |
| `TestStreamResponsesBifrost_UsageBestEffort` | flag metadata si usage no parseable |
| `TestResponsesOTel_SpanCreated` | opcional: span `responses.create` (observability test existente pattern) |

**Gate W1:** `go test ./internal/handlers/... -run Responses` verde + `llmmock` responses routes + smoke curl documentado en §12.

---

### 15.4 W2 — Agentes nativos (R4)

#### R4.0 — Unit codecs (`internal/responses/`)

| Test | Input fixture | Assert |
|------|---------------|--------|
| `TestBuildMessagesFromResponseInput_String` | `agent_input_string.json` | 1× user |
| `TestBuildMessagesFromResponseInput_InputTextBlocks` | `agent_input_blocks.json` | user concatenado |
| `TestBuildMessagesFromResponseInput_RoleMessages` | custom | roles system/user/assistant |
| `TestBuildMessagesFromResponseInput_FunctionCallOutput` | `function_call_output_input.json` | ToolMessage + ToolCallID |
| `TestBuildMessagesFromResponseInput_WithHistory` | history slice | append order |
| `TestBuildMessagesFromResponseInput_InstructionsRejectedOrMerged` | body con `instructions` | política documentada |
| `TestMarshalAgentResponse_TextOnly` | mock `agentrun.Result` | `output[].type=message` |
| `TestMarshalAgentResponse_WithFunctionCalls` | result + tool_calls | items `function_call` |
| `TestMarshalAgentResponse_UsageFromAccumulator` | UsageAccumulator | usage block |
| `TestMarshalAgentResponse_PublicIDPrefix` | — | id `resp_` |

#### R4.1 — Handler + store (integration PG)

| Test | Qué valida |
|------|------------|
| `TestCreateResponse_Agent_200` | reemplaza 501; mock `agentrun.Run` vía interface inject |
| `TestCreateResponse_Agent_ToolsInRequest_400` | `tools` en body rechazado |
| `TestCreateResponse_Agent_DisabledAgent` | 400/403 |
| `TestResponseStore_InsertAndGet` | migración `response_records`; GET `resp_*` desde PG |
| `TestGetResponse_GMIdVsBifrostId` | routing dual: `resp_*` → PG; otro → Bifrost |
| `TestDeleteResponse_GMId` | borra fila PG |
| `TestLogResponsesUsage_AgentSource` | `source=responses_agent`, `agent_id` |
| `TestAgentResponses_QuotaSubjects` | user + agent + llm en guardrails |
| `TestAgentResponses_QuotaAgentBlocks` | mock agent over limit → 403 before Run |
| `TestAgentResponses_SpendCapViaSupervisor` | mock run_budget; not token_quota 403 |
| `TestAgentResponses_RequireRAGCitation_422` | paridad chat agent |

**Mock agentrun:** introducir interface estrecha en handler test (no mockear Eino completo):

```go
type agentRunner interface {
    Run(ctx context.Context, q *db.Queries, agent db.GratiaAgent, opts agentrun.Options) (agentrun.Result, error)
}
```

Tests inyectan fake que devuelve `Result` fijo — patrón ya usado en `supervisor_*_test.go` con `ChatModel` mock.

#### R4.2 — Tool loop cliente

| Test | Qué valida |
|------|------------|
| `TestAgentResponses_FunctionCallInOutput` | cliente recibe `function_call` en `output[]` |
| `TestAgentResponses_FunctionCallOutputNextTurn` | turn 2 con `function_call_output` en input → ToolMessage |

#### R4.3 — Streaming agente

| Test | Qué valida |
|------|------------|
| `TestChatChunkToResponsesEvent_Delta` | traductor unit |
| `TestChatChunkToResponsesEvent_Completed` | evento final + usage |
| `TestStreamAgentResponses_Integration` | handler stream; **skip** si `-short` |
| `TestStreamAgentResponses_UsageAccumulator` | tokens ≠ 0 en completed event |

#### E2E W2 — `e2e/responses-agent.spec.ts`

```typescript
// Playwright con storageState root + API request fixture
test('POST /v1/responses agent non-stream', async ({ request }) => {
  const res = await request.post('/v1/responses', {
    headers: { Authorization: `Bearer ${apiKey}` },
    data: { model: 'agent:demo', input: 'ping', max_output_tokens: 64 },
  });
  expect(res.status()).toBe(200);
  const body = await res.json();
  expect(body.id).toMatch(/^resp_/);
  expect(body.output?.length).toBeGreaterThan(0);
});
```

Requisitos: `make seed` con agente demo + LLM mock/OpenRouter en dev.

**Gate W2:** codecs 100% table-driven; test 501 agente **eliminado**; E2E agent 200; GET PG funciona para `resp_*`.

---

### 15.5 W3 — Conversaciones (R6)

#### Unit

| Test | Qué valida |
|------|------------|
| `TestLoadHistoryFromPreviousResponseID` | carga `messages_after` |
| `TestLoadHistoryFromPreviousResponseID_WrongUser_403` | aislamiento |
| `TestLoadHistoryFromPreviousResponseID_Expired_404` | TTL |
| `TestAppendConversationItems_SeqMonotonic` | seq único |
| `TestMergeInputWithHistory` | orden items |

#### Integration PG

| Test | Qué valida |
|------|------------|
| `TestResponsesMultiTurn_PreviousResponseID` | turn1 → id; turn2 → contexto |
| `TestResponsesMultiTurn_DifferentAgent_400` | mismatch agent |
| `TestConversationCreateListDelete` | CRUD `/v1/conversations` si expuesto |
| `TestResponseRecords_ExpiresAt` | TTL default 30d |

#### E2E — `e2e/responses-conversation.spec.ts`

- Turn 1 + Turn 2 con `previous_response_id`.
- Assert segundo reply referencia contexto (string seed en turn 1).

**Gate W3:** test multi-turn PG verde; E2E 2-turn; no leak cross-user (test negativo).

---

### 15.6 W4 — Producto (R8)

| Test | Tipo | Qué valida |
|------|------|------------|
| `e2e/responses.spec.ts` | API | auth 401/400, conversations, modelo desconocido |
| `e2e/chat.spec.ts` | regresión | PlayGround sesiones `/playground` OK |
| OpenAPI snapshot | manual/CI | rutas `/v1/responses` documentadas |
| Dashboard metrics | integration | bloque `/v1/responses` en overview |

**Gate W4:** E2E responses + manual tab `/llms` Playground; docs OpenAPI en `/docs`.

---

### 15.7 Matriz de cierre por wave

| Wave | Unit mín. | Integration | E2E | Smoke manual | Elimina / añade |
|------|-----------|-------------|-----|--------------|-----------------|
| **W1** | ≥22 tests handlers/llmgateway | llmmock + quota PG | `responses-quota` (opc.) | curl LLM + cuota | Test 501 agente |
| **W2** | ≥10 codecs + ≥12 handler | PG store + dual GET | `responses-agent.spec.ts` | curl agent | **Quitar** 501 test |
| **W3** | ≥8 conversation | PG multi-turn | `responses-conversation.spec.ts` | curl 2-turn | — |
| **W4** | — | metrics | playground spec | — | — |

### 15.8 Riesgos de testing

| Riesgo | Mitigación |
|--------|------------|
| E2E flaky por LLM real | Seed + llmmock en CI; E2E contra mock Bifrost en pipeline futuro |
| Tests handler acoplados a DB | Interface inject + `testdata`; PG solo en integration |
| Stream difícil de assert | golden file SSE + parser event-by-event |
| Duplicación chat/responses tests | shared `inference_testhelpers_test.go` + `inference_governance.go` para quota/auth |
| Cuota no cuenta Responses | **Gate:** `TestCreateResponse_QuotaUsesSamePoolAsChat`; `operation=chat` siempre |
| `llmmock` sin `/v1/responses` bloquea W1 | **Prerequisito W1:** extender llmmock antes de handler tests |

### 15.9 FinOps y cuotas (cross-wave)

Tests que validan §4.5 y matriz §4.6 (U15, U1–U2):

| Test | Wave | Tipo | Criterio |
|------|------|------|----------|
| `TestCreateResponse_QuotaExceeded_403` | W1 | unit | JSON 403 idéntico a chat |
| `TestCreateResponse_QuotaExceeded_NoUsageRow` | W1 | integration | sin fila tras block |
| `TestCreateResponse_QuotaSubjectLLM` | W1 | unit | primera cuota llm |
| `TestCreateResponse_QuotaSubjectUser` | W1 | unit | user antes que llm |
| `TestEstimateResponsesInputTokens_*` | W1 | unit | reserva input Responses shape |
| `TestCreateResponse_QuotaUsesSamePoolAsChat` | W1 | integration PG | chat + responses suman |
| `TestCreateResponse_Stream_UsageCountsTowardQuota` | W1 | integration | 2º request 403 tras stream OK |
| `TestCreateResponse_APIKeySameQuotaAsJWT` | W1 | unit | `sl_*` → mismo user_id |
| `TestAgentResponses_QuotaAgentBlocks` | W2 | unit | 403 agent, Run no llamado |
| `TestAgentResponses_SpendCapViaSupervisor` | W2 | unit/integration | spend_cap ≠ token_quota |
| `TestResponsesMultiTurn_EachPostPrecheck` | W3 | integration | 2 POSTs, 2 pre-checks |
| `e2e/responses-quota.spec.ts` | W1 | E2E | seed cuota baja → 403 UI/API |

**Manual k3s-dev (paridad [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md) §7.2):** pasos 3–5 repetidos con `/v1/responses` además de playground/chat.

### 15.10 Makefile targets propuestos (opcional)

```makefile
test-responses:
	cd gratia-backend && go test -count=1 ./internal/responses/... ./internal/handlers/... -run 'Response|Responses'

test-responses-integration:
	DATABASE_URL='$(DATABASE_URL)' cd gratia-backend && go test -count=1 -tags=integration ./internal/handlers/... -run Responses
```

---

## 16. Referencias

- Azure Foundry: [Agents overview](https://learn.microsoft.com/en-us/azure/foundry/agents/overview) · [Responses quickstart](https://learn.microsoft.com/en-us/azure/foundry/agents/quickstarts/responses-api) · [Runtime components](https://learn.microsoft.com/en-us/azure/foundry/agents/concepts/runtime-components)
- SofIA: `proxy/src/endpoints/responses.py` (LLM only)
- GM: `handlers/chat_agent_proxy.go`, `chat_sessions` / playground
- Bifrost: https://docs.getbifrost.ai/api-reference/openai-integration/create-response-openai-responses-api
