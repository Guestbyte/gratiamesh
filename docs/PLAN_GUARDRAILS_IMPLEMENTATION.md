# Plan de implementación — Guardrails (motor P0)

> **Esquema declarativo:** [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)  
> **Estrategia:** PRODUCT_STRATEGY.md (privado) — pilar P0 Contexto gobernado  
> **Backlog:** [`TODO.md`](../PUBLIC_ROADMAP.md) § P0

---

## 1. Objetivo

Motor de evaluación de rules en runtime que convierta GratiaMesh de "plataforma con diseño de guardrails" a **plataforma con gobierno enforced** — prerequisito para UC-01 y UC-02.

Sin enforcement, los mitos del artículo (coste descontrolado, respuestas sin contexto, precisión no monitorizada) se materializan en producción.

---

## 2. Fases

### Fase 1 — FinOps básico (P0)

> **Implementación UI-first (periodos + user/agent/llm):** [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md).  
> V1 no usa YAML como path de config; presets YAML quedan como seed/docs.

| Ítem | Descripción | Estado |
|------|-------------|--------|
| G1.1 | `token_quota` JSONB en users/agents/llms + defaults en `app_settings` | ✅ |
| G1.2 | Evaluador `token_quota` pre-chat/agent (AND de subjects; `used + estimated_input`) | ✅ |
| G1.3 | Consumo desde `usage_log` (calendario o rolling; `agent_id` columna) | ✅ |
| G1.4 | HTTP 403 + JSON al superar | ✅ |
| G1.5 | UI admin: Settings defaults + Users/Agents/LLMs | ✅ |
| G1.6 | **`spend_cap` + `max_retries` por agente** (techo por run / bucle) | ✅ `agents.run_budget` + ReAct loop |

**G1.6 — responsabilidad tipo ADP (Capa 3):** la cuota diaria (`token_quota`) evita quiebra de periodo; el **spend cap por run** y **max retries** evitan bucles caros en una sola invocación (análogo al “max retries” del validate-change en ADP). Ver PRODUCT_STRATEGY.md (privado) §3.3.

| Campo / rule | Qué corta | Ejemplo | Estado |
|--------------|-----------|---------|--------|
| `spend_cap` | Tokens **por agent run** | `max_tokens_per_run: 50000` → stop + audit | ✅ |
| `max_retries` | Llamadas LLM / rondas tool | `max_llm_calls: 12`, `max_tool_rounds: 8` | ✅ |
| `doom_loop_threshold` | Mismo tool+args N× consecutivos → nudge sintético (no hard stop) | `doom_loop_threshold: 3` (0=off) | ✅ 2026-08-22 |

**Orden de evaluación con G1.1–G1.4:** primero `token_quota` (periodo); si pasa, aplicar `spend_cap`/`max_retries` durante el run. Ambos pueden `block`.

**Verificación G1.6:** `TestSupervisorLeafMaxLLMCallsStops` (`max_llm_calls: 2`); `TestSupervisorLeafSpendCapStops`; `TestSupervisor_DoomLoopBlocksRepeatedToolCall`; métricas `kind=spend_cap|max_retries` + `gratiamesh_agent_doomloop_detected_total`.

**Verificación Fase 1 (G1.1–G1.5):** tests `internal/guardrails` + smoke UI Settings/Users/Agents/LLMs.

### Fase 2 — Calidad de contexto (P0)

| Ítem | Descripción | Estado |
|------|-------------|--------|
| G2.1 | Rule `require_rag_citation` post-respuesta | ✅ `internal/guardrails/` + supervisor |
| G2.2 | Detección vía `KnowledgeHits` del run | ✅ `agents.RunTrace` |
| G2.3 | Reemplazo mensaje "sin fuente verificable" | ✅ agent path |
| G2.4 | Preset `guardrails.require-citations.yaml` + enterprise run-budget | ✅ (doc/seed; UI-first config) |

### Fase 3 — Tool governance (P1)

| Ítem | Descripción |
|------|-------------|
| G3.1 | Rule `tool_allowlist` pre-run agent |
| G3.2 | Preset exam-mode (students sin tools externas) |
| G3.3 | Auditoría evento rule aplicada (campo en log) |

### Fase 4 — Metadatos semánticos (P1)

| Ítem | Descripción |
|------|-------------|
| G4.1 | `data_classification` + `contains_pii` en knowledge (owner de colección sigue siendo `owner_user_id` / discovery) | ✅ migración 00104 |
| G4.2 | `agents.pii_policy=deny` rechaza el run si alguna colección enlazada tiene `contains_pii` | ✅ `hitlgate.CheckPII` |
| G4.3 | UI knowledge para marcar PII | parcial: API `contains_pii` / `data_classification` en update; editor de agente tiene la política |

Enterprise completo (OWL/SHACL): [`OWL.md`](OWL.md), OPEN_SOURCE_STRATEGY §4.

---

## 3. Arquitectura prevista

```text
Chi middleware / handler hook
  → guardrails.Evaluator(ctx, subject, route)
       → load rules: DB (gratia.guardrail_rules) + presets YAML
       → resolve precedence (user > group > role > agent > global)
       → kinds: token_quota | spend_cap | max_retries | require_rag_citation | tool_allowlist | ...
  → allow | block | warn
  → audit log (rule_id, outcome)
```

**Paquete:** `gratia-backend/internal/guardrails/`  
**V1 storage:** columnas en entidades (`token_quota`, `agents.run_budget`, `agents.require_rag_citation`) + Settings defaults. Tabla `gratia.guardrail_rules` / groups = follow-up (YAML loader).

---

## 4. Orden de implementación

```text
G1 (FinOps) → G2 (citas) → G4.1 metadatos mínimos → G3 (tools) → G4.2–3
```

Bloqueante para: UC-01 fase A, UC-02 G1, ARS tests 19–21 (ya parciales).

---

## 5. No hacer en V1

- Motor OWL/SHACL completo (Enterprise).
- UI visual rule builder (YAML + API basta).
- Más de ~6 kinds hasta tener UC-01 en piloto (`token_quota`, `spend_cap`, `max_retries`, `require_rag_citation`, `tool_allowlist` + uno más solo si el UC lo exige).
- Spend cap en USD real-time multi-provider (V1 = tokens; pricing table = P2 FinOps).
- Max-retries a nivel cliente IDE (Roo/Cursor); solo cortamos el **run server-side** en GratiaMesh.

---

## 6. Referencias

- [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) — kinds y precedencia
- PLAN_USE_CASES.md (privado) — UC-01/02 dependencias
- [`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`](INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md) — tests 19–21
