# Plan: Auto-mejora de prompt de agente (eval-driven)

> Investigación + diseño funcional e implementación para GratiaMesh.  
> **Estado:** MVP + Accept + accept history + hard-gate on Accept · **Fecha:** 2026-09-05  
> **Decisiones cerradas:** ciclos configurables (1–8) · researcher LLM configurable · **no mutar agente durante ciclos**; mutación solo con **Accept** · Accept respeta `eval_hard_gate_enabled` (candidato run); `force` auditado.  
> **Dependencias:** Eval Suite MVP + Fase 3 · [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md).

---

## 1. Objetivo

Permitir un **proceso de automejora del system prompt** de un agente (o del `system_prompt` override de una suite LLM) guiado por **eval runs**:

1. El operador pide **N ciclos** de investigación/mejora.
2. Cada ciclo: inspecciona contexto (tools, knowledge bindings, dataset + fallos del último eval) → propone un prompt candidato → aplica (versión) → re-ejecuta la misma Eval Suite → mide.
3. Si hay **regresión** (pass rate / primary judge / umbrales de suite), **revierte** al prompt anterior y prueba **otra estrategia**.
4. Al terminar: deja el mejor prompt visto (o el baseline si ninguno mejora) + informe de ciclos.

No sustituye curación humana del dataset ni cambia jueces para “ganar” score (regla Foundry: optimizar el agente, no debilitar el golden set).

---

## 2. Problema que resuelve

Hoy el admin itera prompt a mano: edita agente → run suite → mira gaps → repite. Eso es lento, no versiona candidatos de forma sistemática y no aprovecha el gap analysis ya existente (`internal/eval/gap_analysis.go`, tool `gm_analyze_eval_*`).

El auto-improve formaliza ese bucle con:

- **Contrato de éxito** = umbrales de la suite + no-regresión vs baseline del ciclo 0.
- **Memoria de intentos** = historial de prompts + scores + estrategia usada.
- **Guardrails** = presupuesto tokens/coste, max ciclos, no mutar dataset/judges, opcional dry-run (solo propone).

---

## 3. Modelo funcional

### 3.1 Entidad: Prompt Improve Job

| Campo | Descripción |
|-------|-------------|
| `id` | UUID |
| `suite_id` | Eval Suite ancla (dataset pin + judges + budgets + thresholds) |
| `target_ref` | `agent_id` (MVP) o `suite overrides` si target=llm |
| `max_cycles` | 1–N (cap duro p.ej. 8) |
| `status` | `pending` \| `running` \| `completed` \| `failed` \| `cancelled` |
| `baseline_prompt` | Prompt al inicio (inmutable en el job) |
| `best_prompt` / `best_run_id` / `best_score` | Mejor candidato aceptado |
| `current_prompt` / `current_run_id` | Estado vivo |
| `cycles[]` | Historial (ver §3.3) |
| `budgets` | Hereda/cap de suite + `max_cost_usd` propio del job |
| `created_by` | Usuario |

### 3.2 Contexto de investigación (por ciclo)

Entrada al “researcher” (LLM de plataforma o judge LLM):

| Fuente | Qué aporta |
|--------|------------|
| **Agent** | System prompt actual, description, tool list (nombres + short desc), knowledge/retriever bindings |
| **Dataset** | Muestra de filas + tags; **prioridad a casos fallidos** del último run |
| **Eval run** | Summary, comparison vs baseline, per-case judge reasons (gap analysis) |
| **Historial del job** | Estrategias ya intentadas + prompts rechazados (evitar loops) |

Salida estructurada (JSON):

```json
{
  "strategy": "clarify_tool_use | tighten_rag_cite | reduce_hallucination | format_contract | recover_from_regression",
  "hypothesis": "…",
  "proposed_system_prompt": "…",
  "risks": ["…"],
  "focus_case_ids": ["…"]
}
```

### 3.3 Ciclo (máquina de estados)

```text
[baseline run] ──► score0
       │
       ▼
 for c in 1..max_cycles:
   research(context) → candidate_prompt + strategy
   apply_candidate (versioned; no overwrite silently)
   eval_run(suite) → score_c
   if regression(score_c, best_or_baseline):
     revert_to(best_or_baseline)
     mark strategy failed; next strategy bias
   else if improved:
     best ← candidate
   else:
     keep best; optional “explore” next strategy
 done → report + leave agent on best (or require human confirm)
```

**Regresión** (MVP): reutilizar lógica de suite:

- `pass_rate` cae más de `thresholds.regression_delta_pp` vs **best aceptado** (no solo vs run previa fallida).
- O primary judge avg / adherence bajo `adherence_min` / `pass_rate_min`.
- O hard gate si está activo.

**Empate:** no cambiar best; gastar ciclo solo si aún quedan estrategias no probadas.

### 3.4 Estrategias de prompt (catálogo inicial)

Orden sugerido (el researcher elige con bias a las no fallidas):

| ID | Intención |
|----|-----------|
| `clarify_tool_use` | Cuándo/cómo llamar tools; anti-tool-spam |
| `tighten_rag_cite` | Citar knowledge; no inventar si retrieval vacío |
| `reduce_hallucination` | Abstenerse / pedir aclaración |
| `format_contract` | Formato de salida alineado a `expected_behavior` |
| `role_scope` | Acotar rol vs preguntas fuera de dominio |
| `recover_from_regression` | Tras revert: cambio mínimo (surgical edit) distinto al fallido |

El catálogo es extensible; no hardcodear el texto del prompt — solo la **directiva** al researcher.

### 3.5 UX / API (producto)

**UI Operate (o detalle de agente):** “Auto-improve prompt” → elige suite, max ciclos, apply mode:

- `propose_only` — genera candidatos + runs en sandbox overrides (no escribe agente).
- `apply_best_on_success` — al final PATCH agent system prompt al best (con `sofiaConfirm`).
- `apply_each_improvement` — escribe en vivo cada mejora (más riesgoso; requiere versionado).

**API (borrador):**

| Método | Ruta | Descripción |
|--------|------|-------------|
| POST | `/api/v1/eval/suites/{id}/prompt-improve` | Encola job (`max_cycles`, `apply_mode`) |
| GET | `/api/v1/eval/prompt-improve/{id}` | Estado + cycles |
| POST | `/api/v1/eval/prompt-improve/{id}/cancel` | Cancela (como eval run) |

**Platform tools (assistant):**

- `gm_start_prompt_improve` / `gm_get_prompt_improve` / `gm_cancel_prompt_improve`
- Reutiliza `gm_analyze_eval_*`, `gm_list_eval_*`, lectura de agente/tools/knowledge.

**CLI:** `gratiamesh eval prompt-improve --suite … --cycles 3 --wait`.

---

## 4. Diseño de implementación

### 4.1 Capas

| Capa | Package / superficie | Responsabilidad |
|------|----------------------|-----------------|
| Schema | `migrations/00NNN_eval_prompt_improve.sql` | Jobs + cycle rows (JSONB ok) |
| Domain | `internal/eval/promptimprove/` | State machine, regression check, strategy catalog |
| Researcher | `promptimprove/research.go` | LLM call → JSON candidate (Bifrost) |
| Apply | `promptimprove/apply.go` | Agent PATCH vs suite `target_overrides.system_prompt` |
| Worker | `jobs/worker_prompt_improve.go` | Orquesta: baseline run → loop → finish |
| Eval reuse | `evalrunner` + enqueue suite run | Bloquear/wait run (poll o callback job chain) |
| Handlers / tools / UI / CLI | como §3.5 | Superficie operador |

### 4.2 Versionado del prompt (crítico)

Sin versionado de agente completo, MVP mínimo:

1. **Job store** guarda `baseline_prompt` + cada `proposed_system_prompt`.
2. Aplicación al agente: solo al final si `apply_best_on_success`, o
3. Durante el loop usar **`target_overrides.system_prompt` en un fork de suite / run snapshot** sin tocar el agente publicado (preferido).

Si `PLAN_AGENT_VERSIONING` está listo: cada apply crea `agent_version` draft; best se marca `candidate` / `published` tras confirmación.

**Recomendación:** ciclo MVP = overrides en eval run (agente live intacto) + botón “Promote best to agent”.

### 4.3 Encadenado de eval runs

Opciones:

| Opción | Pros | Contras |
|--------|------|---------|
| A. Job padre espera hijos `eval_run` (poll status) | Simple, reusa worker | Polling |
| B. Job chain / continuation payload | Elegante | Más infra jobs |
| C. Síncrono en mismo worker | Menos jobs | Timeouts largos, peor aislamiento |

**MVP: A** — `prompt_improve` worker encola `eval_run`, espera `completed|failed|cancelled` con backoff, respeta cancel del job padre.

### 4.4 Coste y límites

- Cap `max_cycles` (default 3, max 8).
- Heredar `budgets.max_cost_usd` de suite; abortar job si coste acumulado (eval + researcher) supera.
- Researcher model: `judge_llm_id` o setting `default_prompt_improve_llm_id`.
- No paralelizar ciclos (secuencial por diseño).

### 4.5 Seguridad / gobernanza

- Solo admin / owner del agente.
- No auto-aplicar a agentes `system` / platform assistant sin flag explícito.
- Audit log: quién lanzó, best prompt hash, run ids.
- Prompt injection: researcher recibe tools/knowledge como **datos**, no como instrucciones ejecutables; system prompt del researcher fijo + JSON schema estricto.

---

## 5. Fases

| Fase | Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|------|-------------|------|--------|------------|--------------|
| **0** | Spec + API draft + strategy catalog (docs) | ✅ | S | ~200 docs | bajo | este plan | review producto |
| **1** | Schema job + worker loop + overrides-only eval | ✅ | L | ~600 | alto | migrations, jobs, promptimprove | unit state machine + smoke suite |
| **1** | Researcher LLM + gap context pack | ✅ | M | ~250 | medio | research.go | golden JSON parse tests |
| **2** | API + cancel + platform tools | ✅ | M | ~300 | medio | handlers, tools | assistant smoke |
| **2** | UI wizard + progress + promote best | ✅ parcial | M | ~350 | medio | eval-suites | E2E; promote = copy advisory |
| **3** | Apply modes + agent versioning hook | 📋 | M | ~200 | alto | agents CRUD | diferido (no mutate) |
| **3** | CLI `--wait` + informe export | ✅ | S | ~150 | bajo | gratiamesh-cli | `eval prompt-improve` |

**Fuera de alcance inicial:** mutar tools/knowledge automáticamente; reescribir dataset; continuous online self-tune; multi-agente swarm.

---

## 6. Criterios de éxito (producto)

1. Con suite + dataset fijados, N=3 ciclos produce informe con ≥1 candidato y decisión best/baseline.
2. Regresión artificial (prompt malo forzado) → revert automático y estrategia distinta en el siguiente ciclo.
3. Agente publicado no cambia en modo `propose_only`.
4. Coste del job respeta cap; cancel deja agente/overrides coherentes (best o baseline).
5. Reproducible: mismo suite pin + mismo researcher seed/temp≈0 → candidatos estables en tests con mock LLM.

---

## 7. Relación con lo existente

| Pieza actual | Uso |
|--------------|-----|
| Eval Suite / Run | Oráculo de calidad |
| Gap analysis | Input principal al researcher |
| Soft/hard gate | Señales de regresión / bloqueo promote |
| `target_overrides` (Fase 3 LLM + agent overrides) | Sandbox de prompt sin publicar |
| Platform assistant tools eval | Orquestación conversacional |
| Agent versioning (si/cuando) | Promote durable |

---

## 8. Decisiones (cerradas)

1. **Ciclos en sandbox** — candidatos vía `target_snapshot`; el agente no cambia hasta **Accept** explícito.
2. **Accept** aplica `best_prompt` (o `cycle_index` / `prompt`) al `system_prompt` del agente target, o a `target_overrides` si la suite es LLM. Si hard gate está ON y el run del candidato falla soft-gate → 409; `force=true` override auditado.
3. **Max ciclos** default 3, cap 8; researcher LLM opcional.
4. Promote automático / auto-apply al terminar el job = no (solo botón/API accept).
---

## 9. Resumen ejecutivo

Feature = **job async** que cierra el loop *eval → analizar fallos + inventario tools/knowledge → reescribir system prompt → re-eval → revert si regresa*. Se apoya en Eval Suite ya shipped; el valor nuevo es la **máquina de estados con estrategias y versionado de candidatos**, no otro harness de scoring.
