# Plan — FinOps token quotas (UI-first)

> **Estado:** implementación V1 (A0–A3)  
> **Backlog:** [`TODO.md`](../TODO.md) § P0 Contexto gobernado  
> **Esquema rules (referencia, no path de config V1):** [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)  
> **Motor genérico:** [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md)

---

## 1. Objetivo

Cuotas de tokens **enforceadas** por sujeto, configurables solo desde **admin UI** (Settings / Users / Agents / LLMs). Sin YAML como path de configuración en V1.

---

## 2. Periodos — decisión y buenas prácticas

| Periodo UI | Semántica | Cuándo usarlo |
|------------|-----------|----------------|
| **Día / semana / mes** | Ventana **calendario** en timezone IANA (default Settings) | Cuotas institucionales (educación, “resetea a medianoche”) |
| **Cada N días** | Ventana **rodante** (`now - N×24h`) | Presupuestos continuos; evita cliff a medianoche y dumping al final del periodo |

**Por qué rodante para “cada N días”:** es el patrón habitual en cloud billing / spend caps (más difícil de jugar el borde del calendario). Periodos fijos de N días desde el alta del usuario se dejan fuera de V1.

**Otras prácticas aplicadas:**

- Evaluar **todas** las cuotas aplicables (user ∧ agent ∧ llm); la primera que falle bloquea con `subject` explícito.
- `NULL` en entidad = **heredar** default de Settings; `limit_tokens: 0` = **sin límite** (override explícito).
- Pre-check antes de llamar al LLM (ligero overshoot posible con requests paralelos — aceptable V1).
- Mensaje 403 auditable + métrica `gratiamesh_guardrail_blocks_total{kind="token_quota",subject=…}`.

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

`period`: `day` | `week` | `month` | `rolling_days` (`period_days` 1–366).

---

## 5. Enforcement

| Ruta | Subjects chequeados |
|------|---------------------|
| `POST .../playground/sessions/{id}/run` | user + llm |
| `POST .../agents/{id}/run` | user + agent + llm (si linked) |
| `POST /v1/chat/completions` | user + (agent\|llm) según target |

Respuesta bloqueo: HTTP **403**

```json
{
  "error": "token_quota_exceeded",
  "subject": "user",
  "message": "...",
  "used": 15020,
  "limit": 15000,
  "period": "day",
  "resets_at": "2026-08-08T00:00:00+02:00"
}
```

---

## 6. Fuera de V1

- Rule builder / YAML enforced / cuotas por rol o grupo  
- Pricing USD multi-provider  
- Soft-warn 80% / reserve tokens  
- `spend_cap` / `max_retries` por run (G1.6 — Slice B)  
- H8/H9 seguridad residual (en paralelo ops)

---

## 7. Plan de pruebas

### 7.1 Unitarios (`make test` / paquete `internal/guardrails`)

| Test | Criterio |
|------|----------|
| `WindowStart` day/week/month | Inicio correcto en timezone |
| `WindowStart` rolling_days | `now - N*24h` |
| `Resolve` inherit / unlimited / custom | Precedencia NULL → default; 0 → no limit |
| `Evaluate` block cuando used ≥ limit | Decision.Block + subject |
| `Evaluate` allow cuando under | Allow |
| `ParseSpec` inválido | Error o treat as unlimited según contrato |

### 7.2 Manuales (k3s-dev)

1. **Settings:** default user `1000` tokens / día; timezone `Europe/Madrid`; Save.  
2. **Users:** user A Inherit → debe heredar 1000; user B Custom 500/día; user C Unlimited.  
3. Generar usage (Playground LLM) hasta superar límite B → **403** con `subject=user`.  
4. **LLMs:** límite bajo en un modelo → mismo flow → `subject=llm`.  
5. **Agents:** límite bajo + run playground → `subject=agent`; verificar `usage_log.agent_id` relleno.  
6. Periodo **rolling_days=1** con límite bajo → bloquea tras uso reciente.  
7. Confirmar rate limit HTTP en Settings sigue independiente.

### 7.3 Regresión

- Login / list users / edit agent / edit LLM sin tocar cuota.  
- Chat sin cuotas configuradas (todo NULL) → sin 403.
