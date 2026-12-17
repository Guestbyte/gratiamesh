# Open Source Strategy — GratiaMesh

This document defines GratiaMesh’s commercial and license model (Go + Bifrost + PostgreSQL): **product as open as possible** + **revenue from services** (install, implementation, support, operations). Reference for GTM, licensing, and contributions.

**In-scope product:** this repository (Go platform at root). The historical Python stack is not part of the published OSS tree.

**License north star (2026-07-20):** we do not *cap* features in the binary to monetize. Anyone who clones the repo can build and operate the same software. We charge for **making it work in your organization** (consulting, install, hardening, IdP/ENS, use cases) and, where applicable, **SLA support** or **managed hosting**.

**Product north star:** **generous, self-hostable governed context platform** — LLM gateway, traceable RAG, agents with guardrails and native FinOps. Promised maturity: **L1 → L2**. Complements delivery IDP/ADP, not a substitute. OSS enables **adoption** (hub); **services / UC packs** enable **fluency** (spokes) — see [`GTM_POSITIONING.md`](GTM_POSITIONING.md).

**Token rationing, not tokenmaxxing:** no “unlimited tokens” plans. Enforced quotas, attribution per agent/session, kill-switch, path to pause-for-approval (HITL at threshold), AI-Lite layer (format conversion / tabular OCR / formatting → script/parser, not upstream LLM). KPI = ROI per agent.

**The harness is the hard work:** the agent (prompt/Markdown) is commodity; OSS+services value is sandbox, policy, audit, and FinOps in production — complements delivery IDP/ADP (Harness/GitHub/GitLab), not a replacement.

**Thin engine, generous presets:** few mechanisms in code; packs in [`presets/education/`](../presets/education/) and enterprise.

**Founding intent:** the name *gratia* (Latin: gratitude) and the **learn-it-all** habit — apply what you learn as working software others can use for free — are documented in [`WHY_GRATIAMESH.md`](WHY_GRATIAMESH.md). Open Max + Services is the economic shape of that intent: software free; paid human help optional.

---

## 0.5 Positioning principle: *experience first*

> "You've got to start with the customer experience and work backwards to the technology. You can't start with the technology and try to figure out where you're going to try and sell it." — Steve Jobs, WWDC 1997.

**Repo rule:** roadmap, landing, and GTM **start from the experience** a concrete user has and **descend** to the technology that supports it. Never the reverse: technology (Go, single PostgreSQL, Bifrost, pgvector/RRF, sandboxes) is **not the sales thesis**; it is the **proof** that the promised experience is real and sovereign.

**Why it fits GratiaMesh:** “governed context” is an *experience* you feel — the agent answers well, cites sources, and stays within budget — not a bullet on a feature list. Build and communicate tech only when it supports one of the hero experiences for target audiences:

| User experience (the “why”) | Technology that supports it (the “how”) | Status in repo |
|-----------------------------|----------------------------------------|----------------|
| “I publish my team’s knowledge and the agent answers with verifiable citations” | Hybrid RAG (pgvector + pg_trgm + RRF) + `require_rag_citation` | ✅ |
| “I control what each agent spends and who uses it, without billing surprises” | FinOps: `token_quota`, `agents.run_budget`, `usage_log` per agent/user | ✅ |
| “I test an agent against a dataset before production” | Agent/model evaluation: suites, judges, async runs, soft gate — **same runtime** as production (not detached eval) | ✅ MVP · GTM: [`GTM_POSITIONING.md`](GTM_POSITIONING.md) |
| “In 30 minutes I have GratiaMesh running locally without cloning the repo” | `deploy/compose` + `install-compose.sh` + wizard (P0/P1) | 📋 [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) |
| “An admin copilot operates the platform, not just chats” | `gratia-assistant` + `tool_type=platform` tools (`gm_*`) + `audit_events` | ✅ |
| “I deploy in my own environment without depending on someone else’s cloud” | Self-host k3s-dev + bare-metal/binary plan (P0) | ⏳ |
| “I integrate my existing tools as sources” | Knowledge connectors: files/s3/drive/git/web/rss/graph/microsoft365 | ✅ |

**Practical application (checklist for features and copy):**

1. **Each roadmap feature exists only if it supports a concrete audience experience** (active teacher, CISO with evidence, platform team with spend control). If a capability does not map to an experience, defer it.
2. **Communicate technology as proof, not thesis.** On landing and pitch: usage moment first, then architecture that enables it (one PostgreSQL, ~25 MB binary, no Redis) as *evidence* of sovereignty and light operations.
3. **Misapplying the quote:** “start from technology” is the anti-pattern we partly inherited (Bifrost, graph memory, sandboxes can *hunt for a market*). Filter §0.5 is also used to **stop** — not to justify building.
4. **Adoption ≠ fluency:** in adoption (OSS hub) the sold experience is *“I control my context”*; in fluency (services/UC) it is *“someone responsible maintains it.”* Maximum OSS (Apache-2.0, no feature-gating) serves both: lowers adoption barrier and builds trust that pays for services.

---

## 0. Ethical-operational framework — person-centered AI

Principles of **responsible AI** that order roadmap, GTM, and segmentation (see [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md)). **Secular, operational** framework. Detail: [`ETHICAL_USE.md`](ETHICAL_USE.md).

| Principle | Implication in GratiaMesh |
|-----------|---------------------------|
| Shared construction (not monopoly) | Self-host, distributed responsibility; no mandatory single cloud |
| Sovereignty and equitable access | Apache-2.0, Bifrost multi-provider, data in customer PG |
| AI ≠ human judgment | HITL, documented LLM limits; no opaque critical decisions |
| AI is not neutral | Institution-configurable guardrails ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)) |
| Participatory ethics | Exportable policies; OSS community governance (DCO, issues) |
| Anti-lock-in and responsible use | No single-vendor dependence; no lethal autonomous military use |
| Stewardship of people | Priority segment: education, NGO, SMB ([`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md)) |

**Filter question:** *Does this deliverable make deployment more humane, more participatory, and less dependent on a monopoly?*

**License filter question:** *Are we charging for human value (install, design, accountability) or for **hiding** code the customer already needs?*

---

## 1. Commercial model: Open Max + Services (recommended)

| Layer | What it is | License / contract | Price |
|-------|------------|-------------------|--------|
| **Software (product)** | Go platform + UI + migrations + presets + product docs | **Apache-2.0** | **€0** |
| **Community** | Issues, PRs, public CI, base runbooks | Apache-2.0 / community | **€0** |
| **Professional services** | Install, hardening, IdP, UC-01/02, ARS workshop, data migration | SOW / project | **Paid** |
| **Support** | L2/L3 SLA, response windows, escalation to maintainers | Annual contract | **Paid** |
| **Managed (optional)** | Operated hosting, backups, upgrades, observability | Subscription | **Paid** |
| **Brand** | Name **GratiaMesh**; “certified deployment” | Trademark | Restricted use (forks without official brand) |

### 1.1 Principle: no feature-gate

| Do | Do not |
|----|--------|
| Ship in Apache-2.0 what the repo implements (including SSO, multi-tenant, OWL/SHACL engine when it exists) | `enterprise` build tag that strips features from the public binary |
| Monetize **expert time**, operational risk, and **evidence** (ENS workshops, signed reports) | Sell “the same feature” behind a commercial license |
| Offer service packs by audience (education, regulated, integrator) | Cap quotas, RAG, or agents in OSS “to sell Enterprise” |
| Hosted as *convenience* (same software) | Force SaaS for basic features |

**Legacy (superseded 2026-07-20):** classic *Open Core* (Core OSS L1–L5 + **Enterprise license** reserving SSO/OWL/HA/multi-tenant) is **discarded as product strategy**. The old “Core vs Enterprise *edition*” matrix is reinterpreted as **open software vs services offer** (§3).

### 1.2 Why it remains sustainable

In regulated sectors (CISO/GRC) they do not pay to *compile code*: they pay for **someone accountable** for install, IdP, ENS evidence, ARS pre-go-live, and support at 3am. Maximum OSS **increases** trust and funnel; margin is in project and SLA, not a feature lock.

**Accepted risk:** an integrator can deploy alone. Mitigation: brand, partner certification, doc quality, support velocity, depth in UCs (presets + service playbooks).

### 1.3 OSS priority segment: education, NGO, and SMB

| Need | Open / free | Paid (optional) |
|------|-------------|-----------------|
| Sovereign deployment | `make dev`, Compose/k3s-dev, education presets | On-site install workshop / hardening |
| Classroom with citations and quotas | Guardrails + `usage_log` (roadmap G0–G2) | Pedagogical design + teacher training |
| AI literacy | Skills + docs + ETHICAL_USE | Packaged delivered course |
| ENS / campus SSO | OIDC/RBAC code when in repo | Keycloak integration + compliance report |

---

## 2. Stack and public narrative

- **Go platform** (monorepo): **api** pods (~25 MB distroless) with REST `/api/v1`, inference `/v1/chat/completions` (OpenAI-compatible), **eino** orchestration, embedded Astro UI; **worker** pods for background jobs and ingest.
- **Bifrost OSS:** LLM gateway with shared PostgreSQL.
- **PostgreSQL 18:** data, pgvector, pg_trgm (RRF), queue, DLQ (pin `pgvector/pgvector:0.8.6-pg18`; see [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)).
- **Apache Tika:** document extraction (optional; internal extraction in worker).
- **Typical deployment:** api + worker + bifrost + postgres + tika + seaweedfs (+ MCP sandboxes on demand).

Quickstart: `README.md` / `deploy/k3s-dev` → `make dev`.

---

## 3. Layers L1–L7: what is free/open vs what is charged

Layers describe **product capabilities**. **Software** column = available in repo (Apache-2.0) when implemented. **Associated service** = what is usually billed without closing code.

| Layer | Capabilities | Software (Apache-2.0) | Associated service (paid) |
|-------|--------------|----------------------|---------------------------|
| **L1 Platform** | Migrations, health, OpenAPI, jobs, DLQ, metrics | Binary, Compose/k3s, `OPERATIONS.md` runbooks | Prod install, HA/DR design, managed backups, image hardening, on-call |
| **L2 Inference** | Bifrost, `/v1`, LLM catalog, rate limit, providers | Full in Core | Routing/failover design, FinOps workshop, keys/vault, **AI-Lite / no-LLM shortcut** (routing policy in `BuildToolset`) |
| **L3 Data** | Datasources, probe, catalog | CRUD + probe + repo connectors | Custom connectors, secret rotation, org isolation |
| **L4 Knowledge** | Knowledge, Tika, hybrid RAG, reindex | Ingest, chunking, embeddings, search | Golden corpus, chunking tuning, operational PII classification, **cost attribution per knowledge/team** |
| **L5 Orchestration** | Agents, chat SSE, hooks, supervisor/chain | Agent CRUD, RAG modes, streaming, PG memory | UC-01/02 design, prompts, assisted ARS evaluation |
| **L6 Governance** | Audit, RBAC/OIDC, quotas, guardrails, OWL | **All code in repo** (OIDC, multi-tenant, OWL/SHACL when they exist) | IdP integration, institutional policies, **ENS report**, assisted audit |
| **L7 Experience** | Admin Astro UI | Full repo UI, presets, dashboard | Contract white-label/branding, admin training, SSO UX |

### 3.1 Matrix by audience

| Audience | Uses free / open | Usually buys |
|----------|------------------|--------------|
| **Community / hobby** | Clone, `make dev`, presets, issues | — |
| **Education / NGO / SMB** | Same software + EDUCATION_QUICKSTART | 1–2 day workshop, pedagogical quotas, training |
| **AI platform (enterprise)** | Self-host UC-01 pilot | UC implementation, IdP, FinOps G1.6, ARS go-live |
| **CISO / GRC** | Code + base compliance docs | ENS evidence, assisted pen-test, signed runbooks |
| **Integrator / partner** | Same binary to resell *service* | Partner certification, deal registration, backline support |
| **Managed customer** | — (consumes SaaS/ops) | Hosting subscription + SLA |

### 3.2 Product prioritization (independent of license)

P0 guardrails + metadata → P1 UC-01/UC-02 + ARS → P2 OIDC/compliance **in the same OSS tree** → breadth in `TODO_DEFERRED.md` (private).

---

## 4. OWL boundary and semantic governance

Based on [`OWL.md`](OWL.md). OWL does not replace DB or LLM; it is a meaning and rules layer.

### 4.1 In software (OSS)

| Deliverable | Description |
|-------------|-------------|
| Published `gm:` ontology | Classes/relations documented in repo |
| API metadata | `containsPII`, classification, owner, retention; in Gold: `kind`, `grain`, `formula` |
| Executable rules | Simple validation → SHACL/SWRL engine **when implemented, Apache-2.0** |
| Audit | Access/deny events; enrich with “rule applied” in the same product |

### 4.2 In services offer (paid)

| Deliverable | Description |
|-------------|-------------|
| Workshop + ENS report | Exportable evidence signed by service provider |
| Institutional policy design | Internal regulation → rules YAML / ontology |
| Operational sovereignty | Region/model design + runbooks; enforcement code stays OSS |
| Governed data products (project) | Modeling, publication, policy inheritance *as implementation work* |
| Canonical definitions workshop | Agree ~10 concepts the business runs (who owns *revenue* / *churn* / *active customer*); translate to Gold rows + `owner_function`. Software does not replace that debate — see [`OWL.md`](OWL.md) §10.3 |

### 4.3 Code implementation

- Planned package `internal/ontology` / governance in public codebase.
- **Do not** use `//go:build enterprise` to hide features. If optional build is needed, make it *modular* (fewer deps), not *commercial*.

---

## 5. Upstream dependencies and brand

| Component | Typical license | Role |
|-----------|-----------------|------|
| Bifrost | OSS (see upstream) | LLM gateway |
| eino, Chi, pgx | Permissive | Runtime |
| Apache Tika | Apache-2.0 | Extraction |

**Brand:** **GratiaMesh** is a project trademark; forks must distinguish themselves ([`SECURITY.md`](../SECURITY.md)). Do not present a fork as “certified GratiaMesh” without agreement.

**Maintenance:** product issues/CVEs in this repo; Bifrost per upstream.

---

## 6. Contributions and repo governance

- License: [`LICENSE`](../LICENSE) (Apache-2.0).
- Contribute: [`CONTRIBUTING.md`](CONTRIBUTING.md) + DCO (`Signed-off-by:`).
- Security: [`SECURITY.md`](../SECURITY.md).

---

## 7. GTM links

| Document | Use |
|----------|-----|
| [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) | Public priorities #1–#14 (no dates or pricing) |
| [`GTM_POSITIONING.md`](GTM_POSITIONING.md) | *adoption ≠ fluency* messaging and product pillars |
| This document (`OPEN_SOURCE_STRATEGY.md`) | Open Max license + service packs |

| | OSS software | With services | DIY multi-service |
|--|--------------|---------------|-------------------|
| Typical containers | 4 | 4 + ops | 6–10+ |
| Time-to-pilot | Days (self) | Days + accompaniment | Months |
| ENS governance | Code + docs | + report and accountability | Custom |

**Commercial message:** *“The whole product is open. You pay to install it well, govern it, and maintain it — not to unlock buttons.”* OSS = adoption (hub); services = fluency (spokes / UC).

---

## 8. Ethical implementation and operational governance

| Deliverable | Description |
|-------------|-------------|
| [`ETHICAL_USE.md`](ETHICAL_USE.md) | Responsible use |
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Exportable rules |
| [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md) | Educational centers / NGO |
| [`presets/education/`](../presets/education/) | Tutor / literacy packs |
| [ARS](AGENT_RELIABILITY_SCORE_METHODOLOGY.md) | Pre-production reliability |
| Telemetry | Opt-in; no mandatory exfiltration |

---

## 9. OSS publication checklist

1. [x] `LICENSE` + `SECURITY.md` at root
2. [x] Root README = Go product (no Python tree in public repo)
3. [ ] Public CI: `make test`, `make lint`, Docker image
4. [ ] Backlog: `software` / `services` labels (replaces `core` / `enterprise` *edition*)
5. [ ] Semver release: **product** notes + **service pack** catalog (not “Enterprise edition”)
6. [x] Open Max + Services strategy documented (this revision)

### 9.1 GTM grill decision 2026-08-20 — public/private split

> The public repo carries **narrative + code only**. Commercial strategy and client plans live in an **untracked folder** (outside the public repo) until market research validates messaging.

**Public (tracked):** README, ARCHITECTURE, STATUS, SECURITY, CONTRIBUTING, LICENSE, `OPEN_SOURCE_STRATEGY.md`, Go + frontend + deploy code.

**Private (untracked, not on GitHub):** `docs/private/` on maintainer machines + copy `~/gratiamesh-private/` on ops VPS (mode `700`). Includes GTM, `PRODUCT_STRATEGY`, client plans, `ops/*`. `backup/private-*` branches **no longer** on remote. Public roadmap: [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) without dates or pricing. Detail: [`INTERNAL_DOCUMENTATION.md`](INTERNAL_DOCUMENTATION.md).

**Pending / OSS hygiene (optional):**
- Purge mockup ZIPs from git history if `.git` size hurts clones.
- Decide whether Demo is mentioned publicly (anonymized as “public sector case” until authorized).

---

## 10. Indicative service pack catalog

> Not software license SKUs. Examples of SOW for consultative sales.

| Pack | Audience | Includes (examples) |
|------|----------|---------------------|
| **Install & Harden** | SMB / education | Prod Compose/k8s, TLS, secrets, backup smoke |
| **UC-01 Internal Help** | AI platform | Knowledge pack, agent, citations, FinOps G1, ARS checklist |
| **UC-08 Governed Support Hub** | Platform validation / full-surface pilot | UC-01 + Strata multi-format corpus + Gold DP + ai-memory prefs + public API tools + eval + `ch_*` — [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) |
| **UC-09 SQL / Data Ops** | AI platform / BI | Read-only NL→SQL on Meridian schema (from Strata model) — [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md) · `fixtures/sql/meridian-mutual/` |
| **UC-10 Multi-Agent Research** | Deferred | Supervisor vs leaf A/B — [`UC_10_MULTI_AGENT_RESEARCH.md`](UC_10_MULTI_AGENT_RESEARCH.md) |
| **UC-11 Workflow Automation** | Deferred | Durable jobs / DLQ / HITL — [`UC_11_WORKFLOW_AUTOMATION.md`](UC_11_WORKFLOW_AUTOMATION.md) |
| **Contract / Policy Assistant** | Legal / GRC / AI platform | SOW on UC-01: doc intake → RAG with citations → configurable compliance checklist + chat; **not** full enterprise CLM (commercial versioning, BI vs SLA) |
| **UC-02 Tutor** | Education / NGO | Presets, quotas, teacher training |
| **IdP & Access** | Enterprise | OIDC/Keycloak, roles, API key governance |
| **ENS / Compliance** | Regulated | Control mapping, evidence, report |
| **Support L2/L3** | Prod | SLA, channel, escalation |
| **Managed GratiaMesh** | No in-house ops | Hosting + upgrades + observability |