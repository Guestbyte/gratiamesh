# Guardrails Rules — esquema declarativo (GratiaMesh v2)

> Estado: **diseño** — implementación P0 en [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md); backlog [`TODO.md`](../TODO.md) § P0.  
> Marco: IA centrada en la persona — IA no neutral, ética participativa (políticas exportables), prudencia en cuotas y adopción.  
> Estrategia: [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md), [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0 y §8.

Las **Rules** son políticas evaluadas en runtime **antes o después** de rutas críticas: chat, agent run, tool call, ingest. No sustituyen la responsabilidad humana; la hacen **auditable y configurable** por cada despliegue.

---

## 1. Principios

1. **Exportables:** JSON/YAML versionado en repo o importado por API (futuro Import/Export).
2. **Precedencia:** la regla más restrictiva aplicable gana (ver §3).
3. **Separación:** `rate_limit_per_minute` (anti-abuso HTTP) ≠ `token_quota` (presupuesto pedagógico/económico).
4. **No es un Tool:** la cuota no se “invoca”; se **aplica** en middleware.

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

## 3. Resolución de límites (`token_quota`)

Orden de evaluación (más específico primero; dentro de cada nivel, el **menor** límite efectivo):

| Orden | Fuente | Campo / rule |
|-------|--------|----------------|
| 1 | Usuario | `users.daily_token_limit` (G0) o rule `attach_to: user` |
| 2 | Grupo / aula | `groups.daily_token_limit` (G2) |
| 3 | Rol | rule `attach_to: role`, ej. `student` |
| 4 | Agente | `agents.max_tokens_per_run` (tope por ejecución, no diario) |
| 5 | Global | `app_settings` default o rule `attach_to: global` |
| — | Sin valor | Sin límite de tokens (solo rate limit HTTP) |

**Ventana temporal:** `period: day | week | month` + `window_timezone` (IANA, ej. `Europe/Madrid`).

**Consumo medido:** suma `tokens_in + tokens_out` en `gratia.usage_log` para `user_id`, filtrando `sources` configurados (`session`, `agent`, `raw`).

**Acción al superar:** `on_exceed: block | warn` — `block` → HTTP 403 + cuerpo JSON; `warn` → header `X-Gratia-Token-Quota: exceeded` + log (sin bloquear).

---

## 4. Kinds de rules (catálogo)

| `kind` | Propósito | Fase | Spec principal |
|--------|-----------|------|----------------|
| `token_quota` | Límite tokens por periodo | G0 user field → G1 motor | `limit_tokens`, `period`, `on_exceed`, `sources` |
| `tool_allowlist` | Solo tools permitidos | G1 | `allowed_tools: []` |
| `tool_denylist` | Prohibir tools (email, computer use…) | G1 | `denied_tools: []` |
| `require_rag_citation` | Respuesta exige chunks citados | G1 | `min_sources: 1`, `knowledge_ids` opcional |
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

---

## 5. Puntos de enforcement (nativo)

| Ruta | Pre-check |
|------|-----------|
| `POST /api/v1/chat/sessions/{id}/messages` | `token_quota`, `tool_*`, sesión |
| `POST /api/v1/agents/{id}/run` | idem + `agents.enabled` |
| `POST /v1/chat/completions` | idem (API key → user) |
| Post-respuesta | `require_rag_citation` (si no hay metadata de chunks → 422 o re-prompt) |

Métrica sugerida: `gratiamesh_guardrail_blocks_total{kind,attach_to}`.

---

## 6. Roadmap de implementación

| Fase | Entregable |
|------|------------|
| **G0** | Columna `users.daily_token_limit`; middleware suma `usage_log`; 403 |
| **G1** | Paquete `internal/guardrails/`; kinds `token_quota`, `tool_allowlist`, `require_rag_citation`; roles `teacher`/`student` |
| **G2** | Tabla `groups`; import manifest presets; UI cuota en modal usuario |
| **G2+** | Tool `export_session_sources`; Skills loader |

---

## 7. Relación con otros mecanismos

| Mecanismo | Rol |
|-----------|-----|
| **Tool** | Acciones del agente (`search_knowledge`, `export_session_sources`) |
| **Skill** | Instrucciones y banners UI (disclaimer, modo tutor) |
| **Template / Preset** | Bundle agent + knowledge + rules + skills |
| **OWL / Enterprise** | Reglas semánticas ENS; Core usa subset declarativo |

Referencia presets: [`presets/education/README.md`](../presets/education/README.md).
