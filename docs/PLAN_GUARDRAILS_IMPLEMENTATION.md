# Plan de implementación — Guardrails (motor P0)

> **Esquema declarativo:** [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)  
> **Estrategia:** [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md) — pilar P0 Contexto gobernado  
> **Backlog:** [`TODO.md`](../TODO.md) § P0

---

## 1. Objetivo

Motor de evaluación de rules en runtime que convierta GratiaMesh de "plataforma con diseño de guardrails" a **plataforma con gobierno enforced** — prerequisito para UC-01 y UC-02.

Sin enforcement, los mitos del artículo (coste descontrolado, respuestas sin contexto, precisión no monitorizada) se materializan en producción.

---

## 2. Fases

### Fase 1 — FinOps básico (P0)

> **Implementación UI-first (periodos + user/agent/llm):** [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md).  
> V1 no usa YAML como path de config; presets YAML quedan como seed/docs.

| Ítem | Descripción | Superficie |
|------|-------------|------------|
| G1.1 | `token_quota` JSONB en users/agents/llms + defaults en `app_settings` | `migrations/`, queries |
| G1.2 | Evaluador `token_quota` pre-chat/agent (AND de subjects) | `internal/guardrails/` |
| G1.3 | Consumo desde `usage_log` (calendario o rolling; `agent_id` columna) | sqlc + guardrails |
| G1.4 | HTTP 403 + JSON al superar | handlers chat, agent, completions |
| G1.5 | UI admin: Settings defaults + Users/Agents/LLMs | `gratia-frontend` |
| G1.6 | **`spend_cap` + `max_retries` por agente** (techo por run / bucle) | `internal/guardrails/`, agentrun, presets |

**G1.6 — responsabilidad tipo ADP (Capa 3):** la cuota diaria (`token_quota`) evita quiebra de periodo; el **spend cap por run** y **max retries** evitan bucles caros en una sola invocación (análogo al “max retries” del validate-change en ADP). Ver [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md) §3.3.

| Campo / rule | Qué corta | Ejemplo |
|--------------|-----------|---------|
| `spend_cap` | Tokens (y opcional coste estimado) **por agent run / sesión de run** | agente `internal-help`: 50k tokens/run → stop + audit |
| `max_retries` | Nº máximo de llamadas LLM o rondas tool en un run | `max_llm_calls: 12`, `max_tool_rounds: 8` → finish forzado |

**Orden de evaluación con G1.1–G1.4:** primero `token_quota` (periodo); si pasa, aplicar `spend_cap`/`max_retries` durante el run. Ambos pueden `block`.

**Verificación G1.6:** agent run con `max_llm_calls: 2` + mock ChatModel que siempre pide tool → 3ª llamada no sale; métrica `gratiamesh_guardrail_blocks_total{kind="max_retries"}`; usage del run ≤ `spend_cap`.

**Verificación Fase 1 (G1.1–G1.5):** test integración usuario con límite 1000 tokens → bloqueo en request 2.

### Fase 2 — Calidad de contexto (P0)

| Ítem | Descripción | Superficie |
|------|-------------|------------|
| G2.1 | Rule `require_rag_citation` post-respuesta | `internal/guardrails/` |
| G2.2 | Detección cita en metadata SSE / message | handlers chat, agent |
| G2.3 | Bloqueo o reemplazo "No puedo responder sin fuente verificable" | agent path |
| G2.4 | Preset `guardrails.require-citations.yaml` wired | `presets/education/`, `presets/enterprise/` |

**Verificación:** agente sin chunks recuperados → no inventa; con chunks → cita presente.

### Fase 3 — Tool governance (P1)

| Ítem | Descripción |
|------|-------------|
| G3.1 | Rule `tool_allowlist` pre-run agent |
| G3.2 | Preset exam-mode (students sin tools externas) |
| G3.3 | Auditoría evento rule aplicada (campo en log) |

### Fase 4 — Metadatos semánticos (P1)

| Ítem | Descripción |
|------|-------------|
| G4.1 | Campos `owner`, `data_classification`, `contains_pii` en knowledge/datasource |
| G4.2 | Regla demo: si `contains_pii` → masking o deny agent |
| G4.3 | UI formulario metadatos en `/knowledge` |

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
**Migración:** `gratia.guardrail_rules`, opcional `gratia.groups` (G2 educación).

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
- [`PLAN_USE_CASES.md`](PLAN_USE_CASES.md) — UC-01/02 dependencias
- [`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`](INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md) — tests 19–21
