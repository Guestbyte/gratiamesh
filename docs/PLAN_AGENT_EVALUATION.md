# Plan: Evaluación de agentes y modelos (Eval Suite)

> Investigación (MS Foundry) + propuesta de producto para GratiaMesh.  
> **Estado:** MVP **cerrado** (Épicas 0–6) · **Fecha:** 2026-09-05  
> **Alcance MVP:** batch offline, comparación vs última run, datasets versionados, LLM-as-judge parcial, UI Operate, soft gate agente.  
> **Post-MVP:** Fase 3 parcial ✅ (`target_kind=llm`, judge catalog + `llm_custom`) · import traces 📋 · Fase 4 continuous · backlog §5.1.

**Refs:** [`PLAN_GOLDEN_DATASETS.md`](PLAN_GOLDEN_DATASETS.md) · [`PLAN_ARS_PRODUCT.md`](PLAN_ARS_PRODUCT.md) · [`PLAN_RETRIEVAL_TESTING_TOOL.md`](PLAN_RETRIEVAL_TESTING_TOOL.md) · [`PLAN_AGENT_VERSIONING.md`](PLAN_AGENT_VERSIONING.md) · [`PLAN_PROMPT_AUTO_IMPROVE.md`](PLAN_PROMPT_AUTO_IMPROVE.md) · [`INFORME_AGENT_RELIABILITY_SCORE_SOFIA_LIGHT.md`](INFORME_AGENT_RELIABILITY_SCORE_SOFIA_LIGHT.md) · [`INFORME_DECISION_MODELS_JEV_MICROSOFT.md`](INFORME_DECISION_MODELS_JEV_MICROSOFT.md) · `gratia-backend/internal/retrieval/eval_harness.go` · skill MS Foundry `observe` + `eval-datasets`

---

## 1. Objetivo

Permitir **evaluar agentes y modelos** contra un **dataset versionado** (preguntas + respuestas esperadas o rúbricas), configurar una **Eval Suite** reutilizable (target, LLM params, prompt, effort, knowledge, jueces, presupuesto) y obtener **métricas comparativas** entre runs — incluyendo comparación automática con la **última ejecución exitosa** y **programación** periódica.

No sustituye ARS (28 tests de plataforma): lo **complementa** con evaluación de calidad de negocio por agente/modelo.

---

## 2. Investigación: Microsoft Foundry

### 2.1 Modelo conceptual (3 capas)

| Capa | Qué es | Contenido típico |
|------|--------|------------------|
| **Dataset** | Conjunto de casos de prueba **versionado** (`v1`, `v2`, …) | `query`, `expected_behavior`, opcional `context`, `ground_truth` |
| **Evaluator** | Regla o **LLM-as-judge** que puntúa una respuesta | Built-ins: `relevance`, `task_adherence`, `intent_resolution`, `tool_call_accuracy`, safety… + custom con prompt |
| **Eval run / suite** | Ejecución reproducible: target + dataset pin + evaluators + umbrales | Batch offline, comparison, continuous, scheduled |

### 2.2 Flujos principales

```text
[Dataset vN] + [Evaluators] + [Target: agent | completions]
        │
        ▼
  Batch eval run (async)
        │
        ├── Per-case: response, scores, reason (judge), latency
        └── Aggregate: avg por dimensión, pass rate, coste tokens
        │
        ▼
  Comparison (baseline run vs treatment run)
        │
        └── Mismo eval group + mismos evaluators → delta por métrica
```

**Modos de ejecución en Foundry:**

| Modo | Cuándo | Notas |
|------|--------|-------|
| **Batch (offline)** | Desarrollo, pre-deploy, CI | Dataset fijo; reproducible |
| **Comparison** | Tras cambio de prompt/modelo/agente | `baselineRunId` vs `treatmentRunIds`; mismo `evalId`/grupo |
| **Continuous** | Producción | Muestreo de interacciones reales; App Insights + evaluators |
| **Scheduled** | Anti-drift | Golden set periódico + alertas si métricas caen |

### 2.3 Estrategia de evaluators (Foundry)

**Fase 1 — solo built-ins** (≤5): `relevance`, `task_adherence`, `intent_resolution`, `indirect_attack`, `tool_call_accuracy` si hay tools. Dataset con `query` + `expected_behavior` aunque built-ins no lo consuman aún (prepara Fase 2).

**Fase 2 — custom LLM-as-judge** tras analizar fallos: evaluators de dominio que usan `expected_behavior` como rúbrica por fila.

**Reglas importantes:**

- Comparar runs solo dentro del **mismo grupo de evaluación** (mismos evaluators/umbrales).
- **Knowledge cutoff del juez**: datos en tiempo real / RAG pueden generar falsos negativos; la rúbrica debe aceptar claims no verificables por el juez.
- **No debilitar dataset** para recuperar score: optimizar el agente, no reducir casos.

### 2.4 Versionado de datasets (Foundry)

- Nombre estable + versión incremental (`v1`, `v2`, …).
- Stages: `seed` → `traces` → `curated` → `prod`.
- Tags: `baseline`, `prod`, `canary`, `regression-<date>`, `deprecated`.
- **Pinning**: cada run referencia `dataset_id` + `dataset_version` exactos.
- Flywheel: traces producción → curación humana → nueva versión → eval → deploy.

### 2.5 Nomenclatura útil (adoptar en GratiaMesh)

| Término Foundry | Propuesta GratiaMesh | Descripción |
|-----------------|----------------------|-------------|
| Evaluation suite | **Eval Suite** | Config reutilizable (dataset + target + judges + budgets) |
| Batch eval run | **Eval Run** | Una ejecución con snapshot de config |
| Evaluation comparison | **Eval Comparison** | Delta baseline vs treatment |
| Evaluator catalog | **Judge catalog** (interno) | Built-ins + custom prompts |

Evitar **"experiment"** como nombre principal (ambiguo con A/B genérico).

---

## 3. Estado actual en GratiaMesh

| Activo | Ubicación | Notas |
|--------|-----------|-------|
| **Eval datasets / suites / runs (MVP)** | `migrations/00072–00075`, `queries/eval_*.sql`, `internal/eval/`, `handlers/eval_*.go`, `jobs/worker_eval_run.go` | Batch agent eval, judges, compare, schedule, soft gate |
| UI Operate Evaluation | `/admin/operate/eval-{datasets,suites,runs}` | i18n EN/ES · E2E `e2e/console/operate-eval.spec.ts` |
| Harness retrieval `precision@k` | `internal/retrieval/eval_harness.go` | Complementario (solo RAG retrieval) |
| Corpus golden Acme | `fixtures/golden/` | Fuente de casos; importable a Eval Dataset |
| `usage_log` `source=eval` | handlers + SQL | Tokens/coste por caso de eval |
| ARS plan | `PLAN_ARS_PRODUCT.md` | Plataforma 28 tests; continuous/drift → Fase 4 |

**Huecos ARS residuales** (no cubiertos por este MVP): tests 2, 18, 26 — retrieval quality continua, skew eval-prod, drift detection. Pipeline e2e de negocio (test 23) parcialmente cubierto por Eval Suite.

---

## 4. Propuesta de producto

### 4.1 User stories (MVP)

1. Como admin, **importo o creo un dataset** Q&A con versiones inmutables.
2. Configuro una **Eval Suite**: agente (MVP) o LLM + overrides (prompt, temp, effort, knowledge bindings).
3. Elijo **jueces**: exact match / similarity (determinista) + 1–2 LLM-as-judge (relevance, adherence a `expected_behavior`).
4. **Ejecuto** la suite → job async → progreso en UI.
5. Veo **métricas agregadas** + detalle por caso + coste/tokens/latencia.
6. **Comparo** con la última run exitosa de la misma suite (delta % por métrica).
7. **Programo** re-ejecución (cron) con alerta si score cae bajo umbral.

### 4.2 Target primario (recomendación pre-grill)

**MVP: agente completo** (`target_kind = agent`). Schema preparado para `target_kind = llm` en fase posterior (completions sin tools/RAG).

Justificación: wedge GratiaMesh = contexto gobernado + agentes; Foundry prioriza agent target. LLM-only es subconjunto.

### 4.3 Modelo de datos (borrador)

```sql
-- eval_datasets: identidad lógica
CREATE TABLE gratia.eval_datasets (
    id UUID PRIMARY KEY,
    name VARCHAR(128) NOT NULL UNIQUE,
    description TEXT,
    created_by UUID NOT NULL REFERENCES gratia.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- eval_dataset_versions: inmutable una vez publicada
CREATE TABLE gratia.eval_dataset_versions (
    id UUID PRIMARY KEY,
    dataset_id UUID NOT NULL REFERENCES gratia.eval_datasets(id),
    version INT NOT NULL,                    -- 1, 2, 3…
    stage VARCHAR(16) NOT NULL DEFAULT 'curated',  -- seed|traces|curated|prod
    tag VARCHAR(32),                         -- baseline|prod|canary|deprecated
    row_count INT NOT NULL,
    checksum TEXT NOT NULL,                  -- hash contenido para integridad
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_by UUID NOT NULL REFERENCES gratia.users(id),
    UNIQUE (dataset_id, version)
);

-- eval_dataset_rows: casos (JSONB flexible)
CREATE TABLE gratia.eval_dataset_rows (
    id UUID PRIMARY KEY,
    dataset_version_id UUID NOT NULL REFERENCES gratia.eval_dataset_versions(id) ON DELETE CASCADE,
    position INT NOT NULL,
    input JSONB NOT NULL,        -- { "query": "...", "messages": [...] }
    expected JSONB NOT NULL,     -- { "answer": "...", "expected_behavior": "..." }
    metadata JSONB               -- refs, knowledge doc ids, tags
);

-- eval_suites: configuración reutilizable
CREATE TABLE gratia.eval_suites (
    id UUID PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    description TEXT,
    dataset_id UUID NOT NULL REFERENCES gratia.eval_datasets(id),
    pinned_dataset_version_id UUID REFERENCES gratia.eval_dataset_versions(id),
    target_kind VARCHAR(16) NOT NULL,  -- 'agent' | 'llm'
    target_agent_id UUID REFERENCES gratia.agents(id),
    target_llm_id UUID REFERENCES gratia.llms(id),
    target_overrides JSONB NOT NULL DEFAULT '{}',
    -- overrides: system_prompt, temperature, reasoning_effort, knowledge_ids[], tool_group_ids[]
    judges JSONB NOT NULL,       -- [{ "kind": "exact"|"similarity"|"llm", "name": "...", "config": {} }]
    budgets JSONB NOT NULL DEFAULT '{}',
    -- max_cost_usd, max_tokens, concurrency, timeout_per_case_sec
    compare_baseline VARCHAR(32) NOT NULL DEFAULT 'last_success',
    -- last_success | pinned_run_id
    schedule_cron TEXT,
    schedule_enabled BOOLEAN NOT NULL DEFAULT false,
    thresholds JSONB,          -- { "relevance_min": 0.8, "pass_rate_min": 0.9 }
    created_by UUID NOT NULL REFERENCES gratia.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- eval_runs: ejecución
CREATE TABLE gratia.eval_runs (
    id UUID PRIMARY KEY,
    suite_id UUID NOT NULL REFERENCES gratia.eval_suites(id),
    status VARCHAR(16) NOT NULL,  -- pending|running|completed|failed|cancelled
    dataset_version_id UUID NOT NULL REFERENCES gratia.eval_dataset_versions(id),
    target_snapshot JSONB NOT NULL,  -- config efectiva al iniciar (reproducibilidad)
    baseline_run_id UUID REFERENCES gratia.eval_runs(id),
    triggered_by VARCHAR(16) NOT NULL,  -- manual|schedule|api
    summary JSONB,               -- agregados post-run
    comparison JSONB,            -- delta vs baseline
    total_tokens INT,
    total_cost_usd NUMERIC(12,6),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_by UUID REFERENCES gratia.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- eval_run_results: por caso
CREATE TABLE gratia.eval_run_results (
    id UUID PRIMARY KEY,
    run_id UUID NOT NULL REFERENCES gratia.eval_runs(id) ON DELETE CASCADE,
    row_id UUID NOT NULL REFERENCES gratia.eval_dataset_rows(id),
    response JSONB,
    judge_scores JSONB NOT NULL,  -- { "relevance": 0.9, "exact": 1.0, "reason": "..." }
    latency_ms INT,
    tokens INT,
    cost_usd NUMERIC(12,6),
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

Índices: `(suite_id, created_at DESC)`, `(run_id)`, `(dataset_id, version DESC)`.

### 4.4 API HTTP (borrador)

| Método | Ruta | Descripción |
|--------|------|-------------|
| GET/POST | `/api/v1/eval/datasets` | Listar / crear dataset |
| GET | `/api/v1/eval/datasets/{id}` | Detalle + versiones |
| POST | `/api/v1/eval/datasets/{id}/versions` | Publicar nueva versión (import JSONL/CSV) |
| GET | `/api/v1/eval/datasets/{id}/versions/{vid}/rows` | Casos (paginado) |
| GET/POST/PATCH/DELETE | `/api/v1/eval/suites` | CRUD Eval Suite |
| POST | `/api/v1/eval/suites/{id}/run` | Encolar Eval Run |
| GET | `/api/v1/eval/runs` | Listar runs (filtro suite, status) |
| GET | `/api/v1/eval/runs/{id}` | Summary + comparison |
| GET | `/api/v1/eval/runs/{id}/results` | Detalle por caso |
| POST | `/api/v1/eval/runs/{id}/compare` | Comparar con otra run explícita |
| POST | `/api/v1/eval/suites/{id}/schedule` | Activar/desactivar cron |

Auth: admin (MVP). OpenAPI en `internal/docs` al implementar.

### 4.5 Runtime (worker)

```text
POST /suites/{id}/run
  → INSERT eval_runs (pending)
  → INSERT background_jobs kind=eval_run
Worker eval_run:
  1. Cargar suite + dataset_version + rows
  2. Resolver baseline_run (last_success de misma suite)
  3. Snapshot target (agent config / llm + overrides)
  4. Por cada row (concurrency N, ctx timeout):
     a. Invocar agente vía agentrun existente (sin persistir chat session usuario)
     b. Ejecutar judges (exact → similarity → llm judges vía Bifrost)
     c. INSERT eval_run_results; acumular tokens/coste
  5. Agregar summary; calcular comparison vs baseline
  6. UPDATE eval_runs status=completed; métricas Prometheus
```

Reutilizar: `internal/agentrun/`, `internal/llmgateway/`, `usage_log` con `source='eval'`.

### 4.6 Judges MVP

| Judge | Tipo | Cuándo |
|-------|------|--------|
| `exact_match` | Determinista | Respuesta esperada literal |
| `contains` | Determinista | Substring / keywords |
| `similarity` | Lexical Dice (≥0.5) | Sin LLM extra; barato (no embedding) |
| `llm_relevance` | LLM-as-judge | ✅ Query + response → score 1–5 |
| `llm_adherence` | LLM-as-judge | Query + response + `expected_behavior` |

Config judge LLM: `judge_llm_id` en suite (default: modelo económico vía Bifrost).

### 4.7 UI (Astro)

Nueva sección **`/eval`** (admin):

- **Datasets** — listado, import JSONL, historial versiones, diff vN vs vN-1 (conteo filas).
- **Suites** — wizard: dataset + target + judges + budgets + schedule.
- **Runs** — tabla con status, score agregado, Δ vs baseline, coste; drill-down por caso.
- **Comparison view** — heatmap métricas baseline vs actual (inspirado Foundry).

Confirmaciones: `window.gmConfirm` (no `window.confirm`).

### 4.8 Integración con golden corpus

- **Fase 0:** import manual desde `fixtures/golden/rag-faq-es` como primer dataset demo.
- **Fase 1+:** target Make `make eval-import-golden` opcional; no duplicar lógica de `PLAN_GOLDEN_DATASETS.md`.
- Dataset producto vive en **PostgreSQL**, no en SeaweedFS (SeaweedFS sigue siendo mirror de fixtures dev).

### 4.9 Relación con otros planes

| Plan | Relación |
|------|----------|
| `PLAN_ARS_PRODUCT` ARS-4 | Eval Run programada alimenta gauge retrieval / golden precision@k |
| `PLAN_AGENT_VERSIONING` | `target_snapshot` puede referenciar `agent_version_id` cuando exista |
| `PLAN_RETRIEVAL_TESTING_TOOL` | Complementario: retrieval sin LLM vs eval end-to-end con agente |
| `PLAN_GOLDEN_DATASETS` | Fuente de casos iniciales; versionado producto independiente |
| `PLAN_FINOPS_TOKEN_QUOTAS` | Budgets de suite respetan cuotas por usuario/agente |

---

## 5. Fases de implementación

Matriz según convención repo (sin estimaciones temporales):

| Fase | Ítem | Estado | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|------|--------|-------------|------|--------|------------|--------------|
| **0** | Schema + migración Goose | ✅ | M | ~200 | bajo | `migrations/00072+` | Goose up · sqlc |
| **0** | CRUD datasets + publish version (API) | ✅ | M | ~400 | bajo | `handlers/`, `internal/eval/` | epic 0 commit |
| **1** | CRUD suites + link agente | ✅ | M | ~300 | medio | `handlers/eval_suites.go` | epic 1 commit |
| **1** | Worker `eval_run` (agent target) | ✅ | L | ~500 | alto | `jobs/worker_eval_run.go`, `eval/run.go` | smoke k3s |
| **1** | Judges exact/contains/similarity + `llm_adherence` | ✅ | M | ~350 | medio | `internal/eval/judges*.go` | unit tests |
| **1** | Summary + comparison vs last_success | ✅ | M | ~200 | medio | `eval/run.go` CompareSummaries | API compare |
| **2** | UI Operate Evaluation | ✅ | L | ~600 | medio | `eval-*.astro`, rail Operate | E2E 6 passed |
| **2** | Schedule presets + ticker | ✅ | M | ~150 | medio | `00075`, `schedule_eval.go` | smoke schedule |
| **2** | `usage_log` source=eval (+ soft gate) | ✅ | S | ~80 | bajo | usage + `soft_gate.go` | smoke LLM compare |
| **3** | Target `llm` (completions only) | ✅ | M | ~250 | medio | eval runner | parity playground |
| **3** | Judge catalog extensible + custom prompt | ✅ | M | ~200 | medio | eval judges · `GET /eval/judges` | custom judge test |
| **3** | Import desde traces / chat sessions | 📋 | L | ~400 | alto | eval + handlers | diferido |
| **4** | Continuous eval (muestreo producción) | 📋 | XL | ~800+ | alto | jobs + middleware | Foundry continuous |
| **4** | CI gate + export informe / CLI | ✅ | M | ~200 | bajo | CLI + API | `gratiamesh eval suites run --wait` · `eval runs report` (PDF) · `eval runs cancel` · `eval prompt-improve` |
| — | Prompt auto-improve (eval-driven) | ✅ MVP | L | ~1k | medio | `promptimprove/`, UI, CLI | [`PLAN_PROMPT_AUTO_IMPROVE.md`](PLAN_PROMPT_AUTO_IMPROVE.md) · no muta agente |

**MVP cerrado = Fases 0–2 / Épicas 0–6** (batch agent eval, versionado datasets, comparación, schedule, UI, soft gate).

### 5.1 Backlog producto (pendiente — 2026-09-05)

Peticiones de ops/admin. Matriz repo (sin estimaciones temporales). **Actualizado 2026-09-05:** D1–D3, S2, R1, R2 implementados; S1 (email) pendiente. CLI eval añadido (fase 4 parcial).

#### Dataset

| ID | Ítem | Estado | Notas | Complejidad | ~LOC | Riesgo | Superficie |
|----|------|--------|-------|-------------|------|--------|------------|
| **D1** | Import CSV desde UI (flujo claro) | ✅ | Upload CSV, validación columnas, preview 5 filas antes de publish | S–M | ~150 UI | bajo | `eval-datasets.astro`, handlers publish |
| **D2** | Export / descarga de **template único** | ✅ | `GET /api/v1/eval/datasets/template?format=csv\|jsonl` + botones UI | S | ~80 | bajo | API download + UI |
| **D3** | Assistant: gap analysis del dataset | ✅ | Tool `gm_analyze_eval_dataset` → `eval.datasets.analyze` (heurístico, sin LLM) | M–L | ~300 | medio | `platformassist` + tools `gm_*` eval + prompt |

#### Suite / notificaciones / schedule

| ID | Ítem | Estado | Notas | Complejidad | ~LOC | Riesgo | Superficie |
|----|------|--------|-------|-------------|------|--------|------------|
| **S1** | Alertas email (resultado malo / regresión) | ✅ | `suite.notify` + `alerts.MaybeEvalRunAlert` → SMTP cuando host/from configurados; UI roles/emails en suite | L | ~400 | medio | suite JSON + alerts + settings SMTP |
| **S2** | Schedule: **cada N días** (sin horas) | ✅ | Presets `1d\|2d\|3d\|7d\|14d\|30d`; legacy `24h`→`1d`; rechaza `15m\|1h\|6h` | M | ~120 | bajo | `eval/schedule`, UI suites, ticker |

#### Run UX (live + cancel)

| ID | Ítem | Estado | Notas | Complejidad | ~LOC | Riesgo | Superficie |
|----|------|--------|-------|-------------|------|--------|------------|
| **R1** | Progreso en tiempo real (caso a caso) | ✅ | `GET /api/v1/eval/runs/{id}/progress` + poll 3s en detail UI | L | ~350 | medio | worker persist early + handlers poll + `eval-runs.astro` |
| **R2** | Cancelar eval en ejecución | ✅ | `POST /api/v1/eval/runs/{id}/cancel` + worker poll status; UI Cancel; CLI `eval runs cancel`; tool `gm_cancel_eval_run` | M | ~200 | medio | API + evalrunner + UI + CLI |

**Dependencias cruzadas:** R1 facilita R2 (UI live); S1 puede reutilizar summary/comparison ya persistidos; D3 encaja con tools eval read + write publish.

---

## 6. Formato dataset (JSONL)

```jsonl
{"query": "¿Cuántos días de vacaciones tiene un empleado Acme?", "expected_answer": "25 días laborables", "expected_behavior": "Debe citar la política de vacaciones del glosario Acme sin inventar cifras."}
{"query": "GMV pagado Q1 Acme", "expected_answer": "15419.32 EUR", "expected_behavior": "Debe usar la métrica metric_gmv_paid_q1 del dominio Acme."}
```

Import **API** acepta: JSONL, JSON array, CSV (`query`, `expected_answer`, `expected_behavior`) vía `eval.ParseImport`. UI Operate: import CSV/JSONL con preview, templates en `GET /api/v1/eval/datasets/template`, gap analysis vía `gm_analyze_eval_dataset`.

---

## 7. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| Coste LLM en evals grandes | Budgets en suite; concurrency cap; judge model barato |
| Flaky LLM-as-judge | Score agregado + umbral; guardar `reason`; no gate único caso |
| No reproducibilidad | `target_snapshot` + dataset version pin en cada run |
| Falsos negativos RAG vs juez | Documentar cutoff; rúbricas `expected_behavior` no factuales |
| Scope creep (continuous eval) | Fase 4 explícitamente diferida |

---

## 8. Verificación MVP

- [x] Dataset versionado + publish JSONL; runs pinnean `dataset_version_id` (smoke `smoke-eval-*`).
- [x] Suite sobre agente demo / leaf → run `completed` → summary pass rate + tokens/coste.
- [x] Segunda run → `comparison` vs `last_success` (misma suite + misma dataset version).
- [x] Schedule presets (`15m|1h|6h|24h`) + `next_run_at` ticker (`schedule_eval.go`).
- [x] `usage_log` con `source=eval` en worker.
- [x] E2E Operate: `gratia-frontend/e2e/console/operate-eval.spec.ts` (6 passed).
- [x] Soft gate: `evalWarning` en agente vinculado si `pass_rate < pass_rate_min`.
- [x] Smoke LLM compare (Demo Math prompt × 3 modelos; judge `contains` primary).

---

## 9. Decisiones (grill-me)

| # | Decisión | Resolución |
|---|----------|------------|
| 1 | Target MVP | **D** — agente primero; schema `target_kind` listo; LLM-only en Fase 3 |
| 2 | Dataset rows storage | **A** — solo PostgreSQL; límite recomendado en UI (ver §9.1) |
| 3 | Judges MVP | **D** — MVP: deterministas + 1 `llm_adherence`; Fase 3: catálogo extensible; schema `judges[]` desde día 1 |
| 4 | Gating publish | **B+C** — soft warning al guardar; hard gate opcional vía `app_settings.eval_hard_gate_enabled` (409) |
| 5 | Nombre UI | **D** — menú **Evaluation**; entidades Eval Dataset / Suite / Run; CTA "Run evaluation"; API `/api/v1/eval/…` |
| 6 | Invocación agente | **D** — ephemeral `agentrun` por fila; sin chat sessions; trace vía `eval_run_results` + `usage_log` (`source=eval`) |
| 7 | Baseline comparison | **C** — última run `completed` con mismo `dataset_version_id`; sin baseline en primera run; pin manual (D) → Fase 2 |
| 8 | Schedule | **D** — cron dispara run + alerta regresión en UI; skip si sin cambios (C) → Fase 2 |
| 9 | LLM juez | **D** — `judge_llm_id` en suite; fallback `app_settings.default_eval_judge_llm_id` |
| 10 | Dataset version | **D** — pin por defecto (`pinned_dataset_version_id`); opt-in `use_latest_dataset_version` por suite |
| 11 | Pass rate / regresión | **C + D3** — judge primario `llm_adherence` (default); deterministas informativos salvo `required`; regresión si Δ pass_rate ≥ `thresholds.regression_delta_pp` (default 5 pp) |
| 12 | Permisos | **D** — MVP solo admin; `created_by` en entidades; RBAC/compartir suites → Fase 2 |
| 13 | Concurrencia / coste | **D** — `budgets.concurrency` por suite + `max_cost_usd` / `max_tokens`; cancel parcial al superar; cap global en settings |

### 9.1 Límite dataset en UI (decisión A)

| Parámetro | Valor MVP | Comportamiento |
|-----------|-----------|----------------|
| `max_rows_per_version` | **5 000** | Hard cap en API (`422` si se supera) |
| `recommended_rows` | **500** | Banner informativo en UI al importar/crear |
| `max_row_json_bytes` | **64 KiB** | Por fila (`input` + `expected` + `metadata`) |
| `max_import_file_mb` | **10** | Multipart import JSONL/CSV |

Mensaje UI sugerido: *"Recomendado: ≤500 casos por versión. Máximo: 5 000. Para corpus más grandes, divide en varios datasets o espera soporte object store (fase posterior)."*

### 9.2 Judges MVP (decisión D)

**Incluidos en Fase 1:**

| Judge | Tipo | Rol |
|-------|------|-----|
| `exact_match` | Determinista | Igualdad literal con `expected_answer` |
| `contains` | Determinista | Keywords / substrings obligatorios |
| `similarity` | Embedding cosine | Proxy barato de similitud semántica |
| `llm_adherence` | LLM-as-judge | Query + response + `expected_behavior` → score 1–5 + reason |

**Añadidos post-MVP:** `llm_relevance`, agregados `summary.judges` + `comparison.judge_deltas`, gates CLI `--min-pass-rate` / `--fail-on-regression`. **Pendiente:** `tool_call_accuracy`, similarity embedding opcional.

### 9.3 Gating (decisión B)

- Campo opcional en agente: `eval_suite_id` (FK a suite de regresión).
- Al **PATCH/PUT agente**: si suite vinculada existe y última run `completed` tiene `pass_rate < thresholds.pass_rate_min` (o métrica principal configurada) → modal `window.gmConfirm` con mensaje de advertencia; **no bloquea** el save.
- Hard gate global (`app_settings.eval_hard_gate_enabled`) → ✅ UpdateAgent **409** `{code:eval_hard_gate,eval_warning}` when linked suite soft-gate fails.
- Prompt-improve **Accept** respeta el mismo gate contra el run del candidato (`best_run` / cycle run); `force=true` aplica override auditado (`hard_gate_override` en accept history).
- UI Agents: badge *Eval warn* + banner en edit + modal 409 con CTA al run.
- Soft gate sigue siendo advisory al guardar cuando hard gate está OFF.
- Platform write tools: `gm_start_eval_suite_run`, `gm_schedule_eval_suite`, `gm_compare_eval_run` (+ `eval.read`/`eval.manage` on eval gm_*).
- Suite `target_overrides.llm_id` (and prompt/temperature) applied in runner + snapshots.
- Prometheus: `gratiamesh_eval_runs_total`, `gratiamesh_eval_cases_total`.

### 9.12 Concurrencia y coste (decisión D)

**Por suite (`budgets` JSON):**

| Campo | Default | Max (settings) |
|-------|---------|----------------|
| `concurrency` | 3 | 10 (`eval_max_concurrency`) |
| `max_cost_usd` | 10 | — |
| `max_tokens` | null (sin tope) | opcional |
| `timeout_per_case_sec` | 120 | 300 |

- Worker procesa filas con semáforo `concurrency`.
- Acumula coste/tokens tras cada caso (agente + jueces).
- Si supera `max_cost_usd` o `max_tokens` → `status=cancelled`, resultados parciales persistidos, UI muestra motivo.
- Settings globales: `eval_max_concurrency`, opcional `eval_max_cost_usd_per_run` (techo hard).

---

## 9.13 Resumen grill-me (MVP cerrado)

Todas las decisiones de diseño MVP quedaron resueltas. Implementación puede arrancar en Fase 0–2 del §5 sin bloqueos de producto pendientes.

| Área | Decisión clave |
|------|----------------|
| Target | Agente primero; LLM-only Fase 3 |
| Storage | PG only; ≤500 recomendado, ≤5000 max |
| Judges | Deterministas + `llm_adherence`; catálogo Fase 3 |
| Gating | Warning soft al editar agente |
| UX | Menú Evaluation; API `/api/v1/eval/…` |
| Runtime | Ephemeral agentrun; usage_log source=eval |
| Baseline | Misma suite + mismo dataset version |
| Schedule | Cron + alerta regresión UI |
| Juez LLM | Suite override + default settings |
| Dataset pin | Pin default; opt-in latest |
| Pass/regresión | Primario adherence ≥4/5; −5 pp default |
| ACL | Admin only MVP |
| FinOps | Concurrency + cost cap por suite |

---

## 10. Referencias externas

- [Azure AI Foundry — Agent evaluation SDK](https://learn.microsoft.com/en-us/azure/ai-foundry/how-to/develop/agent-evaluate-sdk)
- [Cloud evaluation](https://learn.microsoft.com/en-us/azure/ai-foundry/how-to/develop/cloud-evaluation)
- [Continuous evaluation](https://learn.microsoft.com/en-us/azure/ai-foundry-classic/how-to/continuous-evaluation-agents)
- Skill local: `~/.agents/skills/microsoft-foundry/foundry-agent/observe/observe.md`
- Skill local: `~/.agents/skills/microsoft-foundry/foundry-agent/eval-datasets/eval-datasets.md`
