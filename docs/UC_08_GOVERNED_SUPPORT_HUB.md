# UC-08 — Governed Support Hub

> **Role:** composition / validation UC for the GratiaMesh platform surface.  
> **Not** a fourth GTM market wedge — extends **UC-01 Internal Help** into a full-harness lab.  
> **GTM sale** still leads with UC-01; this doc is how maintainers and SOWs **prove** the platform end-to-end.  
> Aligned with [`GTM_POSITIONING.md`](GTM_POSITIONING.md), [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5, [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md).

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
| **Hybrid RAG + citations** | Policies, runbooks, FAQ | ✅ Core |
| **Gold / ontology light** | Glossary + certified **data products** + records + `consumption_policy` | ✅ DP gap waves; not full OWL reasoner |
| **Data Intelligence** | Propose → certify → bind DPs to agent | ✅ |
| **Eval + soft gate** | Dataset of real support asks before publish | ✅ MVP |
| **Tools — public HTTP** | Live facts from public APIs (see §4) | ✅ `fetch_post` (JSONPlaceholder) · `web_search` · MCP egress `web` |
| **Tools — domain** | `lookup_definition` / certified objects / optional MCP | ✅ |
| **Public API / channels** | Same agent via `/v1/responses` + `ch_*` + optional embed | ✅ |
| **ai-memory sidecar** | Cross-session **user / account preferences** (not RAG) | ✅ optional profile `memory` — see [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md) |
| **FinOps** | Quotas / run_budget on public channel | ✅ |
| **Audit / binding-health** | Who changed what; DP contract health | ✅ |

**Out of scope for UC-08:** classroom tutor (UC-02), Demo tourism tools as hero (UC-07), full OWL/SHACL reasoner, multi-agent supervisor (optional stretch).

---

## 3. User preferences via ai-memory

Product distinction:

| Store | What it is | UC-08 use |
|-------|------------|-----------|
| **Knowledge / RAG** | Authored corpus for everyone | Policies, SLA docs |
| **Data products** | Certified typed entities | Contract #017, service catalog rows |
| **ai-memory** | Observed / agreed facts across sessions | **Requester preferences** (language, escalation tier, notify channel, “never call after 18:00”) |
| **`users.preferences`** | UI/account prefs API (`PATCH /users/me`) | Console language etc. — **not** the agent memory path under test |

**Validation pattern (preferences):**

1. Sidecar up: `make memory-up` (+ settings in Manage → Agent memory). See [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md).
2. Create memory `support-hub-prefs` (status **ready**); bind hub agent with **write** (and a second agent or new session with **read** if testing isolation).
3. Session A: “Remember that ACME prefers Spanish and escalate P1 to on-call Slack.” → agent uses `memory_write_*`.
4. New session: “How should I handle ACME?” → retrieves prefs from memory without the user re-stating them.
5. Pass: paraphrased recall; prefs are **not** uploaded as knowledge files.

---

## 4. Public internet tools (required for this UC)

The hub must exercise **egress to a real public API**, not only mock-local tools.

| Tool | Public target | When to use in scripts |
|------|---------------|------------------------|
| **`fetch_post`** (PoC Echo MCP) | `jsonplaceholder.typicode.com` posts 1–100 | Deterministic UAT (L4 / UC-08 T-public) — no API key |
| **`web_search`** | Provider search API (key in Vault) | “Find public status / docs on X” when corpus is silent — citations Knowledge\|Web |
| Optional MCP `call_http` / custom | Allowlisted HTTPS hosts | Customer-specific public APIs in SOW |

**Sandbox policy:** PoC runners need script policy **standard** + egress **web** ([`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md)).

**Script cue examples:**

- “Fetch post 42 and summarize title + userId from the tool only.”
- “If the runbook does not define X, use web_search; cite Knowledge vs Web.”

Do **not** treat Demo RSS as the default public-API proof for UC-08 (that stays UC-07); JSONPlaceholder + optional `web_search` are enough and reproducible.

---

## 5. Reference architecture (lab)

```text
Requester ──► /app  or  ch_* / /v1 / embed
                    │
                    ▼
            Support Hub agent
           ┌────────┼────────┐
           ▼        ▼        ▼
        Knowledge  Gold DP  ai-memory
        (RAG+cite) (typed)  (prefs)
           │        │
           ▼        ▼
     Public tools (fetch_post / web_search)
                    │
                    ▼
            Eval suite (soft gate) before channel open
            FinOps + audit + binding-health
```

**Preset skeleton:** [`presets/enterprise/governed-support-hub/`](../presets/enterprise/governed-support-hub/).

---

## 6. Metrics (value / quality / cost)

| KPI | Measure |
|-----|---------|
| **Value** | Minutes to first useful answer vs baseline; tickets closed without escalate |
| **Quality** | Citation rate; DP refuse/warn outcomes; memory preference recall; eval pass_rate |
| **Cost** | Tokens per channel/day; public-tool call count; human review rate |

Minimum lab evidence: 20–50 eval rows + one preference write/read + one `fetch_post` success + one RAG cited answer on the **same** agent over UI and `ch_*`.

---

## 7. UAT ladder (do not run L0–L16 whole map)

| Step | Focus | UAT refs |
|------|--------|----------|
| H0 | Deploy + login | L0–L1 |
| H1 | RAG + citations on hub corpus | L5 |
| H2 | Certify ≥1 DP + bind (+ binding-health) | Discover → Data Products |
| H3 | Public API tool (`fetch_post`; optional `web_search`) | L4 pattern |
| H4 | ai-memory preferences write → new session read | L11 + §3 above |
| H5 | Eval suite + soft gate | L10 |
| H6 | Same agent via `ch_*` or `/v1` | L14 |
| H7 | Roles / audit smoke | subset of L16 |

Full scenario block: [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md) § **L17 — UC-08**.

**Stop rule:** when H1–H6 pass on **one** corpus, UC-08 validation is done. Do not require UC-02/UC-07.

---

## 8. Relation to UC-01 / 02 / 07

| UC | Market wedge | Relation to UC-08 |
|----|--------------|-------------------|
| UC-01 | Enterprise internal help | **Core story**; UC-08 = UC-01 + DP + memory + public tools + channel + eval |
| UC-02 | Education / NGO tutor | Separate; reuse eval/RAG patterns only |
| UC-07 | Public municipal tools | Separate demo; not required for hub sign-off |
| **UC-08** | Platform validation / SOW lab | Composition UC for maintainers & services |

---

## 9. Services packaging

When selling fluency, bill UC-08 as **“UC-01 full-surface pilot”** (install + corpus + DP certify + memory + channel + ARS/eval), not as a separate SKU name unless the customer asks for the lab checklist explicitly.

Catalog pointer: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §10.
