# UC-08 — Governed Support Hub

> **Role:** composition / validation UC for the GratiaMesh platform surface.  
> **Not** a fourth GTM market wedge — extends **UC-01 Internal Help** into a full-harness lab.  
> **GTM sale** still leads with UC-01; this doc is how maintainers and SOWs **prove** the platform end-to-end.  
> Aligned with [`GTM_POSITIONING.md`](GTM_POSITIONING.md), [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5, [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md) **L17**.

**Sibling UCs:** [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md) (SQL) · [`UC_10_MULTI_AGENT_RESEARCH.md`](UC_10_MULTI_AGENT_RESEARCH.md) (deferred) · [`UC_11_WORKFLOW_AUTOMATION.md`](UC_11_WORKFLOW_AUTOMATION.md) (deferred).  
**VPS execution runbook (Strata full):** [`UC_08_STRATA_VPS_RUNBOOK.md`](UC_08_STRATA_VPS_RUNBOOK.md).

---

## 1. Problem (Problem First)

**One sentence:** Support / ops must answer from governed internal knowledge **and** structured catalog data, remember **user preferences across sessions**, call **scoped public APIs** when the answer needs live external facts, expose the **same** agent on a public channel (`ch_*` / `/v1` / embed), and **not ship** without eval — under FinOps and audit.

| Element | Answer |
|---------|--------|
| **Problem** | Fragmented help (wiki + tribal prefs + ad-hoc Google) → slow, invents, no proof before rollout |
| **Person** | Employee / requester · L1 agent · platform admin · auditor |
| **Task** | Resolve a support ask with citations + optional live lookup + remembered prefs · gate release with eval |

**Economic sketch (fill with real baseline before SOW):** minutes per ticket × volume − tokens/infra − human review rate.

---

## 2. Capability map (what this UC forces)

| Surface | Role in the hub | Status in product |
|---------|-----------------|-------------------|
| **Hybrid RAG + citations** | Policies, runbooks, FAQ, claims docs | ✅ Core |
| **Multi-format ingest** | PDF / DOCX / XLSX / CSV / MD / JPG (OCR) | ✅ Extraction + optional OCR |
| **Gold / ontology light** | Glossary + certified **data products** + records + `consumption_policy` | ✅ DP gap waves |
| **Data Intelligence** | Propose → certify → bind DPs to agent | ✅ |
| **Eval + soft gate** | Dataset before publish | ✅ MVP |
| **Tools — public HTTP** | Live facts from public APIs (see §4) | ✅ `fetch_post` · `web_search` |
| **ai-memory sidecar** | Cross-session **user / account preferences** | ✅ [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md) |
| **Public API / channels** | `/v1/responses` + `ch_*` + embed | ✅ |
| **FinOps + audit** | Quotas, run_budget, binding-health | ✅ |

**Out of scope for UC-08:** SQL NL→query (**UC-09**), supervisor research desk (**UC-10**), durable business workflows (**UC-11**), coding agents, UC-02 tutor, UC-07 Demo as hero.

---

## 3. Recommended corpus + eval (VPS) — Strata Insurance

Do **not** use the tiny Acme Markdown FAQ as the primary hub corpus. Use **[Strata Insurance Corpus](https://github.com/NikolaiSachok/strata-insurance-corpus)** (CC-BY-4.0 data · Meridian Mutual, synthetic).

| Slice | Docs | Golden Q | When |
|-------|------|----------|------|
| **`sample/`** (GitHub) | ~79–88 multi-format | ~45 | Local/dev shortcut |
| **Full** (HuggingFace ~70 MB) | 1.311 | 671 | **VPS UC-08 lab** — follow [`UC_08_STRATA_VPS_RUNBOOK.md`](UC_08_STRATA_VPS_RUNBOOK.md) (waves; knowledge smoke before agent) |

**Families in sample:** policy (PDF/DOCX) · claim (PDF + scanned JPG) · identity (ID cards) · tabular (XLSX/CSV) · knowledge (MD/DOCX) · evidence/faces (JPG).

### 3.1 Ingest (KB)

1. Clone or download Strata; upload **`sample/docs/**`** (optionally `evidence/`, `faces/`) into Knowledge `support-hub-kb`.
2. Reindex with **OCR on** if you will score scanned JPG later.
3. Optional: DI → certify ≥1 data product → bind.

Credit Strata in any public write-up (CC-BY-4.0).

### 3.2 Eval dataset

Source: `sample/golden.jsonl` (or full `golden.jsonl`).

| Field (Strata) | Map into Gratia eval row |
|----------------|--------------------------|
| `question` | `query` |
| `answer` | `expected_answer` |
| `id` / `query_class` / `modality` | metadata / filter suites |

**Phase A (required):** filter `modality=text` (~29 in sample) → Operate → Eval suite on hub agent.  
**Phase B (optional):** separate suites for `ocr` / `vision` / `cross_modal` so OCR failures do not fail the whole hub.

Judges: `contains` + `llm_adherence` (Strata’s Recall@K harness is optional offline).

### 3.3 Why Strata fits UC-08

Insurance support / claims ops is a credible **Internal Help** vertical: multi-format docs, citations, OCR, tabular side files — without turning the UC into SQL (that is UC-09) or multi-agent research (UC-10).

---

## 4. User preferences via ai-memory

| Store | UC-08 use |
|-------|-----------|
| Knowledge / RAG | Authored corpus (Strata docs) |
| Data products | Certified typed entities (optional H2) |
| **ai-memory** | Requester preferences (language, escalation, notify channel) |
| `users.preferences` | UI prefs — **not** the agent memory path under test |

Pattern: memory slug `support-hub-prefs` · write in session A · recall in new session. See [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md).

---

## 5. Public internet tools (required)

| Tool | Target | Role |
|------|--------|------|
| **`fetch_post`** (PoC Echo MCP) | JSONPlaceholder | Deterministic public-API proof |
| **`web_search`** (optional) | Provider search | When corpus is silent; label Knowledge vs Web |

Sandbox: script policy **standard** + egress **web**. Demo RSS stays UC-07, not the default UC-08 proof.

---

## 6. Reference architecture (lab)

```text
Requester ──► /app  or  ch_* / /v1 / embed
                    │
                    ▼
            Support Hub agent
     ┌──────────┼──────────┬──────────┐
     ▼          ▼          ▼          ▼
 Strata KB   Gold DP   ai-memory   Public tools
 (multi-fmt) (opt)     (prefs)     (fetch_post)
                    │
                    ▼
            Eval suite (text first) + soft gate
```

**Preset skeleton:** [`presets/enterprise/governed-support-hub/`](../presets/enterprise/governed-support-hub/).

---

## 7. Metrics

| KPI | Measure |
|-----|---------|
| **Value** | Minutes to first useful answer vs baseline |
| **Quality** | Citation rate; eval pass_rate on Strata text; memory preference recall |
| **Cost** | Tokens per channel/day; public-tool calls; human review rate |

Minimum evidence: Strata text suite pass + one preference write/read + one `fetch_post` + parity UI vs `ch_*`.

---

## 8. UAT ladder (L17)

| Step | Focus | Notes |
|------|--------|-------|
| H0 | Deploy + login | L0–L1 |
| H1 | RAG + citations on Strata sample | text modality |
| H2 | Certify ≥1 DP + bind | optional |
| H3 | `fetch_post` (public API) | L4 pattern |
| H4 | ai-memory preferences | L11 |
| H5 | Eval suite + soft gate | Strata→Gratia JSONL |
| H6 | Same agent via `ch_*` / `/v1` | L14 |
| H7 | Roles / audit smoke | subset L16 |

Detail: [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md) § **L17**. Stop when H1+H3–H6 pass; do not require UC-02/07/09/10/11.

---

## 9. Relation to other UCs

| UC | Relation |
|----|----------|
| UC-01 | Market wedge; UC-08 = full-surface lab for that wedge |
| UC-02 / UC-07 | Separate wedges |
| **UC-09** | SQL truth in Postgres (Meridian tables) — complementary, not inside UC-08 |
| **UC-10 / UC-11** | Documented backlog; not required for UC-08 sign-off |

## 10. Services packaging

Bill as **“UC-01 full-surface pilot”** (corpus + memory + channel + ARS/eval), not a separate SKU unless the customer asks for the lab checklist. Catalog: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §10.
