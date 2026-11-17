# Guardrails Rules — esquema declarativo (GratiaMesh v2)

> Estado: **diseño** — implementación P0 en [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md); backlog [`TODO.md`](../PUBLIC_ROADMAP.md) § P0.  
> Marco: IA centrada en la persona — IA no neutral, ética participativa (políticas exportables), prudencia en cuotas y adopción.  
> Estrategia: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0 y §8; detalle de producto en `docs/OPEN_SOURCE_STRATEGY.md` y `PUBLIC_ROADMAP.md`.

Las **Rules** son políticas evaluadas en runtime **antes o después** de rutas críticas: chat, agent run, tool call, ingest. No sustituyen la responsabilidad humana; la hacen **auditable y configurable** por cada despliegue.

---

## 1. Principios

1. **Exportables:** JSON/YAML versionado en repo o importado por API (futuro Import/Export).
2. **Precedencia:** la regla más restrictiva aplicable gana (ver §3).
3. **Separación:** `rate_limit_per_minute` (anti-abuso HTTP) ≠ `token_quota` (presupuesto de periodo) ≠ `spend_cap` / `max_retries` (techo **por run** / bucle, responsabilidad tipo ADP).
4. **No es un Tool:** la cuota no se “invoca”; se **aplica** en middleware / agent runtime.

---

## 2. Modelo de rule (v0)

```yaml
id: string                    # único en el despliegue
kind: string                  # ver §4
attach_to: user | role | group | agent | global
attach_id: string             # ej. "student", UUID grupo, UUID agente
enabled: true
priority: 100                 # mayor = evaluar antes (opcional)
metadata:
  label: "Cuota diaria alumnos"
  ethical_principle: prudencia  # trazabilidad documental, opcional
spec: {}                      # campos según kind
```

Almacenamiento previsto: tabla `gratia.guardrail_rules` (JSONB `spec`) o ficheros en `presets/*/guardrails.*.yaml` hasta existir API.

---

## 3. Resolución de límites (`token_quota`, `spend_cap`, `max_retries`)

Orden de evaluación (más específico primero; dentro de cada nivel, el **menor** límite efectivo):

| Orden | Fuente | Campo / rule |
|-------|--------|----------------|
| 1 | Usuario | `users.daily_token_limit` (G0) o rule `attach_to: user` |
| 2 | Grupo / aula | `groups.daily_token_limit` (G2) |
| 3 | Rol | rule `attach_to: role`, ej. `student` |
| 4 | Agente | rule `spend_cap` / `max_retries` (`attach_to: agent`) o defaults de agent config |
| 5 | Global | `app_settings` default o rule `attach_to: global` |
| — | Sin valor | Sin límite de tokens (solo rate limit HTTP) |

**Ventana temporal (`token_quota`):** `period: hour | day | week | month` + `window_timezone` (IANA, ej. `Europe/Madrid`).

**Techo por run (`spend_cap` / `max_retries`):** no usan periodo calendario; se resetean al iniciar cada `agent run` (o sesión de completions atada a un run id). Complementan la cuota diaria: un usuario puede tener presupuesto de día y aun así un agente no puede quemarlo en un solo bucle.

**Consumo medido (`token_quota`):** suma `tokens_in + tokens_out` en `gratia.usage_log` para `user_id`, filtrando `sources` configurados (`session`, `agent`, `raw`).

**Consumo medido (`spend_cap`):** suma de tokens del run en curso (accumulator en `agentrun` / chat agent path).

**Acción al superar:** `on_exceed: block | warn` — `block` → HTTP 403 (pre-check) o fin de run forzado con mensaje auditable (in-run); `warn` → header/log sin cortar.

---

## 4. Kinds de rules (catálogo)

| `kind` | Propósito | Fase | Spec principal |
|--------|-----------|------|----------------|
| `token_quota` | Límite tokens por periodo | G0 user field → G1 motor | `limit_tokens`, `period`, `on_exceed`, `sources` |
| `spend_cap` | Techo tokens (opc. coste) **por run** | G1.6 | `max_tokens_per_run`, `max_estimated_usd` opcional, `on_exceed` |
| `max_retries` | Tope de bucles LLM/tool en un run | G1.6 | `max_llm_calls`, `max_tool_rounds`, `on_exceed` |
| `doom_loop` | Detección patrón repetido (mismo tool+args consecutivos) | G1.6+ ✅ UI 2026-11 | `doom_loop_threshold` en `agents.run_budget` (0=off); nudge sintético, no hard stop; badge en Operate → Runs |
| `tool_allowlist` | Solo tools permitidos | G3 ✅ 2026-11 | Runtime: `agents.tool_policy.allow[]` (vacío = sin allowlist). Preset: [`presets/education/exam-mode/`](../presets/education/exam-mode/) |
| `tool_denylist` | Prohibir tools (email, computer use…) | G3 ✅ 2026-11 | Runtime: `agents.tool_policy.deny[]` (deny gana sobre allow). UI editor de agente |
| `require_rag_citation` | Respuesta exige chunks citados | G1 / G2 | `min_sources: 1`, `knowledge_ids` opcional |
| `content_blocklist` | Bloqueo categorías en salida/entrada | G2 | `patterns`, `categories` |
| `session_max_duration` | Tiempo máximo sesión (menores) | G2 | `max_minutes` |
| `pii_masking` | Enmascarar antes de LLM | Enterprise+ | ver OWL |

### Ejemplo: `token_quota` (preset educación)

```yaml
id: edu-student-daily-tokens
kind: token_quota
attach_to: role
attach_id: student
spec:
  period: day
  limit_tokens: 15000
  window_timezone: Europe/Madrid
  on_exceed: block
  message: "Has alcanzado la cuota diaria de IA. Vuelve mañana o contacta con tu docente."
  sources: [session, agent, raw]
```

Ver [`presets/education/tutor-with-citations/guardrails.student-15k-day.yaml`](../presets/education/tutor-with-citations/guardrails.student-15k-day.yaml).

### Ejemplo: `spend_cap` + `max_retries` (agente enterprise)

```yaml
id: ent-internal-help-run-budget
kind: spend_cap
attach_to: agent
attach_id: internal-help   # indicator o UUID
spec:
  max_tokens_per_run: 50000
  on_exceed: block
  message: "Este agente alcanzó el techo de tokens del run. Reformula la pregunta o contacta con plataforma."
---
id: ent-internal-help-max-retries
kind: max_retries
attach_to: agent
attach_id: internal-help
spec:
  max_llm_calls: 12
  max_tool_rounds: 8
  on_exceed: block
  message: "El agente agotó el número máximo de pasos. Revisa tools/logs o reduce la complejidad de la tarea."
```

Origen de producto: responsabilidad ADP (Capa 3) — evitar bucles caros; ver `docs/OPEN_SOURCE_STRATEGY.md` §3.3 (privado) y [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md) G1.6.

---

## 5. Puntos de enforcement (nativo)

| Ruta | Pre-check |
|------|-----------|
| `POST /api/v1/playground/sessions/{id}/run` | `token_quota` con `used + EstimateInputTokens(message)` |
| `POST /api/v1/agents/{id}/run` | idem + contadores in-run (`llm_calls`, `tool_rounds`, tokens) |
| `POST /v1/chat/completions` | idem (`EstimateInputTokens(body)`); API key → user; agent model → agent+llm |
| `POST /v1/responses` | idem (`EstimateResponsesInputTokens(body)`); mismos subjects; ver [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) §4.5 |
| Post-respuesta | `require_rag_citation` (si no hay metadata de chunks → 422 o re-prompt) |

Métrica sugerida: `gratiamesh_guardrail_blocks_total{kind,attach_to}` (`kind` incluye `spend_cap`, `max_retries`).

---

## 6. Roadmap de implementación

| Fase | Entregable | Estado |
|------|------------|--------|
| **G0** | Columna legacy `users.daily_token_limit` (sustituida por `token_quota` JSONB) | supersedido por G1 |
| **G1** | Paquete `internal/guardrails/`; `token_quota` UI-first; `spend_cap`/`max_retries` en `agents.run_budget` | ✅ |
| **G2** | `require_rag_citation` post-respuesta + presets doc | ✅ (mínimo); groups/import pack ⬜ |
| **G3** | `tool_policy` allow/deny por agente + doom-loop UI + Operate invocations | ✅ 2026-11-17 |
| **G2+** | Tool `export_session_sources`; Skills loader | ⬜ |

---

## 7. Relación con otros mecanismos

| Mecanismo | Rol |
|-----------|-----|
| **Tool** | Acciones del agente (`search_knowledge`, `export_session_sources`) |
| **Skill** | Instrucciones y banners UI (disclaimer, modo tutor) |
| **Template / Preset** | Bundle agent + knowledge + rules + skills |
| **OWL / Enterprise** | Reglas semánticas ENS; Core usa subset declarativo |

Referencia presets: [`presets/education/README.md`](../presets/education/README.md).
