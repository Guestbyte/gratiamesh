# Plan: decision tiers (Laya / System-1) — less LLM for typed gates

Status: **in progress** — catalog `type=decisions` + OpenRouter Decisions probe shipped; call-site wiring (`decision_llm_id`, `rag_mode`) still pending. Default model **TypeSafe Jev** (`typesafe/jev-1.14`). Self-hosted Laya deferred.

Complexity: **M** / ~400–800 LOC (type + gateway + settings + 1 call site + UI picker) / medium risk (new HTTP surface, not Bifrost) / `llmutil`, `llmgateway`, `appsettings`, `agents` / verification: probe + golden `rag_mode` queries.

Related: [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) (gap: “No intent classifier”), [`PLAN_DIRECT_LLM_UPSTREAM.md`](PLAN_DIRECT_LLM_UPSTREAM.md), [`TEST_VPS_OVH.md`](TEST_VPS_OVH.md), [`BENCHMARK_VPS_OVH.md`](BENCHMARK_VPS_OVH.md).

---

## 1. Goal

Use a **typed decision layer** (System-1: choice / score / noul) so Gratia does **not** spend a generative LLM call—or invent a workflow DAG—on questions whose answer is a fixed option set.

**Laya** ([Apache-2.0](https://huggingface.co/convaiinnovations/laya), ConvAI Innovations) is the reference implementation: encoder + decision head, one forward pass, calibrated probabilities, zero generated tokens. Same idea: OpenDecider / OpenSysOne. The **internal contract must not hard-code the vendor name**.

Chat, tool args, open NER, and user-facing prose stay on generative LLMs (tiers 2–3).

---

## 2. Decision tiers

Escalate only when confidence is low or the model abstains.

```
T3  Large LLM        chat, tools, reasoning, free-form prose
T2  Small generative OCR describe / JSON extract / open NER (e.g. Ollama 7–8B)
T1  System-1         choice · score · noul + abstain  (Laya / compatible)
T0  CPU pure         MIME route, parsers, ExtractiveSummary, keyword rag_mode, lexical eval
```

| Rule | Meaning |
|------|---------|
| Closed option set | Prefer **T0 or T1**. Never T2/T3 for enums. |
| Open text / tools | **T2/T3**. System-1 does not replace chat. |
| No workflow engine | One typed decision + escalate. Do not build a Laya DAG. |

---

## 3. Where it lands in Gratia

| Call site today | Question type | Example options | Replaces |
|-----------------|---------------|-----------------|----------|
| `rag_mode=auto` (`agents/rag_mode.go`) | `choice` | `pre_inject` / `tool_only` / `skip` | Keyword heuristic; avoids a Generate for “should I search?” |
| Supervisor: direct vs `call_agent_*` | `choice` | `direct` + each subagent tool | First Generate used only for routing |
| OCR path (vision vs classic) | `choice` / `noul` | `skip` / `tesseract` / `vision` | Bifrost vision on every sparse PDF/image |
| Materialize records | `choice` | `parser` / `llm_extract` / `skip` | LLM on already-tabular docs |
| DI propose depth | `choice` / `score` | `structural_only` / `llm_propose` | Propose LLM on clean structured docs |
| Context summarize | `noul` | extractive enough? | `ApplyHistoryLLM` when extractive is fine |
| Eval soft judges | `score` / `noul` | pass/fail or 1–5 | Optional `llm_*` judges |

**Out of scope for T1:** user replies, free tool arguments, open graph entity labels, embeddings.

---

## 4. Architecture (sidecar, not in-process)

Gratia api/worker stay **`CGO_ENABLED=0` + distroless**. Laya is Python/PyTorch → **optional sidecar**.

```
api / worker  ──HTTP──►  decision sidecar (:8000)
                              POST /v1/systemone   (Jev-compatible wire)
                              GET  /health
```

### Internal contract (Go)

```go
// DecisionClient = System-1. Escalate to LLM only on abstain / low conf.
type DecisionClient interface {
    Decide(ctx context.Context, state string, qs []Question) (Answers, error)
}
```

- Adapter talks HTTP to Laya (or OpenDecider / OpenSysOne).
- Missing sidecar / error → **T0 fallback** (current heuristics). Never fail closed on chat.
- Env sketch: `GRATIA_DECISION_URL`, `GRATIA_DECISION_API_KEY` (optional). Empty URL = T0 only.

Mirror the existing `textgraphsvc.LLMClient` pattern: interface at the consumer, HTTP adapter at the edge.

### Compose profile (when implemented)

Suggested: `--profile decision` service `laya` / `decision`:

- Image: upstream Laya Docker (`laya-serve`) or thin wrapper.
- Bind **`127.0.0.1:8000`** only (or Compose network hostname `decision:8000`).
- Set `LAYA_API_KEY` before any non-loopback bind.
- Volume for HF cache; CPU wheels (`TORCH_INDEX=cpu`) to avoid CUDA bloat on VPS.
- Prefer **one** checkpoint: `LAYA_MODEL=multilingual` (ES/EN) or `typed-decisions`; `max_loaded=1` / no full Router preload on small hosts.
- `OMP_NUM_THREADS` ≤ physical cores (VPS ~4).

Upstream refs:

- Docker: <https://nandhakishorm.github.io/laya/docker/>
- Requirements: ~3 GiB free RAM per checkpoint on CPU; **8 GiB** recommended for default Router; **16 GiB** if preloading all three.
- CPU latency (upstream): ~193–580 ms/question on 4-core server; GPU ~tens of ms.

---

## 5. VPS investigation (maintainer OVH test host)

Public inventory ([`BENCHMARK_VPS_OVH.md`](BENCHMARK_VPS_OVH.md)):

| Item | Value |
|------|--------|
| Host | OVH test VPS (~**4 vCPU**, ~**4 GiB** RAM visible to Docker) |
| Stack | Compose (`deploy/compose`), api+worker, Postgres, Bifrost, SeaweedFS, Caddy, optional Tika/memory |
| Caps | api/worker uncapped; Bifrost/Tika/etc. already reserve hundreds of MiB |

### Can we run Laya **on that VPS now**?

| Scenario | Feasible? | Notes |
|----------|-----------|--------|
| Laya **alongside** full Gratia stack on **4 GiB** | **No (practical)** | One checkpoint alone wants ~1.3–1.7 GiB weights + PyTorch overhead (~3 GiB free). Stack already fills most of 4 GiB. OOM risk under load. |
| Laya alone / stack stopped for a spike | **Fragile** | Possible for a one-shot `docker compose run`, not for always-on serve. |
| Upgrade VPS to **≥ 8 GiB** (better **16 GiB** if preload) | **Yes** | Comfortable CPU serve with `LAYA_MODEL=multilingual`, `LAYA_PRELOAD=1` for that one model. |
| Sidecar on a **second host** / Cloud Agent | **Yes** | Point `GRATIA_DECISION_URL` at private URL; keep VPS at 4 GiB for api only. |
| GPU on current OVH VPS | **N/A** | Inventory is CPU-only; CUDA path needs NVIDIA host + toolkit. |

**Verdict:** do **not** co-locate `laya-serve` Docker with the full stack on the current ~4 GiB host. Memory is the blocker (weights + PyTorch), not CPU cores alone.

### OpenRouter Decisions + Jev (chosen) — no local RAM on 4 GiB

- Endpoint: `POST https://openrouter.ai/api/alpha/decisions`
- **Default model:** `typesafe/jev-1.14` (`~typesafe/jev-latest` alias OK)
- Primitives: `choice` / `score` / `noul` (+ `box` if needed later)
- Auth: same OpenRouter provider key already on VPS for chat/embed
- Docs: <https://openrouter.ai/docs/guides/features/decisions>

This is **not** chat+JSON. Bifrost is out of the path. Catalog wiring: §6.

| Approach | Local RAM | Use when |
|----------|-----------|----------|
| **OpenRouter + Jev** | **0** | **Default (VPS now)** |
| Chat “pick A/B” | 0 | **Avoid** |
| `laya-serve` Docker | ≥3 GiB free | Later / offline |
| Other Decisions models (Decider free, Clef flash, d1.2) | 0 | Cost/latency experiments; swap `model_name` on the same type=decisions row |

`DecisionClient` resolve order:

1. `app_settings.decision_llm_id` → OpenRouter Decisions with that row’s model
2. Optional later: `GRATIA_DECISION_URL` self-hosted `/v1/systemone`
3. Else T0 heuristics

### How to deploy self-hosted Laya when RAM allows

**Option A — Upstream Compose (smoke):**

```bash
# From a Laya checkout or published compose; need ≥8 GiB + ~10 GiB disk
docker compose -f compose.yaml -f compose.http.yaml up --build -d laya-serve
curl -s localhost:8000/health
curl -s localhost:8000/v1/systemone -H 'content-type: application/json' \
  --data @examples/docker/request.json
```

**Option B — Gratia Compose profile (target):**

```bash
# After profile lands in deploy/compose
docker compose --profile memory --profile public --profile decision up -d
# api/worker: GRATIA_DECISION_URL=http://decision:8000
```

**Option C — pip on host (not preferred):**

```bash
pip install torch --index-url https://download.pytorch.org/whl/cpu
pip install "laya[serve]"
LAYA_DEVICE=cpu LAYA_MODEL=multilingual LAYA_PRELOAD=1 LAYA_API_KEY=… laya-serve
```

Prefer Docker so the distroless api image stays untouched.

**Security:** API key + loopback or private Docker network; TLS only if exposed beyond the host. Continuous learning (`vegaml-learn`) is **commercial** — not part of OSS default.

**Calibration:** upstream checkpoints can ship over-confident; fit temperature / abstain thresholds on **our** golden labels before hard gates in production.

---

## 6. Jev on VPS — same shape as LLM / embed (what to adjust)

Operator mental model today:

| Role | Catalog row | Points to | Transport |
|------|-------------|-----------|-----------|
| Chat | `gratia.llms` type `llm` | agent / playground | Bifrost or OpenRouter **direct** `/v1/chat/completions` |
| Embed | `gratia.llms` type `embeddings` | `knowledge.embedding_llm_id` / settings | `/v1/embeddings` |
| OCR vision | chat LLM UUID | `app_settings.extraction_ocr_llm_id` | multimodal chat |
| Graph NER | chat LLM UUID | `app_settings.entity_extraction_llm_id` | chat JSON |

**Target for decisions (Jev):**

| Role | Catalog row | Points to | Transport |
|------|-------------|-----------|-----------|
| Decision | `gratia.llms` type **`decisions`** | `app_settings.decision_llm_id` | OpenRouter **`POST /api/alpha/decisions`** (not chat) |

### Adjustments required (yes — not a zero-diff)

1. **`llmutil` type**  
   Extend `NormalizeType` / `TypeFromExtra` with `decisions` (alias `decision`, `system1`). Today only `llm` | `embeddings`. Chat pickers must **exclude** decision rows; decision picker only shows them.

2. **Provider / upstream**  
   Reuse the existing **OpenRouter** provider row and its `api_key_enc` (same key as chat/embed).  
   Decision calls must use **`upstream=direct`** (or a dedicated Decisions client that always hits `https://openrouter.ai/api/alpha/decisions`). **Bifrost does not speak Decisions** — do not route Jev through Bifrost chat. If the OpenRouter provider is `bifrost` for chat models, either:
   - keep that provider as-is and resolve the key via `ResolveLLMAPIKey` while forcing the Decisions HTTP client to OpenRouter base, or  
   - add a second provider row `openrouter-direct` (already a supported pattern in [`PLAN_DIRECT_LLM_UPSTREAM.md`](PLAN_DIRECT_LLM_UPSTREAM.md)).

3. **Catalog row on VPS**  
   Create enabled LLM e.g. name `jev-decisions`, provider `openrouter`, `model_name=typesafe/jev-1.14`, `extra.gm.type=decisions`.  
   UI: Models → add like an embedding model, but type = decisions. Probe button must call Decisions (tiny `choice`/`noul`), not `/v1/chat/completions`.

4. **App setting**  
   Goose: `app_settings.decision_llm_id UUID NULL REFERENCES gratia.llms(id)`.  
   Settings → Extraction/Agents (or new “Decisions” subsection): dropdown like `entity_extraction_llm_id`.  
   Empty → T0 heuristics only (safe default).

5. **Gateway**  
   New `llmgateway` (or `decision/`) client: `Decide(ctx, modelID, state, questions) → answers`.  
   Auth: Bearer from provider key.  
   Endpoint: `{openrouter_base}/api/alpha/decisions` (note: **not** under `/api/v1`).  
   Usage: log `usage.cost` / input tokens into `usage_log` with metadata `kind=decision` (FinOps parity with chat/embed).

6. **Probe / test connection**  
   `ProbeLLM(..., decisions=true)`: one `noul` or 2-option `choice` on a fixed state. Map 401/402/404 like other probes.

7. **Compose / VPS env**  
   **No new container.** No RAM bump. Ensure `OPENROUTER_API_KEY` (or provider key in DB) is present on the VPS — already required for chat.  
   Optional env escape: `GRATIA_DECISION_MODEL=typesafe/jev-1.14` only if we want a bootstrap before UI; prefer DB row + `decision_llm_id`.

8. **Not needed**  
   Bifrost model sync for Jev, reindex, embedding dim, Tika, Laya Docker profile (still optional later).

### Wire sketch

```
Settings.decision_llm_id ──► gratia.llms (type=decisions, openrouter/typesafe/jev-1.14)
                                    │
                                    ▼
                         ResolveLLMAPIKey(provider)
                                    │
                                    ▼
                    POST openrouter.ai/api/alpha/decisions
                    { model, state, questions }
                                    │
                                    ▼
                         DecisionClient → rag_mode / gates
                         (fail → T0 heuristic)
```

---

## 7. Proposed plan (Jev-first)

| Phase | Scope | Done when |
|-------|--------|-----------|
| **0 · Docs** | This plan (Jev default) | Merged |
| **1 · Spike ops** | From maintainer machine/VPS: `curl` OpenRouter Decisions with `typesafe/jev-1.14` + rag_mode-shaped `choice`; confirm key + latency | Log ms + sample JSON |
| **2 · Type + gateway** | `llmutil` `decisions`; Decisions probe (OpenRouter `/api/alpha/decisions`) | ✅ `v0.21.0` |
| **3a · Catalog UI** | Models type `decisions` + KPI/filter; create/probe like embed | ✅ `v0.21.0` |
| **3b · Settings** | Migration `decision_llm_id`; admin picker | Pending |
| **4 · First call site** | `rag_mode=auto` uses DecisionClient when `decision_llm_id` set; else keywords | Golden queries; no chat regression |
| **5 · Metrics / surface** | Prometheus `gratia_decision_*`; optional dashboard card; docs PRODUCT_MAP | Feature-surface checklist |
| **6 · Next gates** | OCR path gate, materialize parser-vs-LLM | Token drop measurable |
| **Defer** | Supervisor routing; self-hosted Laya Compose profile | After 4–6 prove value |

Ponytail stop line: ship **phases 2–4** before more gates. Self-host Laya only if OpenRouter cost/latency or offline becomes a problem.

### VPS checklist (ops, no code)

1. OpenRouter provider exists with valid key (chat already works).
2. After phase 3: add LLM `typesafe/jev-1.14`, type decisions, enable, probe.
3. Settings → set **Decision model** = that row.
4. Agents with `rag_mode=auto` pick up T1 without redeploying a sidecar.

---

## 8. Explicit non-goals

- Embedding Laya/PyTorch inside the Go binary.
- Routing Decisions through Bifrost chat/completions.
- Replacing Bifrost chat or agent ReAct with System-1.
- A general workflow / BPMN engine driven by Laya/Jev.
- Shipping continuous-learning commercial extras in OSS Compose.

---

## 9. Open questions (remaining)

1. ~~Remote vs self-host for spike~~ → **OpenRouter Jev.**
2. Single shared OpenRouter provider (bifrost chat + direct Decisions with same key) vs dedicated `openrouter-direct` row?
3. Settings UI: new “Decisions” card vs under Extraction next to entity/OCR LLM?

Default answers if unspecified: **(2)** reuse provider key + force Decisions URL; **(3)** under Extraction/Agents next to entity extraction LLM.
