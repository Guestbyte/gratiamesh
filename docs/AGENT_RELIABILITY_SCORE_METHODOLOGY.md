# Agent Reliability Score (ARS) methodology for GratiaMesh

This document explains **what the score is**, how we **rate** each item, and **how to rerun an analysis** later to **compare product evolution** (or code in `gratiamesh/`).

**Official framework reference:**  
[The agent reliability score: What your AI platform must guarantee before agents go live](https://platformengineering.org/blog/the-agent-reliability-score-what-your-ai-platform-must-guarantee-before-agents-go-live)

**GratiaMesh result report:**  
[`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`](./INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md)

**Productization (roadmap):** [`PLAN_ARS_PRODUCT.md`](./PLAN_ARS_PRODUCT.md)

**History of totals published in the report (comparison reference):**

| Date / revision | Total / 28 | Highlight |
|------------------|------------|------------------|
| 29 Apr 2026 (initial) | 11.5 | Baseline repo evaluation. |
| 29 Apr 2026 (reeval. A) | **12.0** | Test **1** → **1.0** (RAG context). |
| 29 Apr 2026 (reeval. B) | **14.5** | Tests **5–6**, **9**, **25**, **28** improve (**guardrails**, heuristic **poisoning**, **`rag_context_dependency_map`**, **`/knowledge/feedback`**, **`OWNER_AGENTS`**). |
| 29 Apr 2026 (reeval. C) | **15.0** | Test **21** → **1.0**: kill-switch **`agents.enabled`** + **403** on inference + metric **`gratiamesh_agent_kill_switch_blocks_total`**. |
| 29 Apr 2026 (reeval. D) | **16.0** | Tests **19–20** → **1.0**: **`DailyTokenTotals` + limits in `app_settings`**, **`token_budget`** + metrics; **`SOFIA_APP_CHAT_SURFACE_RATE_LIMIT`** on completions; **two upstream pools** (chat vs embed/sync). |

---

## 1. What problem ARS solves

The article argues that many “agent” incidents (**hallucinated answers vs policy**, stale context, dangerous actions) are not primary model failures, but failures of the **platform that does not guarantee**:

- Integrity and freshness of **assembled context** (RAG, APIs, history).
- **Execution limits and policies** (cost, time, tools).
- **Versioned, reversible configuration** during incidents.
- **Observability** that distinguishes context failure vs reasoning failure.
- **Governance** (audit, permissions, ownership).

Hence ARS is inspired by the **ML Test Score** (Breck et al., Google): not “is the model good?” but **“does the surrounding system keep behavior acceptable?”**

---

## 2. Structure: 28 tests in 4 dimensions

| Dimension | Tests | Theme |
|-----------|-------|-----------|
| **1** | 1–7 | Context and data integrity (model input, retrieval, poisoning, PII…) |
| **2** | 8–14 | Agent development and architecture (tools, limits, state, authorization, reproducibility) |
| **3** | 15–21 | Infrastructure and orchestration (config as code, canary/rollback, cost/load, incident response) |
| **4** | 22–28 | Monitoring and governance (traces, evals, tools, outcomes, drift, organizational audit) |

Each **test** must receive an **individual** score before summing.

---

## 3. Scoring scale per test

| Score | Meaning (per article) |
|------|------------------------------|
| **0** | Not implemented — capability does not exist as a **platform** property. |
| **0.5** | Partial — exists but is **manual, inconsistent**, or **insufficiently monitored**/operationally enforced. |
| **1** | Complete for the criterion — **automated**, **monitored**, and **enforced** at **platform** level (not only one team or ad hoc script). |

**Maximum total score:** 28 points (**sum** of the 28 tests).

> The article stresses that the global number matters less than **the map**: a middling score can hide a **large hole** in context or orchestration.

---

## 4. How to interpret the total score

Suggested ranges from the text (internal use):

| Total | Typical interpretation |
|-------|-------------------------|
| **0–7** | **Experimentation** — no adequate production infrastructure for agents; do not use with real users or serious effects. |
| **8–14** | **Development** — pieces exist, uneven application; should guide **investment by dimension**. |
| **15–21** | **Production foundations** — platform offers **significant guarantees**; gradual autonomy increase under supervision is possible. |
| **22–28** | **Operational maturity** — agents as **first-class**: lifecycle, metrics, rollback, and governance aligned. |

---

## 5. Stable checklist — rerun an analysis

To **compare** one run with another (quarterly, before a major release, after a security project):

### 5.1 Define snapshot scope

1. **`git`** — record `commit SHA` **and** date, and whether the result applies to code only or also to deployment (e.g. “Langfuse ON in staging”).
2. **Product version** — read [`VERSION`](../VERSION) at the root of the `gratiamesh/` package, if present in the evaluated revision.

### 5.2 Fill the 28×1 matrix

- Use the report table as a template (`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`) or a spreadsheet with columns: `test_id`, `score`, `notes`, `evidence_path` (files or REST paths).
- **Consistency rule:** if two reviewers disagree, use the **lower** score unless unequivocal evidence is documented.

### 5.3 Minimum evidence by type

| Evidence type | Examples in GratiaMesh |
|-------------------|-------------------------|
| Code | Paths under `gratiamesh/backend/`, tests in `gratiamesh/backend/tests/` |
| Configuration | `app_settings`, env vars documented in `.env.example` |
| Operations | Runbooks, dashboard screenshots (external to repo, link in ticket or private annex) |
| Org | Agent owner, on-call — living doc (Confluence/Notion/agreement email) |

### 5.4 Typical automated verification commands

From package root; **adjust** per current Makefile:

```bash
cd gratiamesh && make test-backend
```

Frontend/E2E tests per Makefile and README when validating the full stack.

### 5.5 Document diff between runs

- Short **before / after** table: total, score per dimension, tests that **went up or down** and why (commit, feature, process).
- If the total **drops**, explain **regression** (real loss of security/context/eval vs **stricter** criteria in a new review).

---

## 6. Compact list — 28 tests by short name

Quick reference when filling the matrix (conceptual detail in article and GratiaMesh report):

| ID | Idea |
|----|------|
| 1 | Context source validation |
| 2 | Retrieval quality measurement |
| 3 | Context freshness compliance |
| 4 | Input schema validation (context pipeline) |
| 5 | Data dependency mapping |
| 6 | Context poisoning detection |
| 7 | Privacy and PII in assembly |
| 8 | Tool schema versioning |
| 9 | Execution guardrails |
| 10 | Deterministic orchestrator vs agent limits |
| 11 | Fallback and degradation strategies |
| 12 | State management contracts |
| 13 | Action authorization |
| 14 | Reproducibility guarantees |
| 15 | Configuration as code |
| 16 | Agent configuration canary |
| 17 | Rollback as configuration |
| 18 | Eval / production parity |
| 19 | Resource and cost management |
| 20 | Scalability and load management |
| 21 | Incident response infrastructure |
| 22 | Reasoning observability (traces) |
| 23 | End-to-end evaluation pipelines |
| 24 | Tool execution monitoring |
| 25 | Outcome and feedback tracking |
| 26 | Drift detection |
| 27 | Access control and audit |
| 28 | Organizational readiness (ownership / on-call) |

---

## 7. Stable comparison with other artifacts

- If parallel content about the same codebase exists under another product name (“SofIA Light”), treat it as the **same code baseline**: ARS should stay **consistent** unless objective, documented changes apply.

---

## References cited by the article

1. Breck et al. — *The ML Test Score* (Google, 2017)  
2. Sculley et al. — *Hidden Technical Debt in Machine Learning Systems* (2015)  
3. Zinkevich — *Rules of Machine Learning* (Google, 2017)  
4. Anthropic — *Building Effective Agents* (2024)  