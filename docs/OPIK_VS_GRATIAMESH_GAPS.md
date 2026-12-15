# Opik vs GratiaMesh — docs format + evaluation gaps

> Competitive / enrichment scan of [comet-ml/opik](https://github.com/comet-ml/opik) (Apache-2.0, Comet) against GratiaMesh.
> Focus: **README/docs packaging** first, then **evaluation capabilities and results UX**, with a prioritized list of gaps worth bringing into Gratia.
>
> Analysis date: **2026-12-15**. Sources: Opik README + Fern docs nav + Python metrics SDK + Agent Optimizer README; Gratia `README.md`, `docs/PRODUCT_MAP.md`, `STATUS.md`, `internal/eval/*`, Operate → Eval UI, CLI `eval`.

**Not a recommendation to become Opik.** Opik is an **LLM observability + evaluation platform**. GratiaMesh is a **governed context platform** (agents + knowledge + ops) that already ships an **offline eval MVP**. The goal is to steal packaging patterns and close eval/result gaps that strengthen Gratia’s “prove before you ship” story — without importing a second product identity.

---

## 0. Resumen ejecutivo / veredicto

### Veredicto (una frase)

**Gratia no necesita “ser Opik”: ya tiene el loop de eval offline que Opik vende; lo que falta es profundidad de jueces/resultados, calidad online, y sobre todo contar y empaquetar esa capacidad al nivel de un README/docs de producto maduro.**

### Qué está bien (no reinventar)

| Activo Gratia | Por qué importa frente a Opik |
|---------------|-------------------------------|
| Datasets versionados → suites → runs async | Misma columna vertebral que Experiments/Test Suites |
| Soft gate + hard gate en mutate de agente | Release control más “platform” que muchos eval-only tools |
| `promptimprove` ligado a eval | Loop improve→re-eval sin portar GEPA/HRPO |
| CLI `gratiamesh eval …` + PDF + schedules | Superficie operador ya usable |
| Posicionamiento *governed context* + ARS/FinOps/RAG | Diferenciación real; Opik no compite ahí |

### Dónde Opik gana (gaps reales)

| Área | Gap | Impacto si no se cierra |
|------|-----|-------------------------|
| **Storytelling docs/README** | Eval enterrado; sin FAQ/compare; plan eval público roto/ausente | Adopter no “ve” prove-before-ship aunque exista |
| **Catálogo de jueces** | Solo exact/contains/similarity + 3 LLM genéricos | RAG quality se improvisa con `llm_custom`; fricción y baja adopción |
| **Resultados / compare** | Compare ≈ “vs last success”; sin leaderboard N runs ni promote failure→dataset | Menos iteración y menos golden-set hygiene |
| **Anotación humana** | No hay cola mínima de labels vs judge | No se calibra el LLM-as-judge (confianza débil) |
| **Online eval** | No hay score muestreado sobre traces de prod con el mismo rubric | Offline y prod divergen; Opik lo vende como “one judge, two harnesses” |
| **Tracing como producto** | Runs internos + OTel opt-in | OK para plataforma; **no** perseguir SDK `@track` ni galería de frameworks |

### Prioridad recomendada (sin implementar aún)

1. **P0 docs** — `EVALUATION.md` + README (Evaluate / FAQ / compare corto) + arreglar links rotos → máximo ROI, riesgo mínimo.  
2. **P1 jueces RAG nombrados + compare N + promote-to-dataset (+ score humano thin)** → cierra el “me gusta su propuesta de eval”.  
3. **P2 online eval muestreado** — solo si ops/clientes piden drift en prod.  
4. **No hacer** — clonar Opik Optimizer, Fern obligatorio, i18n README, BLEU/BERTScore battery, identidad “open LangSmith”.

### Riesgo de no actuar

- Producto **técnicamente más capaz** de lo que el README transmite → pérdida de adopción y de narrativa “prove with your data”.  
- Suites que no miden hallucination/context fidelity con presets → eval ceremonial, no de calidad RAG.  
- Sin online loop → el hard/soft gate protege el *save*, no la *producción*.

### Riesgo de actuar mal

- Perseguir tracing SDK / 50 integraciones → diluye Gratia y duplica Langfuse/Opik.  
- Portar métricas Python enteras → deuda y superficie sin encaje en el worker Go.  
- Online eval sin retención/PII claros sobre chunks → incidente de datos.

### Decisión de producto sugerida

| Pregunta | Respuesta analítica |
|----------|---------------------|
| ¿Copiar el producto Opik? | **No.** |
| ¿Copiar su forma de explicar y su profundidad de eval/results? | **Sí, selectivo.** |
| ¿Opik como complemento? | **Sí** — export OTel / coexistencia; Gratia = runtime gobernado, Opik = lab de observability si el cliente ya lo usa. |
| ¿Próximo movimiento cuando se autorice build? | Solo **P0 docs**, luego P1 judges/results; P2 online con checklist de feature-surface. |

---

## 1. Executive take (matrix)

| Lens | Opik | GratiaMesh today | Steal? |
|------|------|------------------|--------|
| Product one-liner | Observability + eval + prompt/agent optimization | Governed context (RAG/agents/ops) with eval as a module | Keep Gratia positioning; borrow **eval language** |
| README | Hero + TOC jump links + comparison table + FAQ + 1-command start + code in 30s | Solid Compose quickstart + audience table; less “wow eval” surface | **Yes — packaging** |
| Docs IA | Fern site: Getting Started / Observability / Development / Evaluation / Production / Integrations / Self-host / Reference + `llms-full.txt` | Markdown index tables; deep but fragmented; eval plan doc missing from public tree | **Yes — IA + eval hub page** |
| Offline eval | Datasets + Experiments + Test Suites (assertions) + huge metric catalog | Datasets (versioned) + Suites + Runs + soft/hard gate + prompt-improve + gap heuristics | **Partial — enrich judges + results UX** |
| Online eval | Rules on live traces/threads/spans + sampling | Soft/hard gate on agent mutate; alerts A-EVAL; no continuous score-on-prod-trace loop | **Yes — high value, scoped** |
| Results | Experiment leaderboards, side-by-side, annotation queues, TPR/TNR vs humans | Run summary + compare vs last success + PDF report + Operate UI | **Yes — compare/leaderboard + human labels** |
| Tracing | First-class trees (SDK `@track`, OTel, many integrations) | `agent_run_traces` + Operate Runs; OTel export opt-in to Langfuse/LangSmith | **Integrate, don’t rebuild** |
| Optimizer | Dedicated `opik-optimizer` SDK (MetaPrompt, GEPA, HRPO, …) | `promptimprove` (research → eval cycles, strategies) | **Incremental — keep Gratia’s loop, don’t port GEPA** |

**Bottom line:** Gratia already has the **spine** Opik markets (dataset → suite → run → gate → improve). Opik wins on **metric catalog depth**, **online evaluation**, **human annotation loop**, **experiment comparison UX**, and **README/docs storytelling**. Those are the enrichment targets.

---

## 2. Docs / README format — what to bring

### 2.1 What Opik does well (structure)

1. **Centered brand + one-sentence product** above the fold, then badges, then a **thin link strip** (Website · Slack · Docs · Changelog).
2. **In-page TOC** with emoji anchors (`What is` → `Quick Start` → `Compare` → `FAQ` → install → SDK → metrics → evaluate).
3. **Screenshot / GIF as proof**, not architecture-first.
4. **“What is” as capability bullets** mapped to lifecycle (dev tracing → eval → optimize → production monitoring).
5. **Competitive comparison table** (OSS license, self-host, free tier, tracing, LLM-as-judge, prompt mgmt) — positions without apologizing.
6. **FAQ** answering the three buyer questions: OSS? Self-host? Framework lock-in?
7. **Quick start that produces a result in <1 minute** (`pip install` + `@track` decorator) *before* server install options.
8. **i18n README mirrors** (`readme_ES.md`, …) — optional for Gratia.
9. **Agent-facing docs affordances:** `llms-full.txt` / “Copy to LLM”, MCP install badges, cookbook notebooks.
10. **Docs site IA by job**, not by repo folder: Observability · Development · Evaluation · Production · Integrations · Self-host · Reference.

### 2.2 Gratia README today (strengths to keep)

- Clear **who / what / Compose in minutes** path.
- Honest **“not another ChatGPT clone”** positioning.
- Documentation map table (task → doc).
- Architecture as *guarantee of self-host*, not as hero.

### 2.3 Concrete packaging gaps (docs only)

| Gap | Why it matters | Proposed Gratia change | Complexity |
|-----|----------------|------------------------|------------|
| **Eval is buried** | Opik sells eval in the first screen; Gratia mentions it in “What you can do” #4 but never shows a judge/result snippet | Add a short **Evaluate** subsection with 5–10 lines of CLI or JSON suite + link to Operate → Eval | `S` / ~40 LOC README |
| **No comparison table** | Buyers compare Langfuse / Phoenix / Opik / Dify; Gratia only has long Dify analysis | Add a **compact** “How Gratia compares” table (self-host, governed RAG, eval-in-product, FinOps) — 6 rows max | `S` / ~30 LOC |
| **No FAQ block** | Opik FAQ converts OSS skeptics | 4–5 Qs: OSS? feature gates? Compose vs k3s? eval without cloud? data stays in PG? | `S` |
| **Missing public eval hub** | `STATUS.md` points at `docs/PLAN_AGENT_EVALUATION.md` but that file is **not in the public tree** | Publish `docs/EVALUATION.md` (user guide: datasets → suites → runs → gates → prompt-improve → CLI) + restore or rewrite the plan under `docs/` or `docs/private/` with a public stub | `M` / ~200–400 LOC docs |
| **Docs index not job-oriented for eval** | `docs/README.md` has Start / Operate / Develop / Architecture — no Evaluation row | Add **Evaluate & quality** section linking EVALUATION, FLOWS eval diagram, CLI eval, ARS methodology | `S` |
| **No `llms.txt` / agent copy** | Opik optimizes for Cursor/Claude reading docs | Optional `docs/llms.txt` or root `llms.txt` summarizing product + eval API (ponytail: one generated file from PRODUCT_MAP + EVALUATION) | `S` |
| **Flow diagram exists but underlinked** | `docs/flows/evals.d2` + `FLOWS.md` | Surface in README “Evaluate” and PRODUCT_MAP optional module blurb | `S` |
| **Cookbook / Colab** | Opik’s “try metric in 3 lines” | One markdown cookbook under `docs/` or `examples/` — golden suite JSONL + `gratiamesh eval suites run` | `M` |
| **i18n README** | Nice-to-have | Defer; Spanish communication already elsewhere | Skip (YAGNI) |

**Ponytail recommendation:** do **EVALUATION.md + README Evaluate snippet + docs/README section + FAQ/compare** before any Fern/Docusaurus migration. A second static docs site is not required to close the packaging gap.

---

## 3. Functional model — how Opik eval works (and what “results” mean)

### 3.1 Opik concepts

```
Traces / Threads / Spans  ←── SDK @track, integrations, OTel
        │
        ├── Online evaluation rules (sample + filter + LLM/code judge)
        │         → feedback scores on live items
        │
Datasets ──► Experiments (task fn + metrics) ──► numeric scores / leaderboard
        │
Test Suites ──► assertion items (NL) + execution policy ──► pass/fail rates
        │
Annotation queues ──► human labels ──► calibrate judges (TPR/TNR)
        │
Agent Optimizer ──► iterate prompts/tools against metrics ──► promote
```

**Two offline modes** ([Evaluation Concepts](https://www.comet.com/docs/opik/evaluation/concepts)):

| Mode | Output | Best for |
|------|--------|----------|
| **Test Suites** | Pass/fail per NL assertion | Behavioral regression |
| **Datasets & Metrics** | Numeric scores per metric | Benchmarking, RAG quality, leaderboards |

**Online evaluation:** same judge templates (Hallucination, Answer relevance, Tool correctness, Conversational coherence, …) run on **production** traces with sampling — “one judge, two harnesses.”

**Results UX Opik emphasizes:**

- Per-experiment tables with metric columns
- Side-by-side experiment compare
- Score distributions over time (prod dashboards)
- Human annotation to validate LLM judges
- Optimization runs with trial history

**Metric catalog (Python SDK)** — illustrative, not exhaustive:

- **Heuristics:** Equals, Contains, Regex, BLEU/ROUGE/METEOR/GLEU/ChrF, Levenshtein, BERTScore, IsJson, Sentiment, Readability, PromptInjection, …
- **LLM judges:** Hallucination, Moderation, AnswerRelevance, ContextPrecision/Recall, GEval (+ presets), Usefulness, TrajectoryAccuracy, StructuredOutputCompliance, bias/compliance presets, conversation metrics (coherence, frustration, degeneration, knowledge retention, …)
- **Wrappers:** RagasMetricWrapper, AggregatedMetric, LLMJuriesJudge

### 3.2 Gratia concepts (current)

```
eval_datasets (+ versions, rows JSONB, import CSV/JSONL)
        │
eval_suites (target agent|llm, judges[], budgets, thresholds, schedule)
        │
KindEvalRun (worker) ──► cases in parallel ──► judge scores ──► summary + compare
        │
soft_gate / hard_gate (agent mutate) · A-EVAL alerts · PDF report · CLI
        │
promptimprove (researcher strategies → candidate prompt → re-eval → accept)
        │
gap_analysis (heuristic missing categories → suggested cases)
```

**Built-in judges** (`internal/eval/judge_catalog.go`):

| Kind | Type |
|------|------|
| `exact` / `contains` / `similarity` | Deterministic |
| `llm_relevance` / `llm_adherence` / `llm_custom` | LLM 1–5 JSON rubric |

**Already ahead of “MVP note” in STATUS (keep visible in docs):** CLI `gratiamesh eval …`, hard gate, prompt-improve accept, gap suggestions, run PDF, suite schedules, judge catalog API.

**RAG harness** (separate from agent suites): `retrieval/eval_harness.go` + Precision@k helpers — not yet a first-class Operate “RAG experiment” product.

**Traces:** Operate → Runs / Try strip; not a general multi-app tracing product. OTel → Langfuse/LangSmith opt-in.

### 3.3 Side-by-side capability matrix

| Capability | Opik | Gratia | Gap severity |
|------------|------|--------|--------------|
| Versioned datasets + import | Yes | Yes | — |
| Suite / experiment runner | Yes | Yes (async jobs) | — |
| Soft / hard release gate | Soft via CI + online rules | Soft + hard on agent update | Gratia strong |
| Prompt auto-improve loop | Optimizer SDK (many algos) | `promptimprove` strategies | Medium (depth) |
| Heuristic metrics breadth | Very wide | 3 (+ similarity Dice) | **High** |
| Named RAG judges (hallucination, ctx precision/recall) | First-class | DIY via `llm_custom` | **High** |
| Conversation / thread metrics | Yes | No | Medium |
| Tool / trajectory judges | Yes | No (tool invocations audited separately) | Medium |
| Online eval on prod traffic | Yes (rules + sampling) | No continuous scoring | **High** |
| Human annotation queue | Yes | No (feedback endpoints exist elsewhere) | **High** for trust |
| Experiment leaderboard / multi-run compare | Strong | Compare vs last success | Medium |
| CI pytest / commit gate | Documented | E2E Playwright + CLI; no pytest plugin story | Medium |
| SDK `@track` for external apps | Core product | Out of scope (platform, not SDK) | **N/A — don’t chase** |
| Framework integrations gallery | Huge | N/A | **N/A** |
| Agent Reliability Score style governance | — | ARS docs + productization plan | Gratia differentiator — keep |

---

## 4. Gaps worth bringing into Gratia (prioritized)

Priorities use repo dimensions: **Complexity** · **~LOC** · **risk** · **surface**. Time estimates intentionally omitted.

### P0 — Docs & storytelling (ship first)

1. **`docs/EVALUATION.md` user guide**  
   Datasets → publish version → suite judges/thresholds → run → compare → soft/hard gate → prompt-improve → CLI/gm_* → link `flows/evals`.  
   Complexity `M` / ~300 LOC docs / risk low / `docs/` + `docs/README.md` + README snippet.

2. **README: Evaluate + FAQ + thin compare table**  
   Complexity `S` / ~80 LOC / risk low / `README.md`.

3. **Reconcile STATUS / PRODUCT_MAP with reality**  
   Post-MVP bullets (CLI, hard gate, prompt-improve, gap analysis) are under-sold; `PLAN_AGENT_EVALUATION.md` link is broken publicly.  
   Complexity `S` / docs only.

### P1 — Eval results & judges (product enrichment)

4. **Named RAG / quality judges as catalog presets**  
   Ship first-class kinds (or preset `llm_custom` templates) for:  
   - `hallucination` (faithfulness vs retrieved context)  
   - `answer_relevance`  
   - `context_precision` / `context_recall` (needs retrieved snippets on the case or from run trace)  
   Wire case schema fields `context` / `retrieved_chunks` when target is agent with RAG.  
   Complexity `M`–`L` / ~300–600 LOC / risk medium / `internal/eval`, worker, UI suite editor, i18n.  
   *Ponytail:* start with **prompt presets + context field**, not a Python metrics port.

5. **Multi-run compare / leaderboard**  
   Compare N completed runs (not only “vs last success”): table of pass_rate, judge avgs, cost, latency; optional pin baseline.  
   Complexity `M` / ~250 LOC / risk low / handlers + Operate eval UI.

6. **Promote failed / low-score cases → dataset**  
   From run results or Operate → Runs: “add to dataset version as draft row” (Opik’s online→golden loop, offline-first).  
   Complexity `M` / ~200 LOC / risk low / eval + runs UI.

7. **Human score on eval case / run**  
   Minimal annotation: thumbs or 1–5 + note on a result row; store beside `judge_scores`; show disagreement rate vs LLM judge.  
   Complexity `M` / ~250 LOC + migration / risk low–medium.  
   *Defer full “annotation queue” product.*

### P2 — Online quality (align with production)

8. **Online eval rules (sampled)**  
   Reuse suite judge specs against a sample of `agent_run_traces` / chat completions (filter by agent_id, sampling %). Persist feedback scores; feed A-EVAL / metrics. Same rubric as offline (“one judge, two harnesses”).  
   Complexity `L` / ~800+ LOC / risk medium–high / jobs + settings + Operate UI + Prom counters.  
   *Requires feature-surface checklist (audit, metrics, Grafana, gm_*, CLI).*  

9. **CI escape-hatch doc + exit codes**  
   Document `gratiamesh eval suites run --wait` failing nonzero on threshold breach for GitHub Actions; optional `make eval-ci SUITE=…`.  
   Complexity `S`–`M` / docs + tiny CLI/make / risk low.

### P3 — Nice later / explicit non-goals

| Item | Verdict |
|------|---------|
| Port Opik Agent Optimizer algorithms (GEPA/HRPO/…) | **No** — extend `promptimprove`; link external optimizers via API if needed |
| Become a general tracing SaaS / `@track` SDK | **No** — deepen `agent_run_traces` + keep OTel export to Opik/Langfuse |
| BLEU/ROUGE/BERTScore battery | Only if education/RAG ranking customers ask; else `llm_*` + exact/contains enough |
| Conversation-thread metrics | After online eval exists |
| Fern/Docusaurus docs portal | Only if README+EVALUATION.md still feel insufficient |
| i18n README set | Skip |

---

## 5. Suggested sequencing (lazy path)

```
P0 docs hub + README
    → P1 named judge presets + context on cases
        → P1 multi-run compare + promote-to-dataset
            → P1 human score (thin)
                → P2 sampled online eval (if ops demand)
```

Each step should leave **one runnable check** (unit on judge preset, or E2E tab click, or CLI `--wait` exit code).

---

## 6. Positioning note (avoid identity drift)

| Do | Don’t |
|----|-------|
| Market Gratia as **governed agents you can prove on your data** | Market Gratia as “open-source LangSmith/Opik” |
| Reuse Opik’s **eval vocabulary** (experiment, judge, online rule, golden set) where it fits | Copy Opik’s integration gallery or Optimizer brand |
| Keep ARS / FinOps / knowledge governance as differentiators | Spend cycles on framework `@track` decorators |

Opik remains a **valid complementary export target** via OTel — document “trace in Gratia, or export to Opik/Langfuse” rather than reimplementing their UI.

---

## 7. References

- Opik repo: https://github.com/comet-ml/opik  
- Opik evaluation concepts: https://www.comet.com/docs/opik/evaluation/concepts  
- Opik online evaluation: https://www.comet.com/docs/opik/production/online-evaluation/rules/  
- Opik metrics (Hallucination example): https://www.comet.com/docs/opik/evaluation/metrics/hallucination  
- Gratia: `README.md`, `docs/PRODUCT_MAP.md`, `STATUS.md` (Agent / model evaluation), `docs/FLOWS.md` (evals), `gratia-backend/internal/eval/`, `docs/CLI.md` § eval, `docs/AGENT_RELIABILITY_SCORE_METHODOLOGY.md`  
- Prior competitive doc style: [`DIFY_VS_GRATIAMESH_ANALYSIS.md`](DIFY_VS_GRATIAMESH_ANALYSIS.md)

---

## 8. Open questions for maintainer (only if prioritizing P1/P2)

1. Should online eval score **agent runs only**, or also raw `/v1/chat/completions` LLM traffic?  
2. For RAG judges, is **persisting retrieved chunk text** on eval cases / traces acceptable (PII/retention), or only IDs + re-retrieve at judge time?  
3. Is **hard gate default-off** still the right story once named hallucination judges exist?

*(Defaults if unanswered: agent runs only; re-retrieve at judge time; hard gate stays opt-in.)*
