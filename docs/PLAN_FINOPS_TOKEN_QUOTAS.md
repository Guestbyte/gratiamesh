# Plan — FinOps token quotas (UI-first)

> **Estado:** implementación V1 (A0–A3) **✅** · G1.6 / citation = Slice B ✅ (ver `PLAN_GUARDRAILS_IMPLEMENTATION.md`)  
> **Backlog:** [`TODO.md`](../PUBLIC_ROADMAP.md) § P0 Contexto gobernado  
> **Esquema rules (referencia, no path de config V1):** [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)  
> **Motor genérico:** [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md)

---

## 1. Objetivo

Cuotas de tokens **enforceadas** por sujeto, configurables solo desde **admin UI** (Settings / Users / Agents / LLMs). Sin YAML como path de configuración en V1.

---

## 2. Periodos — decisión y buenas prácticas

| Periodo UI | Semántica | Cuándo usarlo |
|------------|-----------|----------------|
| **Día / semana / mes / hora** | Ventana **calendario** en timezone IANA (default Settings) | Cuotas institucionales; `hour` para techos cortos en agentes/modelos |
| **Cada N días** | Ventana **rodante** (`now - N×24h`) | Presupuestos continuos; evita cliff a medianoche y dumping al final del periodo |

**Por qué rodante para “cada N días”:** es el patrón habitual en cloud billing / spend caps (más difícil de jugar el borde del calendario). Periodos fijos de N días desde el alta del usuario se dejan fuera de V1.

**Otras prácticas aplicadas:**

- Evaluar **todas** las cuotas aplicables (user ∧ agent ∧ llm); la primera que falle bloquea con `subject` explícito.
- `NULL` en entidad = **heredar** default de Settings; `limit_tokens: 0` = **sin límite** (override explícito, sólo admin). **No existen planes "tokens ilimitados" como propuesta comercial**; cualquier override de 0 queda auditado (quién/cuándo/por qué) y se muestra en el dashboard FinOps.
- Pre-check antes de llamar al LLM: bloquea si `used + estimated_input >= limit`, donde `estimated_input = ceil(runes/4)` del mensaje (playground/agent) o del body (`/v1/chat/completions`).
- **Overshoot residual:** la estimación no incluye tokens de **salida** ni contexto inyectado mid-run (RAG/tools); requests en paralelo pueden acumular. Aceptable V1; techos por run → `agents.run_budget` (G1.6).
- Mensaje 403 auditable + métrica `gratiamesh_guardrail_blocks_total{kind="token_quota",subject=…}`.
- **AI-Lite routing (V2):** si el task es conversión de formato, OCR tabular o formateo predecible → enrutar a scripts/parsers (Tika, pdfcpu, etc.) **antes** de gastar tokens en el LLM upstream. Detalle → [`OPERATIONS.md`](../OPERATIONS.md) § *AI-Lite / no-LLM shortcut*. Conecta con [`TODO.md`](../PUBLIC_ROADMAP.md) § Investigación *From Tokenmaxxing to Token Rationing*.

---

## 3. Modelo mental (UI)

```text
Settings  →  defaults globales (user / agent / LLM) + timezone
Users     →  override de ESTE humano
Agents    →  override de ESTE agente
LLMs      →  override de ESTE modelo
```

Campos comunes: modo (Inherit / Unlimited / Custom), `limit_tokens`, `period`, `period_days` (si rolling), `timezone` (calendario).

---

## 4. Datos

| Tabla | Campo |
|-------|--------|
| `app_settings` | `default_user_token_quota`, `default_agent_token_quota`, `default_llm_token_quota` (JSONB), `token_quota_timezone` (TEXT) |
| `users` / `agents` / `llms` | `token_quota` JSONB (NULL = inherit) |
| `usage_log` | `agent_id` UUID NULL + índice `(agent_id, created_at DESC)` |

Spec JSONB:

```json
{
  "limit_tokens": 15000,
  "period": "day",
  "period_days": null,
  "timezone": "Europe/Madrid"
}
```

`period`: `hour` | `day` | `week` | `month` | `rolling_days` (`period_days` 1–366).

`hour` = ventana calendario de la hora actual en timezone IANA (resetea al empezar la siguiente hora).

---

## 5. Enforcement

| Ruta | Subjects chequeados |
|------|---------------------|
| `POST .../playground/sessions/{id}/run` | user + llm |
| `POST .../agents/{id}/run` | user + agent + llm (si linked) |
| `POST /v1/chat/completions` | user + (agent\|llm) según target |
| `POST /v1/responses` | user + (agent\|llm) según target (paridad chat; ver [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) §4.5) |

Respuesta bloqueo: HTTP **403**

```json
{
  "error": "token_quota_exceeded",
  "subject": "user",
  "message": "...",
  "used": 14900,
  "estimated_input": 200,
  "limit": 15000,
  "period": "day",
  "resets_at": "2026-08-08T00:00:00+02:00"
}
```

`estimated_input` solo aparece cuando el pre-check reservó tokens de entrada (`EstimateInputTokens`).

---

## 6. Fuera de V1 (period quotas)

- Rule builder / YAML enforced / cuotas por rol o grupo  
- Pricing USD multi-provider  
- Estimación de salida (`max_output`) / historial completo de sesión en el reserve  

**Ya entregado en Slice B (no es “fuera”):** `spend_cap` / `max_retries` (`agents.run_budget`, G1.6) y `require_rag_citation`. H8/H9 seguridad cerrados. Reserve de **input** (heurística `runes/4`) está en el pre-check V1.

### 6.1 G1.6+ — Soft-warn / pause-for-approval (P1 FinOps)

Hoy `spend_cap` **hard-kills** el run. Patrón enterprise (Harness Worker Agents, 2026-06): al acercarse al presupuesto, **pausar y pedir aprobación** antes de seguir gastando.

| | |
|---|---|
| **Comportamiento** | Umbral configurable (default 80% del `spend_cap` o de la cuota de periodo); run → `awaiting_approval`; owner/admin confirma o aborta |
| **Por qué** | Token rationing accionable: el humano valida el riesgo de coste (HITL L2), no solo un 403 a posteriori |
| **Deps** | Canal de notificación (#14 alertas / Slack diferido); UI run detail; estado de job/run |
| **Refs** | NN 06 · `PRODUCT_STRATEGY.md` §3.3 (privado) gobierno de coste |

---

## 7. Plan de pruebas

### 7.1 Unitarios (`make test` / paquete `internal/guardrails`)

| Test | Criterio |
|------|----------|
| `WindowStart` day/week/month/hour | Inicio correcto en timezone |
| `WindowStart` rolling_days | `now - N*24h` |
| `Resolve` inherit / unlimited / custom | Precedencia NULL → default; 0 → no limit |
| `Check` block cuando used ≥ limit | Decision block + subject |
| `Check` block cuando used + reserved ≥ limit | Message con estimated input; `Reserved` en Decision |
| `EstimateInputTokens` | `ceil(runes/4)`; vacío → 0 |
| `ParseSpec` inválido | Error o treat as unlimited según contrato |

### 7.2 Manuales (k3s-dev)

1. **Settings:** default user `1000` tokens / día; timezone `Europe/Madrid`; Save.  
2. **Users:** user A Inherit → debe heredar 1000; user B Custom 500/día; user C Unlimited.  
3. Generar usage (Playground LLM) hasta superar límite B → **403** con `subject=user`.  
4. **LLMs:** límite bajo en un modelo → mismo flow → `subject=llm`.  
5. **Agents:** límite bajo + run playground → `subject=agent`; verificar `usage_log.agent_id` relleno.  
6. Periodo **rolling_days=1** con límite bajo → bloquea tras uso reciente.  
7. Confirmar rate limit HTTP en Settings sigue independiente.
8. **`POST /v1/responses`** (LLM y agente W2+): mismos 403/`subject` que chat; usage `source=responses` / `responses_agent` cuenta en el mismo pool (`operation=chat`).

### 7.3 Regresión

- Login / list users / edit agent / edit LLM sin tocar cuota.  
- Chat sin cuotas configuradas (todo NULL) → sin 403.
