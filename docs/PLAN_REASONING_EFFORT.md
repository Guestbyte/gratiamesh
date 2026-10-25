# Plan: Reasoning effort (LLM + Agent)

> **Estado:** implementado V1 (ago 2026) — wire + CRUD + UI v2 + seed  
> **Alcance V1:** control de `reasoning.effort` en ficha de modelo y de agente  
> **Precedencia:** **agente sobrepone al modelo** (mismo patrón que `temperature`)  
> **Dependencia:** Bifrost OSS (normaliza `reasoning` → providers) · OpenRouter / proveedores con modelos reasoning  
> **Referencias:** [Bifrost reasoning](https://docs.getbifrost.ai/providers/reasoning) · [OpenRouter reasoning tokens](https://openrouter.ai/docs/guides/best-practices/reasoning-tokens) · `llmgateway/temperature.go` · `llmgateway/reasoning.go` · `agentrun/chatmodel.go`

---

## 1. Objetivo

Hoy GratiaMesh solo gobierna **temperature** (LLM default + override de agente). Los modelos reasoning (Gemini thinking, DeepSeek, Kimi, gpt-oss, etc.) usan el **default del provider** porque el path de agentes (`BifrostChatModel`) no envía `reasoning`.

**Objetivo V1:** el admin define el effort en:

1. **Ficha del modelo** (`gratia.llms`) — default del LLM.
2. **Ficha del agente** (`gratia.agents`) — override opcional.

En runtime se resuelve y se inyecta en el request a Bifrost como:

```json
{ "reasoning": { "effort": "high" } }
```

---

## 2. Hoy vs objetivo

| | Hoy | Objetivo V1 |
|---|-----|-------------|
| Schema LLM | `temperature` (+ `extra` tipado) | + `reasoning_effort` |
| Schema Agent | `temperature` (NULL = heredar LLM) | + `reasoning_effort` (NULL = heredar LLM) |
| `agentrun.BuildChatModel` | solo `WithTemperature` | + `WithReasoning(effort)` |
| LLM `/v1/chat/completions` · `/v1/responses` | passthrough body; no inject desde ficha | inject `reasoning` desde LLM si body no lo trae |
| UI v2 models / agents | solo Temperature | Select Reasoning effort |
| Seed | sin effort | opcional por modelo/agente |
| Telemetría `reasoning_content` | columna + UI; sin writer | **fuera de V1** |

---

## 3. Decisiones de diseño (confirmadas)

### 3.1 Precedencia

```
EffectiveReasoningEffort(agent, llm) → *string | nil

1. Si agent.reasoning_effort IS NOT NULL  → agent
2. Else si llm.reasoning_effort IS NOT NULL → llm
3. Else → nil  (no incluir "reasoning" en el JSON upstream)
```

Espejo de `EffectiveTemperature` (`llmgateway/temperature.go`), con una diferencia: si ambos están vacíos **no** se inventa un default (temperature cae a `1.0`; reasoning se **omite** y manda el provider).

### 3.2 NULL ≠ `none`

| Valor | Significado |
|-------|-------------|
| `NULL` / vacío en **agente** | Heredar del LLM vinculado |
| `NULL` / vacío en **LLM** | No enviar `reasoning` (default del provider) |
| `none` | Desactivar reasoning **explícitamente** (hay que enviarlo; omitir ≠ apagar) |

### 3.3 Valores canónicos

`none` · `minimal` · `low` · `medium` · `high` · `xhigh`

Validación en handler (y/o CHECK SQL). Bifrost traduce a la forma del provider.

### 3.4 Override por request body (API)

**Confirmado e implementado (2026-10-11):** si el cliente ya envía `reasoning` en `/v1/chat/completions` o `/v1/responses`, **gana el body**. En el path `agent:` se conserva también el objeto del request para runs streaming y no-streaming; un objeto explícito vacío suprime los defaults, mientras que omitirlo mantiene agente > LLM. Tests unitarios focalizados del decode, resolución y wire pasan.

Paths internos sin body de cliente (`agentrun` / Eino) siempre usan `EffectiveReasoningEffort`.

### 3.5 Alcance V1 vs defer

| En V1 | Fuera de V1 |
|-------|-------------|
| Columna `reasoning_effort` en `llms` y `agents` | `reasoning.max_tokens` (budget) |
| Wire Bifrost Chat Completions vía `BifrostChatModel` | Captura `reasoning_details` → `reasoning_content` |
| Inject en LLM-only + agent passthrough | Catálogo dinámico “qué efforts soporta este modelo” |
| UI v2 models + agents + i18n | Control por-request en playground UI |
| Seed-import + fixtures opcionales | |

---

## 4. Modelo de datos

Migración Goose **`00053_reasoning_effort.sql`** (siguiente libre tras `00052`):

```sql
-- +goose Up
ALTER TABLE gratia.llms
  ADD COLUMN IF NOT EXISTS reasoning_effort TEXT;

ALTER TABLE gratia.agents
  ADD COLUMN IF NOT EXISTS reasoning_effort TEXT;

COMMENT ON COLUMN gratia.llms.reasoning_effort IS
  'Default reasoning effort for this LLM (none|minimal|low|medium|high|xhigh); NULL = omit (provider default)';

COMMENT ON COLUMN gratia.agents.reasoning_effort IS
  'Overrides linked LLM reasoning_effort when set; NULL = inherit from LLM';

-- Optional CHECK (or validate only in handlers):
-- ALTER TABLE ... ADD CONSTRAINT ... CHECK (
--   reasoning_effort IS NULL OR reasoning_effort IN
--   ('none','minimal','low','medium','high','xhigh'));

-- +goose Down
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS reasoning_effort;
ALTER TABLE gratia.llms DROP COLUMN IF EXISTS reasoning_effort;
```

**No** usar `llms.extra` para esto: campo de primera clase (CRUD, UI, seed), como `temperature`.

Tras migración: `make sqlc-generate`.

---

## 5. Runtime / wiring

### 5.1 `llmgateway`

- Extender `ChatRequest` con `Reasoning *struct{ Effort string; MaxTokens *int }` (V1 solo Effort).
- `BifrostChatModel.WithReasoning(effort string)`.
- `EffectiveReasoningEffort(agent, llm pgtype.Text) *string`.
- Tests unitarios (espejo `temperature_test.go`).

### 5.2 Paths

| Path | Comportamiento |
|------|----------------|
| `agentrun.BuildChatModel` | `WithReasoning(*EffectiveReasoningEffort(agent, llm))` si no nil |
| Agent tools passthrough | Si `payload["reasoning"]` ausente → inject efectivo |
| `prepareChatBifrost` / `prepareResponsesBifrost` (LLM) | Si body sin `reasoning` y LLM tiene effort → inject |
| Body con `reasoning` | No tocar |

### 5.3 Compatibilidad Bifrost

Bifrost acepta `reasoning.effort` en Chat Completions y Responses y traduce a OpenAI / Anthropic `thinking` / Gemini `thinking_config`. Gratia **no** implementa conversiones por provider.

---

## 6. API

| Endpoint | Campo JSON |
|----------|------------|
| `POST/PUT /api/v1/llms` | `reasoning_effort` (string opcional; omit/`null` = NULL) |
| `POST/PATCH /api/v1/agents` | `reasoning_effort` (string opcional; omit/`null` = heredar) |
| Respuestas list/get | Incluir `reasoningEffort` / `reasoning_effort` (convención existente del handler) |

Validar enum; rechazar valores desconocidos con 400.

`scripts/seed-import.sh`: reenviar `reasoning_effort` si viene en el fixture (mismo patrón que `temperature`).

---

## 7. UI

### 7.1 Ficha modelo — `/admin/build/models`

- Select junto a Temperature: *Default (provider)* | none | minimal | low | medium | high | xhigh.
- Visible solo para `type=llm` (ocultar en embeddings).

### 7.2 Ficha agente — `/admin/build/agents`

- Select: *Use LLM default* | none | minimal | … | xhigh.
- Hint: “Overrides linked model reasoning effort when set” (i18n en/es).
- Placeholder vacío = no enviar campo / NULL en DB.

### 7.3 Embed

Tras cambios en `gratia-frontend/src/`: `make frontend-embed`.

Páginas v1 (`public/lib/llms`, `agents`) solo si siguen en uso activo; prioridad = v2.

---

## 8. Seed (opcional en la misma PR o follow-up)

Sugerencia de perfiles (no bloqueante para merge del wire):

| Recurso | Effort sugerido |
|---------|-----------------|
| LLM `gemini-2.5-flash-lite` | `medium` (o NULL si se prefiere provider default) |
| Agente Security Guard | `minimal` o `none` |
| Agente Code Assistant | `high` |
| Agente Support RAG / PoC | `low` |
| Agente GratiaMesh Assistant | `medium` |

Modelos seed con soporte OpenRouter `reasoning` (ago 2026): deepseek-v4-flash, gemini-2.5-flash-lite, kimi-k2.6, minimax-m3, gemma-4-31b-it, step-3.7-flash, gpt-oss-120b. Sin soporte / N/A: image, coder-next, embeddings, ASR.

---

## 9. Checklist de implementación

- [x] Migración `00053_reasoning_effort.sql` + `make sqlc-generate`
- [x] `EffectiveReasoningEffort` + `ChatRequest.Reasoning` + `WithReasoning` + tests
- [x] Wire `agentrun.BuildChatModel`
- [x] Inject LLM-only (`prepareChatBifrost` / responses) y agent passthrough
- [x] CRUD LLM + Agent (params, response, validación)
- [x] `seed-import.sh` + fixture opcional
- [x] UI v2 models + agents + i18n en/es
- [x] `make frontend-embed`
- [x] Tests unitarios handlers/llmgateway
- [ ] Smoke manual: [`REASONING_EFFORT_MANUAL_TEST.md`](REASONING_EFFORT_MANUAL_TEST.md)

---

## 10. Criterios de aceptación

1. Crear/editar un LLM con `reasoning_effort=high` → chat LLM directo envía `reasoning.effort=high` a Bifrost (salvo body override).
2. Agente con `reasoning_effort` NULL y LLM `medium` → agent run usa `medium`.
3. Agente con `reasoning_effort=none` y LLM `high` → agent run usa `none` (override).
4. Request API con `reasoning` en body → no se pisa con la ficha.
5. UI v2 muestra y persiste el campo en ambas fichas.
6. Embeddings / modelos sin UI de effort no rompen CRUD.

---

## 11. Estimación (matriz repo)

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| Schema + Effective + ChatModel | `M` | ~200 | bajo | `migrations/`, `llmgateway/` | `go test` |
| Wire paths + CRUD + seed | `M` | ~250 | medio | `agentrun/`, `handlers/`, `scripts/` | unit + curl |
| UI v2 + i18n + embed | `M` | ~200 | bajo | `gratia-frontend/` | manual forms |
| **Total V1** | **M→L** | **~650** | **medio** (coste tokens) | — | checklist §9–10 |

---

## 12. Resumen ejecutivo

- **Problema:** sin control de reasoning; agentes usan default del provider.
- **Solución:** campo `reasoning_effort` en LLM y Agent; **agent > LLM > omit**.
- **NULL ≠ none**; body del cliente gana si trae `reasoning`.
- **V1 = effort only**; budget, captura de thinking y catálogo por modelo = defer.
- **Compatible** con Bifrost vía objeto canónico `reasoning.effort`.
