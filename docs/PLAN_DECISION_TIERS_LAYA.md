# Plan: decision tiers (Laya / System-1) — less LLM for typed gates

Status: **proposal** (docs only). No code yet.

Complexity: spike **S–M** / ~300–500 LOC client+1 call site+Compose profile / medium risk (Python sidecar, RAM, calibration) / surface `agents`/`agentrun`, optional `deploy/compose` / verification: golden queries + latency vs Generate.

Related: [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) (gap: “No intent classifier”), [`TEST_VPS_OVH.md`](TEST_VPS_OVH.md), [`BENCHMARK_VPS_OVH.md`](BENCHMARK_VPS_OVH.md).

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

### OpenRouter Decisions API (no local RAM) — preferred spike on 4 GiB

OpenRouter exposes a real System-1 endpoint (not chat completion + JSON parse):

- `POST https://openrouter.ai/api/alpha/decisions`
- Same primitives: `choice` / `score` / `noul` (+ `box`)
- Models e.g. `typesafe/jev-1.14`, `cloudflare/clef-flash`, `inception/mercury-decide`, `liquid/d1.2`
- Auth: existing `OPENROUTER_API_KEY` (Gratia already uses OpenRouter on direct upstream)

Docs: <https://openrouter.ai/docs/guides/features/decisions>

This is **not** “simulate Laya with a chat model”. It is the same decision protocol hosted remotely. Laya OSS weights stay optional later (`laya-serve` or Laya Studio `api.laya.studio`).

| Approach | Local RAM | Latency | Cost | Use when |
|----------|-----------|---------|------|----------|
| OpenRouter Decisions | **0** on VPS | network RTT + model | pay per call | Spike + 4 GiB VPS |
| Chat LLM “pick an option” via Bifrost/OpenRouter | 0 | worse + parse risk | tokens | **Avoid** — recreates the problem |
| `laya-serve` Docker on host | ≥3 GiB free | ~200–600 ms CPU | infra | Self-host when RAM ≥8 GiB |
| Laya Studio cloud | 0 | network | Laya keys | Alt hosted Laya weights |

`DecisionClient` adapter order (lazy):

1. `GRATIA_DECISION_URL` → self-hosted `/v1/systemone` (Laya)
2. Else OpenRouter `…/api/alpha/decisions` if key + model configured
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

## 6. Delivery phases

| Phase | Scope | Done when |
|-------|--------|-----------|
| **0 · Docs** | This plan | Merged |
| **1 · Spike** | Curl OpenRouter `/api/alpha/decisions` with rag_mode-shaped `choice` questions (no Docker on VPS); measure ms + agreement vs keywords | Numbers logged |
| **2 · Client** | `DecisionClient` + OpenRouter adapter (+ optional Laya URL) + T0 fallback | Unit tests with stub |
| **3 · First call site** | Replace/augment `rag_mode=auto` only | Golden query set; no chat regression |
| **4 · Compose profile** | `--profile decision` (`laya-serve`) when host ≥8 GiB; else document OpenRouter-only | Opt-in |
| **5 · Next gates** | OCR path gate, materialize path gate | Metrics `gratia_decision_total{question,route,abstain}` |
| **Defer** | Supervisor routing via T1 | Only if subagent tool set is stable |

Ponytail: spike on OpenRouter first (zero RAM). Self-host Laya only after resize or a second box proves worthwhile.

---

## 7. Explicit non-goals

- Embedding Laya/PyTorch inside the Go binary.
- Replacing Bifrost chat or agent ReAct with System-1.
- A general workflow / BPMN engine driven by Laya.
- Shipping continuous-learning commercial extras in OSS Compose.

---

## 8. Open questions

1. Resize maintainer VPS to 8 GiB vs second small decision host?
2. Default checkpoint: `multilingual` vs `typed-decisions` for ES ops?
3. Vendor lock: keep wire protocol Jev-compatible so OpenDecider can swap in?

When answering (1): prefer **8 GiB resize** if one box is simpler ops; otherwise sidecar URL.
