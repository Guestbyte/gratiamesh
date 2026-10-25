# Plan: Panel de jueces LLM con agregación dependiente (Modelo de Ising)

> **Estado:** Propuesta · **Fecha:** 2026-09-15
> **Fuente:** *Dependence-Aware Label Aggregation for LLM-as-a-Judge via Ising Models* — Balasubramanian, Podkopaev, Kasiviswanathan (Amazon Science / ICML 2026, [arXiv:2601.22336](https://arxiv.org/html/2601.22336v1)).
> **Refs repo:** [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) (Eval Suite MVP cerrado) · [`PLAN_ARS_PRODUCT.md`](PLAN_ARS_PRODUCT.md) · [`PLAN_GOLDEN_DATASETS.md`](PLAN_GOLDEN_DATASETS.md) · [`INFORME_DECISION_MODELS_JEV_MICROSOFT.md`](INFORME_DECISION_MODELS_JEV_MICROSOFT.md) (un voto de modelo de decisión no es evidencia independiente del LLM) · `gratia-backend/internal/eval/` · `gratia-backend/internal/evalrunner/`.

---

## 1. Problema

El sistema Eval Suite hoy ejecuta **un único LLM-as-judge** por suite (`llm_adherence`, `judge_llm_id`) y agrega con `AggregateCasePass` (primary + required). Si escalamos a un **panel de varios jueces LLM** para reducir flakiness, el riesgo es replicar el error que denuncia el paper:

- Los jueces LLM **no son independientes**: comparten familia de modelo, datos de entrenamiento, plantillas de prompt y modos de fallo.
- La **mayoría simple/ponderada** sobrecuenta el acuerdo: si 6 de 8 jueces se equivocan en bloque (mismo linaje), parecen 6 evidencias cuando son ~1–2 repetidas.
- El paper demuestra (teorema Curie-Weiss, §3) que con dependencia el predictor condicionalmente independiente puede tener **riesgo no evanescente** aunque cada juez por separado sea mejor que aleatorio, mientras el predictor dependiente converge a 0.

**Consecuencia práctica:** queremos medir y descontar la redundancia del panel, **sin etiquetas humanas** (agregación no supervisada), y reportar una confianza **ajustada por correlación real** entre jueces.

---

## 2. Qué propone el paper (adaptado)

Modelo de agrupación de etiquetas binarias `J_i = (J_{i1},…,J_{iK}) ∈ {0,1}^K` para un ítem `i`, con etiqueta latente `Y_i ∈ {0,1}`. Dentro de cada clase se modela un **campo magnético local** `h_j` (fiabilidad del juez `j`) y una **matriz de acoplamiento simétrica** `W_jk` (dependencia par a par). Dos reglas Bayes-óptimas:

| Modelo | Regla de decisión | Coste de estimación | Cuándo |
|--------|-------------------|----------------------|--------|
| **Class-independent Ising** (`W^0 = W^1`) | **Lineal**: `1{b0 + Σ a_j·J_j ≥ 0}` — un voto ponderado con pesos corregidos por correlación | Barato (EM + pseudo-likelihood) | Panel pequeño o datos limitados |
| **Class-dependent Ising** (`W^0 ≠ W^1`) | **Cuadrática**: `1{b0 + Σ a_j·J_j + Σ b_jk·J_j·J_k ≥ 0}` — el desacuerdo *entre* clases importa | Más parámetros (K²/2); necesita más ítems | Panel grande, correlación que cambia con la clase |

Estimación: **EM** (E-step aproximado + M-step por pseudo-likelihood), sin supervisión. Resultados reportados: **+9% a +14% vs majority vote** en relevancia, toxicidad y summarization (Tabla 1 del paper).

---

## 3. Alcance propuesto para GratiaMesh

### 3.1 Objetivo (user stories)

1. Como admin, configuro una suite con un **panel de N jueces LLM** (distintos `llm_id`, mismo/los mismos rubrics).
2. El runner consulta a **todos** los jueces; por caso guarda los **votos binarios** de cada uno (score 1–5 → pass/fail umbralizado) + razones.
3. Tras el run, estimo (EM, sin etiquetas) los **pesos por juez** y las **correlaciones par a par** del panel.
4. La **decisión final por caso** sale de la regla Ising (lineal o cuadrática, según configuración y datos).
5. Métricas nuevas: **`redundancy` del panel** (¿cuántas "evidencias independientes" efectivas hay?), **correlaciones** por par, y **confianza ajustada** por caso.
6. Comparación con baseline: misma lógica que hoy (`CompareSummaries`) pero sobre la decisión Ising.

### 3.2 Fuera de alcance (para acotar)

- ⛔ No sustituir métricas deterministas (`exact/contains/similarity`): siguen como hoy (baratas, no LLM).
- ⛔ No hacer "continuous eval" ni muestreo de producción (sigue diferido — Fase 4 de `PLAN_AGENT_EVALUATION.md`).
- ⛔ No implementar el paper al completo (e.g. Potts multiclase, análisis asintótico): solo la regla Bayes para el caso binario.
- ⛔ No estimar con **etiquetas humanas** (ground truth) — el pipeline queda **no supervisado** como el paper. Para *validación* sí se admite un dataset golden con `expected_answer` como oráculo de *medida*, no como *entrada* del modelo.

---

## 4. Diseño

### 4.1 Modelo de datos (migración Goose nueva)

Hoy `eval_run_results.judge_scores` es JSONB con `[]JudgeScore`. Para el panel necesitamos, **sin romper** el esquema actual:

```sql
-- 000NNN_eval_judge_panel.sql (borrador)
-- (a) Suite: lista de jueces del panel (llm_id + prompt override).
--     Se reutiliza suite.judges[] con kind=llm_panel (ver 4.2); no hace falta tabla.
ALTER TABLE gratia.eval_suites ADD COLUMN panel_aggregator JSONB;
-- { "mode": "class_dep_isng" | "class_indep_isng" | "weighted" | "majority",
--   "binarize_threshold": {"score_min": 4.0},
--   "require_min_judges": 3, "require_min_items": 80 }

-- (b) Parámetros estimados por run (persistidos para reproducibilidad + drill-down)
CREATE TABLE gratia.eval_panel_fits (
    id UUID PRIMARY KEY,
    run_id UUID NOT NULL REFERENCES gratia.eval_runs(id) ON DELETE CASCADE,
    mode VARCHAR(24) NOT NULL,              -- class_dep_isng | class_indep_isng
    judge_ids JSONB NOT NULL,               -- [uuid llm_id, ...] orden estable
    fields JSONB NOT NULL,                  -- { "h0": [...], "h1": [...] } o { "c": [...] }
    couplings JSONB,                        -- clase-indep: W (KxK, sin diagonal) ; clase-dep: {W0, W1}
    intercept float8 NOT NULL,              -- b0
    effective_judges float8 NOT NULL,       -- nº efectivo de evidencias independientes
    correlation_matrix JSONB,               -- Matriz de correlación empírica par a par (para UI)
    redundancy_ratio float8 NOT NULL,       -- 1 - effective_judges/K (0 = totalmente independiente)
    n_items int4 NOT NULL,                  -- casos usados para el fit
    converged bool NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_eval_panel_fits_run ON gratia.eval_panel_fits(run_id);

-- (c) Voto binario por juez y por caso, desnormalizado para análisis/UI.
ALTER TABLE gratia.eval_run_results ADD COLUMN panel_votes JSONB;
-- [ { "judge_llm_id": ..., "judge_name": "...", "score": 4, "vote": 1, "reason": "..." }, ... ]
```

> **Decisión:** no crear tabla `eval_panel_judges` — la lista de jueces vive en `suite.judges[]` (ya JSONB). `eval_panel_fits` es la única tabla nueva; `panel_votes` y `panel_aggregator` son columnas nuevas en tablas existentes. Minimiza superficie y migración.

### 4.2 Configuración de la suite

Nueva kind de judge en `internal/eval/suite.go` (reutiliza infraestructura `JudgeSpec`):

```go
const (
    JudgeLLMAdherence = "llm_adherence"   // hoy: único juez por suite (judge_llm_id)
    JudgeLLMPanel     = "llm_panel"       // NUEVO: N jueces, agregación dependiente
)

// JudgeSpec.Config para llm_panel:
// { "judges": [ { "llm_id": "...", "name": "...", "system_prompt": "..." }, ... ],
//   "aggregator": { "mode": "class_dep_isng", "score_min": 4.0 } }
```

- `judge_llm_id` de la suite sigue siendo el *default* para el juez único (`llm_adherence`).
- `llm_panel` **es primario por definición** (la decisión del panel decide el caso). Validación: `primaryCount` en `NormalizeSuite` debe admitir `llm_panel` como primary y prohibir combinarlo con otro primary.

### 4.3 Algoritmo (nuevo módulo `internal/eval/panel.go` + `internal/eval/panel_ising.go`)

```
Por caso i (ya tenemos votos binarios J_ij de los K jueces LLM del panel):
  decision_i = IsingDecision(fit, J_i)        // §4.4
  confianza_i = |log-odds| mapeado a [0,1]    // calibración

Después de procesar todos los casos n:
  fit = FitIsingPanel(votes n×K, mode)        // §4.5 — una sola vez por run
  persistir eval_panel_fits + métricas de redundancia
```

### 4.4 Regla de decisión (predicción)

Dado el fit `(b0, a_j, b_jk)` y el vector de votos `J`:

```text
class-independent:  score(J) = b0 + Σ_j a_j·J_j                          → pass = score ≥ 0
class-dependent:    score(J) = b0 + Σ_j a_j·J_j + Σ_{j<k} b_jk·J_j·J_k   → pass = score ≥ 0
```

- `J_j ∈ {0,1}` = `(score_juez >= score_min)` (binarización; `score_min` default 4.0 = `DefaultAdherenceMin`).
- Si el fit no convergió o hay < `require_min_items`, **fallback determinista**: weighted vote con pesos = fiabilidad empírica (`p_j = fracción de votos=1 / nitems`) — nunca bloquea el run.

### 4.5 Estimación (fit) — sin etiquetas

Implementación pragmática (aloja el EM del paper, App. D):

1. **Binarizar** scores → votos `{0,1}` (umbral `score_min`); casos con juez ausente → imputar con la media del juez (o excluir el caso si < `require_min_judges` votos).
2. **Class-independent**: estimar con EM los campos `c_j` (logits por juez) y la matriz `W` por **pseudo-likelihood** (regresión logística por pares). Regla = pesos `a_j = c_j` por correlación corregida.
3. **Class-dependent**: mismo esquema pero `W0 ≠ W1` → el término cuadrático `b_jk = W1_jk − W0_jk`; requiere `n ≳ 4·K²` ítems para estabilidad (ver §5.3).
4. **Convergencia**: EM hasta Δlog-lik < ε o máx 100 iter; guardar `converged` y nº de ítems efectivos.

### 4.6 Runtime: dónde encaja

| Punto hoy | Cambio |
|-----------|--------|
| `evalrunner/run.go:98–100` — resuelve `judgeModel` único | Resolver **panel** (`[]BifrostChatModel`) si `NeedPanelJudge(judges)` |
| `evalrunner/result.go:finishCaseJudges` — itera judges LLM 1×1 con `judgeModel` | Para `llm_panel`: llamar `ScorePanelCase(ctx, panelModels, spec, in)` → consulta a **cada juez en paralelo** (`errgroup`), recolecta votos + razones |
| `evalrunner/run.go:RunExecutor` — tras el `g.Wait()` | `fit := FitIsingPanel(...)` con los votos acumulados; luego **re-decidir** casos con el fit (2ª pasada solo si mode Ising) |
| `evalrunner/run.go:summary` | Añadir métricas de panel (ver 4.7) |
| `eval.AggregateCasePass` | Si hay `llm_panel`, la decisión del panel **sustituye** la puerta primary/required; el resto de deterministas siguen informativos |

> **Coste:** el panel multiplica el coste de jueces por K. Budgets (`max_cost_usd`, `max_tokens`) **ya cuentan** el consumo real vía `usage_log source=eval`; el semáforo `concurrency` aplica a casos, y dentro de un caso los K jueces corren en paralelo con su propio timeout.

### 4.7 Métricas y summary nuevos

En `eval_runs.summary` (JSON) y en `compare.go`:

```text
pass_rate            // igual que hoy, pero según decisión Ising cuando hay panel
panel: {
  mode, judge_count, effective_judges, redundancy_ratio,
  mean_corr, max_corr_pair,            // [j,k] más correlacionados (≈ linaje compartido)
  converged, n_items, threshold,
  confidence_avg,                      // media de confianza ajustada por caso
  per_case_confidence: [0..1]          // opcional, para drill-down
}
```

Nuevas métricas Prometheus: `gratiamesh_eval_panel_redundancy_total`, `gratiamesh_eval_panel_confidence_avg`.

### 4.8 UI (Astro, sección Operate → Evaluation)

- **Suite edit**: bloque "LLM judges panel" — añadir/quitar filas juez (LLM + prompt), selector de `mode` (`class_dep_isng`/`class_indep_isng`/`weighted`/`majority`) y `score_min`.
- **Run detail**: tarjeta "Panel" con K, `effective_judges`, `redundancy_ratio`, heatmap de correlación par a par, desglose por caso de votos + confianza ajustada.
- **Warning UX**: si `redundancy_ratio` alto → banner "el panel es redundante; añade jueces de familias distintas" (aplica recomendación práctica del paper: *medir la diversidad del panel*).
- Confirmaciones: `window.gmConfirm` (regla repo).

### 4.9 CLI y API

| Ruta | Descripción |
|------|-------------|
| `POST /api/v1/eval/runs/{id}/compare` | Ya existe; incluir `panel` en summary/comparison |
| `GET /api/v1/eval/runs/{id}/panel` | **NUEVO** — fit + votos + correlaciones (drill-down) |
| CLI: `gratiamesh eval runs panel <run_id>` | **NUEVO** — imprimir redundancia + top pares correlacionados |

---

## 5. Fases de implementación

Matriz según convención repo (`AGENTS.md` §14 — sin estimaciones temporales):

| Fase | Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|------|-------------|------|--------|------------|--------------|
| **0** | Migración Goose: `eval_panel_fits`, columnas `panel_aggregator`, `panel_votes` + índices | M | ~150 SQL | bajo | `migrations/` | `make test-db` + goose up |
| **1** | `panel.go`: modelo `JudgeSpec` para `llm_panel`, validación en `NormalizeSuite`, catálogo (`judge_catalog.go`) | M | ~250 | medio | `internal/eval/` | unit tests suite |
| **1** | `panel_ising.go`: binarización, `FitIsingPanel` (EM + pseudo-likelihood), `IsingDecision`, fallback weighted | L | ~600 | medio | `internal/eval/` | unit + golden synthetic (panel correlacionado → mejora vs majority) |
| **2** | Runner: resolver panel, `ScorePanelCase` paralelo, 2ª pasada de decisión, persistir `panel_votes` + fit | L | ~400 | alto | `evalrunner/`, `internal/jobs/` | smoke k3s suite llm_panel |
| **2** | Summary/comparison + métricas Prometheus | M | ~200 | medio | `evalrunner/run.go`, `compare.go`, `metrics/` | smoke LLM compare |
| **3** | UI Operate: edit suite (panel), run detail (redundancy + heatmap correlación), banner warning | L | ~600 | medio | `eval-*.astro`, `public/lib/admin/` | E2E `operate-eval.spec.ts` ampliado |
| **3** | API `/eval/runs/{id}/panel` + CLI `eval runs panel` | M | ~200 | bajo | handlers + `gratiamesh-cli/` | `make test-cli` + curl |

**Dependencia clave:** Fase 3 (dashboard) puede empezar en paralelo con Fase 2 (runner) porque consume JSONB ya persistido; pero la **medida** de mejora (Fase "4", no contada) requiere golden con `expected_answer` real.

---

## 6. Validación y métrica de éxito

### 6.1 Synthetic (unit, sin LLM)

Fixture numpy/Go con votos generados desde un Ising conocido (`W` con cluster de linaje) y etiquetas latentes simuladas → el fit debe recuperar `W` (o al menos la regla) y **mejorar precisión vs weighted majority** en el mismo espíritu de la Tabla 1 del paper (esperable +5–12 pp en el fixture).

### 6.2 E2E (con LLM real)

Dataset demo (`fixtures/golden/`) con `expected_answer` como **oráculo de medida**: correr la misma suite con `majority` vs `class_dep_isng`, midiendo accuracy contra el oráculo. Criterio de aceptación: `class_dep_isng` **≥** `majority` en accuracy (no requiere "mejora significativa" en <500 filas, solo no-regresión y correcta estimación de redundancia).

### 6.3 Reporte práctico

- `eval_panel_fits.reduncancy_ratio` alto → el panel no aporta tantas evidencias como jueces tiene.
- Confianza por caso = calibración del log-odds → en UI se puede marcar casos "baja confianza" para revisión humana (recomendación práctica 3 del artículo).

---

## 7. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| Coste K× en jueces LLM | Budgets existentes (`max_cost_usd`/`max_tokens`); panel opcional por suite; `concurrency` por caso; default K=3 |
| EM no converge con pocos ítems | Requisito `require_min_items` (default 80); fallback weighted vote con fiabilidad empírica |
| Overfit del término cuadrático (`b_jk`) | Clase-dependiente solo "sugerida" con `n ≥ 4·K²`; si no, usar clase-independiente; regularizar (ridge en pseudo-likelihood) |
| Romper compatibilidad de `JudgeSpec`/`judge_scores` | `llm_panel` es una kind **nueva**; el `judge_scores` JSONB existente se conserva y `panel_votes` es columna adicional |
| Correlaciones espurias (K pequeño, jueces casi idénticos) | Reportar `redundancy_ratio` y `mean_corr` como señal, no como gate |
| Baseline/comparison "engañoso" si cambia la métrica | Sólo comparar runs del **mismo** `panel_aggregator.mode` (regla análoga a "mismo dataset version" actual) |

---

## 8. Backlog diferido (fuera de alcance)

| Ítem | Notas |
|------|-------|
| Potts multiclase (jueces con labels >2) | Paper menciona Potts; aquí binario es suficiente para pass/fail |
| Aprendizaje continuo del fit entre runs (drift de correlaciones) | Alimenta `PLAN_ARS_PRODUCT` Fase 4 (continuous/drift); requiere eval continuo |
| `llm_panel` con **rubrics distintos por juez** (no solo prompt system_prompt) | El paper usa mismo prompt/task; distintos prompts por juez es extensión natural vía `JudgeSpec.Config` |
| Validación humana del fit (etiquetas reales for review) | Solo para *medir* (golden), no para entrenar |

---

## 9. Referencias

- Paper: [Dependence-aware label aggregation for LLM-as-a-judge via Ising models (arXiv:2601.22336)](https://arxiv.org/html/2601.22336v1)
- Blog Amazon Science: [When LLM judges agree, should we believe them?](https://www.amazon.science/blog/when-llm-judges-agree-should-we-believe-them)
- ICML 2026 poster: [Dependence-Aware Label Aggregation for LLM-as-a-Judge via Ising Models](https://icml.cc/virtual/2026/poster/63637)
- Eval Suite actual: [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · código `gratia-backend/internal/eval/`, `gratia-backend/internal/evalrunner/`