# Dify vs GratiaMesh — Comparative analysis

> Strategic comparison between **Dify** (OSS + paid plans) and **GratiaMesh** (including planned roadmap). No purchase recommendation or value judgment: facts, tables, and trade-offs only.
> Analysis date: 2026-06-29. Dify data collected from `dify.ai`, `github.com/langgenius/dify`, `docs.dify.ai`, and GitHub Discussions.

---

## 1. Executive summary

Dify and GratiaMesh **are not the same product**, although they overlap on the surface. The key difference is **target audience** and **delivery model**:

- **Dify** is a **visual no-code/low-code platform** for non-developer profiles (PMs, citizen developers, operations teams) to build LLM applications via drag-and-drop. Its main value is **prototyping speed** and **immediate productization** (publish as WebApp + API + MCP).
- **GratiaMesh** is an **OSS Go monolith + embedded static UI** aimed at **integrators and AI teams** building **persistent, governable AI backends** on their own infrastructure, with an opinionated data model and pipeline (Tika → chunk → embed → pgvector → agent with tools and graph).

In other words: **Dify is the "WordPress of LLM apps"** (configure visually and deploy). **GratiaMesh is the "Rails / Django of LLM backends"** (programmatically extensible, opinionated, controllable).

---

## 2. Technical stack side by side

| Layer | Dify | GratiaMesh |
|---|---|---|
| **Backend language** | Python 3.12 (Flask + Celery) | Go 1.25 (Chi + sqlc) |
| **Frontend** | Next.js 14 (App Router) | Astro 5 + Tailwind v4 (vanilla JS, no React on client) |
| **Vector store** | Weaviate (default), Qdrant, Milvus, PGVector, OceanBase, Cassandra | PostgreSQL 17 + pgvector + pg_trgm + RRF |
| **Primary DB** | PostgreSQL 15 (Alpine) | PostgreSQL 17 (custom) |
| **Cache / queue** | Redis 6 | PostgreSQL `background_jobs` (no Redis) |
| **Object storage** | Configurable S3-compatible | SeaweedFS (S3-compatible local) |
| **Text extraction** | Unstructured + Tika + internal extraction | Apache Tika 2.x |
| **Agent orchestration** | LangChain-style, Function Calling / ReAct / Agentic RAG | Cloudwego Eino (DAG + ReAct + streaming) |
| **LLM gateway** | Own (LangGenius) | Bifrost OSS (`maximhq/bifrost`) |
| **Code sandbox** | Own `dify-sandbox` (Python/JS isolation for untrusted execution) | None today (no user-uploaded code) |
| **SSRF protection** | Dedicated `ubuntu/squid` proxy | Not needed (no arbitrary URL fetch exposed) |
| **Single binary** | ❌ 13 Docker containers | ✅ 1 Go binary (16 MB) + static UI embedded via `go:embed` |
| **Hot reload / Dev** | Docker Compose | Docker Compose + Air (Go) |
| **Distribution** | Docker images (api, worker, web, plugin_daemon, sandbox) + Helm charts | Static binary + distroless image (multi-stage) |
| **Runtime image** | Multiple: langgenius/dify-api, langgenius/dify-web, plugin-daemon, sandbox, nginx, ssrf-proxy | `gcr.io/distroless/static-debian12:nonroot` (~25 MB target) |
| **Minimum requirements** | 2 vCPU + 4 GiB RAM | 1 vCPU + 2 GiB RAM (target), prod 4-8 GiB |
| **Container count** | 13 (5 core + 6 dependent + 2 complementary) | 4 (gratia, postgres, tika, seaweedfs) + optional bifrost |

### Fundamental architectural implication

Dify follows the typical **Python/Celery microservices** layout: api + worker + worker_beat + plugin_daemon + sandbox + ssrf_proxy + nginx, with Redis as broker. That yields flexibility and isolation, but **greatly increases operational surface** (more containers, more SPOFs, more CVEs to track).

GratiaMesh follows the **monolithic dogma**: one Go static-build binary + embedded UI. That shrinks operational surface at the cost of **less flexibility for extreme multi-tenant scenarios** (multi-tenancy is PostgreSQL row-level security, not separate processes).

---

## 3. Features side by side

### 3.1 Build / Authoring

| Feature | Dify | GratiaMesh (current) | GratiaMesh (roadmap) |
|---|---|---|---|
| Visual workflow editor (drag-and-drop) | ✅ Full canvas (Chatflow / Workflow / Agent) | ❌ (no visual editor) | ❌ (conscious decision: API-first, no vendor lock-in) |
| Node types | LLM, Knowledge Retrieval, HTTP Request, Code (Python/JS), Conditional, Iteration, Agent, Tool, Templating Transform, End | Agents declared in DB + tools via Go code | Same |
| Prompt IDE with compare | ✅ Included | ❌ (prompts as plain text in DB) | ⬜ Possible (future phase) |
| App versioning | ✅ Included | ❌ (one agent = one row) | ⬜ Not planned |
| Publish as WebApp | ✅ Built-in (generated public URL) | ✅ Embedded static Astro | ✅ |
| Publish as API | ✅ Built-in (auto-generated OpenAPI) | ✅ OpenAPI runtime + Swagger UI | ✅ |
| Publish as MCP server | ✅ Built-in (since v1.6) | ❌ (not exposed yet) | ⬜ Phase 4 graph memory exposes graph via MCP; not core |
| App / template marketplace | ✅ Dify marketplace | ❌ | ⬜ Not planned |
| Multi-tenant / Workspaces | ✅ Cloud: 1+ workspace; Self-host: single workspace (OSS) / multi-workspace (Enterprise) | ✅ Via `knowledge_id` + `user_id` (multi-tenant in PG) | ✅ |
| Role-based access control | ✅ Owner / Admin / Editor / Normal / Dataset Operator | ✅ Role `admin` (migration 00001) | ⬜ Granular per collection (Phase 4+) |

### 3.2 RAG / Knowledge

| Feature | Dify | GratiaMesh (current) | GratiaMesh (roadmap) |
|---|---|---|---|
| Document upload | ✅ PDF, PPT, Word, Excel, HTML, Markdown, Notion, Confluence, Web pages, EPub | ✅ Tika (same formats) | ✅ |
| Custom document extractors | ✅ Plugin SDK | ❌ (Tika only) | ⬜ If need arises |
| Chunking strategies | ✅ General / Parent-child / Q&A | ✅ Fixed 800/100 | ⬜ T4.x adds Recursive, Paragraph, Vector chunking |
| Embeddings providers | ✅ OpenAI, Cohere, Jina, Hugging Face, Replicate, Azure OpenAI, Voyage, Mistral, BGE-M3, etc. | ✅ Bifrost (OpenAI-compatible, all of the above) | ✅ |
| Multiple embeddings per KB | ❌ (one embedding per KB) | ✅ Yes (configurable per `knowledge`) | ✅ |
| Vector store | ✅ 9 options (Weaviate default) | ✅ pgvector | ✅ |
| Hybrid search (vector + keyword) | ✅ (Qdrant, Elasticsearch, Weaviate with BM25) | ✅ pgvector + pg_trgm + RRF | ✅ |
| Reranker | ✅ Cohere, Jina, etc. (via plugin) | 🟡 Cohere stub (commit `a60bcba0`), not wired in BuildRetriever | ✅ (Phase 5) |
| Metadata filtering | ✅ v1.1+ | ❌ | ⬜ Phase 5 |
| Citation & attribution | ✅ Built-in | ❌ | ⬜ Possible |
| Parent-child retrieval | ✅ (v0.15) | ❌ | ⬜ Not planned |
| Visual knowledge pipeline | ✅ Since v1.0 | ❌ | ❌ |
| External knowledge API (connect, not migrate) | ✅ (External Knowledge API) | ❌ | ⬜ Not planned |
| Knowledge graph (entities + relations) | ❌ (not automatic) | 🟡 Manual via tools; **Phase 4 roadmap = auto-extraction + embeddings + viz** | ✅ (5-6 week roadmap) |
| Retrieval testing tool | ✅ Built-in | ❌ | ⬜ Possible |
| Storage quota | ✅ Per plan (50MB-20GB) | ⚠️ SeaweedFS filesystem limit only | ⬜ Configurable per workspace |

### 3.3 Agents

| Feature | Dify | GratiaMesh | Notes |
|---|---|---|---|
| Function Calling / ReAct | ✅ Both | ✅ Native Function Calling + Eino DAG | |
| Built-in tools | ✅ 50+ (Google Search, DALL-E, Stable Diffusion, WolframAlpha, Tavily, Slack, etc.) | ⚠️ ~10 (graph, search, code-graph, MCP) | Large gap. Dify has ecosystem; you have fewer but more opinionated |
| Custom tool SDK | ✅ Python / JS / plugin | ✅ Go (any `agents.Tool` struct) | |
| MCP integration | ✅ Two-way (client and server) | ❌ Client (partial) | ⬜ Roadmap pending |
| Multi-agent orchestration | ✅ Agent nodes invoking agents | 🟡 Multi-agent in Go code (Eino DAG) | |
| Agentic RAG | ✅ Built-in (Agent Node workflows) | 🟡 Manual via tools + ReAct loop | Dify wins on ergonomics here |
| Iterative refinement loops | ✅ Strategy framework (Function Calling / ReAct) | ✅ Native Eino ReAct | |
| Streaming | ✅ Native SSE | ✅ Native SSE (commit `8a02c273`) | Tie |
| Tool call fallback (anti-loop) | ✅ Built-in | ✅ `buildAttemptCompletionToolCall` in `chat_agent_proxy.go` | Tie |

### 3.4 Observability / LLMOps

| Feature | Dify | GratiaMesh |
|---|---|---|
| Application logs | ✅ 30 days (Sandbox) / unlimited (Pro+) | ✅ Per request, persisted in PG |
| Configurable log retention | ❌ | ✅ (admin defines) |
| Prometheus metrics | ❌ native (via community plugins) | ✅ native (`internal/metrics/`) |
| Tracing (OpenTelemetry) | ❌ native | ✅ native (`internal/observability/`, opt-in with `--profile observability`) |
| Langfuse / Opik / Arize integrations | ✅ Official integrations | ❌ (not exposed) |
| Cost tracking per LLM | ✅ Token usage + cost | ✅ `usage_log` + `GET /api/v1/llm/{id}/usage` |
| Cost tracking per user | ✅ | ✅ `GET /api/v1/users/{id}/usage` |
| Conversation data export | ✅ | ✅ (SSE + REST) |
| Dataset / Annotation / feedback | ✅ Annotation + comments | ❌ |
| Latency per step | ✅ In run log | ✅ `usage_log` with `latency_ms` |
| Debug mode | ✅ Step-by-step on canvas | ⚠️ Structured logs + `agentrun` run_id |

### 3.5 Operations / DevOps

| Feature | Dify | GratiaMesh |
|---|---|---|
| Docker Compose dev | ✅ Official | ✅ Official (`make dev`) |
| Helm chart | ✅ Multiple community charts | ⚠️ Not official, pending (`docs/WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`) |
| Terraform (AWS, Azure, GCP) | ✅ Maintained by Dify | ❌ |
| One-click deploy (Alibaba, AWS Marketplace) | ✅ | ❌ |
| Upgrade in place | ✅ (documented) | ✅ (Goose migrations) |
| Backup strategy | ✅ Postgres + Weaviate snapshots | ✅ `pg_dump` + SeaweedFS rsync |
| Multi-replica HA | ✅ Multiple workers + LB | ✅ Multiple pods + LB (HA viable since `feat/rag-fase2-adk-streaming`) |
| Disaster recovery | ✅ Documented in enterprise plan | 🟡 Manual (`docs/OPERATIONS.md`) |
| Plugin SDK | ✅ First-class | ❌ (extension via Go) |

### 3.6 Auth / Security

| Feature | Dify | GratiaMesh |
|---|---|---|
| Local auth (email + password) | ✅ | ✅ Argon2id (PHC) + JWT in cookie `SameSite=Strict` |
| OAuth providers | ✅ Google / GitHub / SSO | ❌ (not in OSS) |
| SSO / SAML / OIDC | ✅ Enterprise only | ❌ (not in OSS) |
| Granular RBAC | ✅ 5 roles | ⚠️ `admin` / `user` only |
| Audit log | ✅ (on Pro plan) | ✅ Login audit (commit `4a57ac98`) |
| Programmatic API keys | ✅ | ✅ (CLI `gratiamesh auth regenerate-api-key`) |
| SOC2 / ISO27001 | ✅ SOC2 Type II | ❌ (pure OSS, no certification) |
| GDPR | ✅ Compliant | ✅ Compliant (zero telemetry, local data) |

---

## 4. Pricing side by side

### 4.1 Dify

| Tier | Model | Price | Multi-tenant | Limits |
|---|---|---|---|---|
| **Cloud Sandbox** | SaaS (Dify Cloud) | Free (200 message credits one-time) | ❌ Single workspace | 1 user, 5 apps, 50 docs, 50MB KB, 30d logs, 5k API req/month |
| **Cloud Professional** | SaaS | **$59/workspace/month** | ❌ Single workspace | 3 users, 50 apps, 500 docs, 5GB KB, unlimited logs, no rate limit |
| **Cloud Team** | SaaS | **$159/workspace/month** | ❌ Single workspace | 50 users, 200 apps, 1k docs, 20GB KB, top priority |
| **Self-hosted Community** | Docker (your infra) | Free (Apache 2.0 + restrictions) | ❌ **Forbidden by license** without Enterprise | Single workspace; the rest is limited by your infra |
| **Self-hosted Premium** | AWS AMI (your VPC) | Paid (contact sales) | ❌ Single workspace | + WebApp branding + custom logo |
| **Self-hosted Enterprise** | Docker + License | Contact sales | ✅ **Multi-tenant enabled** with license | SSO, advanced permissions, LB for model providers |
| **Education** | Cloud | Free for students/educators | — | — |

**Key OSS license restriction:** "you may not use the Dify source code to operate a multi-tenant environment" without written authorization from Dify. For multi-customer SaaS, **Enterprise purchase is mandatory**.

### 4.2 GratiaMesh

| Tier | Model | Price |
|---|---|---|
| **OSS (all current code)** | Apache-2.0, self-hosted (your infra) | Free. No restrictions, no tiers, no telemetry |
| **CLI** | `gratiamesh-cli` Apache-2.0 | Free |
| **Roadmap: "Cloud Hosted" plan** | Undefined (no product in `OPEN_SOURCE_STRATEGY.md`) | — |

**Fundamental difference:** GratiaMesh **does not have a multi-tenant SaaS monetization model** yet. The OSS strategy (per `OPEN_SOURCE_STRATEGY.md`) is: the OSS product is the product; any value-add comes via services / partners / enterprise features under another brand. There is no "Professional tier" or "Enterprise tier" of the OSS product.

---

## 5. Target audience and use cases

### 5.1 Dify

| Segment | Typical use case | Why it fits |
|---|---|---|
| **Citizen developers / PMs** | Build an FAQ chatbot in an afternoon without touching code | Drag-and-drop, preconfigured RAG, publish as WebApp |
| **Operations teams** | Automate ticket triage / tier-1 support | Visual workflow + HTTP tool + Knowledge base |
| **SMBs (< 50 people)** | Customer support AI + internal Q&A portal | Free Sandbox or $59/month, fast deployment |
| **Validation-stage startups** | AI product MVP in 1-2 weeks | Time-to-market, templates, community |
| **Data science teams** | Experiment with prompts and compare LLMs | Prompt IDE, comparison view, multiple providers |
| **Enterprise (with budget)** | Deploy in their VPC with SSO and compliance | Premium/Enterprise plan with SOC2 |

Public confirmed cases: Volvo Cars (AI & Data APAC), Ricoh (democratization of AI agents), Assessment Company (NLP pipelines), 19,000+ employees on one corporate Q&A bot.

### 5.2 GratiaMesh

| Segment | Typical use case | Why it fits |
|---|---|---|
| **Integrators / consultancies** (Segment E) | Build a persistent AI backend for an enterprise client and maintain it for years | Pure Apache-2.0, static Go, predictable ops |
| **Platform / infra teams** | Internal AI-as-a-Service platform (multi-client, multi-team) | Multi-tenant in PG, `background_jobs`, SeaweedFS, Bifrost |
| **NGO / education / technical SMB** (Segments F + G) | Chatbot on local knowledge (papers, manuals, FAQs) without sending data to the cloud | 100% on-prem, no telemetry, no vendor lock-in |
| **OSS-embedded projects** | Include GratiaMesh as dependency / fork inside a larger product | Apache-2.0, Go monolith, trivial deployment |
| **Teams already using Bifrost** | Reuse the LLM gateway + add orchestration | Bifrost OSS, same deployment model |

**What GratiaMesh does NOT try to solve** (honest):
- Not a tool "for non-programmers." Requires Go, Postgres, pgvector know-how.
- No marketplace or visual editor. API-first, code-first.
- Not a SaaS. Every installation is self-hosted.

---

## 6. Critical analysis — relative strengths and weaknesses

### 6.1 Where Dify wins

1. **Time-to-prototype:** one hour from zero to an RAG chatbot published as WebApp. GratiaMesh needs a senior dev + 1-2 weeks for an equivalent setup via API.
2. **Tools and templates ecosystem:** 50+ built-in tools, marketplace with shared apps, community templates. GratiaMesh has ~10 opinionated tools, no marketplace.
3. **Visual editor:** invaluable for workshops, executive demos, fast validation. GratiaMesh has nothing equivalent.
4. **App and template versioning:** a workflow evolves by versions. GratiaMesh works with immutable IDs.
5. **Native MCP two-way:** Dify v1.6 exposes apps as MCP servers. GratiaMesh does not yet (Phase 4 graph roadmap would do it only for graphs).
6. **Observability integrations:** Langfuse, Opik, Arize Phoenix out of the box. GratiaMesh has native OTel but not native integrations.
7. **Licensed multi-tenant:** Dify Enterprise allows operating as multi-workspace SaaS. GratiaMesh is multi-tenant technically, but has no SaaS product.
8. **Extension-language agnostic:** plugins in Python and JS. GratiaMesh is Go only.

### 6.2 Where GratiaMesh wins

1. **Operating costs:** 1 Go binary + 4 containers vs 13 Python containers. Dify needs at least 4 GiB RAM; GratiaMesh starts with 2 GiB. On a 3-worker K3s cluster with 64 GB each, GratiaMesh fits 10+ instances; Dify fits 3-4.
2. **Production infrastructure cost:** Dify without cache: $24-180/month (checkthat.ai estimate). GratiaMesh: $5-10/month (binary + Postgres + Tika + SeaweedFS on one VM).
3. **No vendor lock-in:** pure Apache-2.0 (Dify OSS is Apache 2.0 + multi-tenant restrictions). Anyone can fork and sell without permission, any model.
4. **Single binary, no complex distributed state:** one deploy is one binary + one volume. Dify must coordinate 5 services.
5. **Opinionated minimal stack:** no Redis, no mandatory Weaviate, no Celery, no broker. PG only. That drastically lowers CVE surface and ops complexity.
6. **Governance and control:** because everything is Go code in one repo, one person can audit end-to-end. Dify requires reading Python + TypeScript + plugins.
7. **Real multi-tenant (in OSS):** Dify OSS license forbids multi-tenant without buying Enterprise. GratiaMesh (Apache-2.0) allows it unconditionally.
8. **Persistence as first-class citizen:** `background_jobs` with DLQ + idempotency + audit in PG. Dify uses Celery + Redis for this (another service to run).
9. **GDPR / data sovereignty by design:** zero telemetry, zero SaaS, all data local. Dify Cloud does not meet this out of the box.
10. **Native Bifrost integration:** one LLM gateway already in the stack; Dify has its own gateway.
11. **Multiple stack, single binary:** the binary serves embedded static Astro UI, REST API, SSE, and OpenAPI runtime. Dify separates web (Next.js) and api (Flask).
12. **Local operations documentation:** `docs/OPERATIONS.md`, `docs/DEPLOY.md` written for on-prem. Dify has broader but more generic docs.

### 6.3 Where they are even

- **Agent functionality (Function Calling + tools + streaming):** both have SSE, anti-loop fallback, multi-tool calls. Dify has 50+ preconfigured tools; GratiaMesh has ~10 but customizable in Go.
- **Basic RAG (chunk + embed + vector + retrieve):** both cover 90%. Differences are hybrid search, rerank, parent-child retrieval (Dify) vs graph memory + auto-extraction (GratiaMesh roadmap).
- **Multi-LLM providers:** both support OpenAI-compatible + Anthropic + Google + Azure. GratiaMesh via Bifrost; Dify via its own gateway.
- **Document format support:** both cover PDF/DOCX/PPTX/XLSX/HTML/Markdown/EPUB.

---

## 7. Identified strategic risks

### 7.1 Risks for GratiaMesh when compared with Dify

1. **Time-to-value:** a client who needs "an FAQ chatbot in 1 week" cannot wait 2 weeks to configure GratiaMesh. If your priority segment is citizen developers, Dify always wins.
2. **Discoverability:** Dify has 147k stars + marketplace + active Discord community. GratiaMesh has a tiny fraction of that visibility. Dify wins OSS mindshare by a landslide.
3. **Tools ecosystem:** Dify has 50+ tools; you have ~10. Users expect at least Google Search, Tavily, Slack, Notion, GitHub out of the box. That takes 4-6 extra weeks just to reach 80%.
4. **Visual editor:** without it, workshops, executive demos, and PM/non-tech retention are much harder.
5. **Release velocity:** Dify v1.15 (Jun 2026) with 11,378 commits, 1,364 contributors, 165 releases. GratiaMesh has a fraction of the team and much less throughput.

### 7.2 Risks for Dify that GratiaMesh mitigates

1. **Cost at scale:** Dify Pro at $59/month × 50 clients = $2,950/month in licenses alone. At 500 clients on a SaaS, $29,500/month. GratiaMesh OSS removes that cost.
2. **Multi-tenant SaaS blocked by license:** to operate as SaaS with Dify's license, Enterprise is mandatory. GratiaMesh OSS allows it.
3. **Data-plane vendor lock-in:** if LangGenius raises prices or shuts down, production Dify deploys face a pending decision. GratiaMesh: if GratiaMesh disappeared tomorrow, the code remains yours under Apache-2.0.
4. **Stack overhead:** 13 containers on a small VM. 5-minute cold start. 4 GiB minimum. Not suited to edge / constrained on-prem.
5. **Operational complexity:** Dify = Python + Celery + Redis + Weaviate + Postgres + plugin_daemon + sandbox. GratiaMesh = Go + Postgres.

---

## 8. Conclusions and recommendations

### 8.1 Market positioning

- **Dify occupies the "AI App Builder" category**: focused on **building and publishing applications** quickly. Buyer is the **PM / citizen developer** or team chasing time-to-market.
- **GratiaMesh occupies the "AI Backend Platform" category**: focused on **operating and governing persistent long-lived AI backends**. Buyer is the **integrator / platform team / CTO** who needs control, sovereignty, and extensibility.
- **Critical nuance 2026**: **GratiaMesh DOES serve enterprise** — but on **governance, compliance, optimized operations, and developer extensibility**, not low-code/no-code or time-to-market for non-technical profiles. The difference with Dify is not "client size" but **"what the client needs"**: Dify answers "I want to publish an AI app in 1 week"; GratiaMesh answers "I need a persistent, governable, auditable AI backend integrated with my Keycloak, SOC2-ready compliance, multi-tenant on my own infra, operable for 3+ years without vendor lock-in".
- **Typical enterprise client for GratiaMesh**: banking, gov, health, utilities (Grupo Aguas, mid-size banks, large municipalities like Demo) who already have:
  - Corporate Keycloak / OIDC provider.
  - Corporate PostgreSQL (not SaaS).
  - Compliance officer asking for SOC2/ISO27001.
  - Platform team that wants to extend and maintain.
  - "Build, not buy" vocation for AI.
- **Typical enterprise client for Dify**: marketing, support, internal operations teams who need to prototype and deploy AI apps fast, without platform team, without strict compliance.
- **Real overlap**: both support RAG + agents + chat. In those cases the decision usually hinges on who is the **integrator** (dev vs non-dev) and the **horizon** (MVP weeks vs platform years).

### 8.2 Strategic recommendations for GratiaMesh

1. **Do not compete on Dify's surface (visual editor, web marketplace).** Lost battle on resources and ecosystem. Your differentiator is **operational depth**, not UI breadth.
2. **Accelerate Phase 4 roadmap (graph memory + entity extraction).** It is a **real differentiator** Dify lacks. No Dify alternative (Flowise, Langflow, n8n) has automatic graph + semantic search by entities + per-knowledge visualization.
3. **Document and publish the "operational difference"**: 1 binary, 4 containers, 16 MB, $5-10/month infra, no vendor lock-in. Strong message for CTOs / SREs. Make it visible in README and talks.
4. **Build missing critical integrations (MCP server, observability integrations).** Lowers adoption cost for integrators. 4-6 weeks of well-prioritized work.
5. **Do not try to become multi-tenant SaaS.** Your Apache-2.0 model lets others do it (partners / integrators). Staying pure OSS is the strength.
6. **Define a clear "adoption profile"**: if GratiaMesh targets 3-10 person teams building AI backends, messaging must be clear. If it targets non-tech SMBs, the visual editor is missing (different strategy).
7. **Serve enterprise on governance/compliance/operations** — items §11.7 (RBAC+OIDC), §11.8 (SOC2/ISO27001), §11.4 (agent versioning), §11.13 (alternate vector stores), §11.9 (tools ecosystem) are credibility base for enterprise segment. Without OIDC, audit trail, compliance-friendly posture, you do not reach banking or gov.
8. **Close the tools ecosystem gap in Q3-Q4 2026** — without Google Search, email, Slack, a GratiaMesh agent is "query your knowledge and nothing else." That blocks real enterprise adoption.

### 8.3 Immediate roadmap recommendations

| Roadmap | Aligned with Dify? | Recommendation |
|---|---|---|
| **Phase 4 graph memory** (5-6 wk) | ❌ Dify does not have it | **Accelerate**. It is your moat. |
| **MCP two-way** (2-3 wk) | ✅ Dify has it in v1.6 | **Implement for Phase 4 (graph via MCP) + agent tools via MCP** |
| **Visual workflow editor** | ✅ Dify core | **Do NOT**. 6+ months of work and not your positioning. |
| **Tools/templates marketplace** | ✅ Dify core | **Do NOT build a web marketplace**. Prefer **GitHub-as-marketplace with CLI** (2-3 wk). |
| **Semantic search by metadata** | ✅ Dify v1.1+ | **Implement in Phase 4** (metadata on knowledge chunks). |
| **Langfuse / Opik integrations** | ✅ Dify official | **Defer**. You already have native OTel. If client asks, integrate in 1-2 days. |
| **More complete CLI** | ⚠️ You already have one | **Keep improving**. Low-cost onboarding for integrators. |
| **OIDC + Keycloak** (2-3 wk) | 🟡 Dify Pro/Enterprise | **Yes** — opens enterprise (banking, gov, health). |
| **Compliance controls (SECURITY.md, threat model, SBOM, secret rotation)** (4-6 wk) | ❌ not product, governance | **Yes** — prerequisite for future SOC2. |
| **Tools ecosystem (Google Search, SendGrid, Slack, GitHub, S3)** (6-8 wk) | ✅ Dify 50+ | **Yes** — covers 80% of enterprise demand. |
| **Chunking strategies (recursive + parent-child)** (4-5 wk) | ✅ Dify General/Parent-child | **Yes** — Q4 2026. |
| **Agent versioning** (2-3 wk) | ✅ Dify Version Control | **Yes** — Q1 2027, for audit + rollback. |
| **Citation/attribution + Retrieval testing tool** (3-4 wk) | ✅ Dify | **Yes** — Q4 2026, high utility. |
| **Dify Sandbox-like (WFS)** (4-6 wk) | ✅ Dify sandbox | **Yes** — Q1 2027, for custom script runtime. |
| **Vector store providers (Qdrant)** (2-3 wk) | ✅ Dify 9 options | **Deferred** — pgvector covers 90%; only if demand appears. |
| **Explicit multi-tenant workspaces** (4-6 wk) | ✅ Dify Enterprise | **Deferred** — only if managed SaaS in future. |
| **In-house granular RBAC** (3-4 wk) | 🟡 Dify 18m delayed | **Deferred** — OIDC covers 80% of enterprise. |

### 8.4 Final verdict

> **GratiaMesh and Dify serve different buyers.** Your current roadmap (Phase 4 graph memory + semantic search + visualization) **is the right differentiator**: Dify does not have it, and building it in Go internally (no Python sidecar) gives you a unique asset in the ecosystem. **There is no strategic reason to pivot and compete with Dify**; there is strategic reason to **go deep on what Dify does not do** and make the message "GratiaMesh = OSS AI backend without vendor lock-in, 1 binary, 4 containers, automatic graph memory" crystal clear in README, docs, and talks.

---

## 9. One-line summary

> **Dify = WordPress of LLM apps (visual, no-code, paid multi-tenant SaaS).** **GratiaMesh = Rails of LLM backends (programmatic, code-first, pure OSS, strong opinion on persistence and multi-tenant in PG).** They do not compete head-on; they compete at adoption phase (fast MVP vs platform for 3+ years).

---

## 10. Comparative roadmap (Jun 2026 → next 12-24 months)

> Official Dify roadmap: `https://roadmap.dify.ai/en/roadmap` (powered by Featurebase). Verified status: 2 items **Planned** + 8 **In Progress** + 35 **Completed**. GratiaMesh roadmap: this analysis + `docs/GRAPH_MEMORY_PLAN.md` + `docs/RAG_ARCHITECTURES_ANALYSIS.md` + `docs/DUCKDB_OPPORTUNITIES.md` + `TODO.md`.

### 10.1 Dify roadmap — what is coming (status as of 2026-06-29)

**Planned (2) — future:**

| # | Item | Description | Votes | Implication for GratiaMesh |
|---|------|-------------|-------|------------------------------|
| P1 | **Skill Management** | "Extract business SOPs from agent prompts into centrally managed, versioned resources that any Agent can reuse. Edit once, apply everywhere." | 82 | Converges with your **admin-editable prompts** idea (T4.2-A in `GRAPH_MEMORY_PLAN.md`). If Dify ships first, **your differentiator is doing it open-source and programmatically** (not visual). |
| P2 | **Skill in Dify** | Workflow app capabilities exposed as **CLI** for external runtimes (Agent Runtime). | 64 | Converges with `gratiamesh-cli` (Apache-2.0, initial scaffold). Your CLI is already here; Dify is still planning. **You are 1-2 years ahead on CLI-first.** |

**In Progress (8) — already under construction:**

| # | Item | Original ETA | Tag | Implication for GratiaMesh |
|---|------|--------------|-----|------------------------------|
| IP1 | **Access control** (granular role + resource in workspace) | Dec 30, 2024 ⚠️ (18 months late) | Enterprise | Your T4.6+ already mentions granular RBAC per collection. **Do not compete here**: your target client is not enterprise-only. |
| IP2 | **Role management** | Dec 30, 2024 ⚠️ (18 months late) | Enterprise | Same analysis as IP1. |
| IP3 | **New Agent Node** | n/a | Community | Converges with your Eino ADK runtime (commit `847be13a`). Dify keeps improving Agent Node. **Your equivalent is declarative DAG in Go code**, not a canvas. |
| IP4 | **Dify CLI** | n/a | Community | See P2 above. **Your CLI already exists (v0.0+)**. |
| IP5 | **HITL IM Channel Integration** | n/a | Community | Human-in-the-loop on IM (Slack, Teams, etc.). Your `TODO.md` lacks it. **Real gap** if target client lives in corporate chat. |
| IP6 | **Subgraph expansion ability** | n/a | Community | Reusable sub-graphs. Dify builds it as a visual concept; you already have `compose.Graph` + `AgentTool` (sub-agents as tools in Eino). |
| IP7 | **App Multi-Environment Deployment** | n/a | Enterprise | Dev/Staging/Prod. Converges with `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`. **Not a priority for GratiaMesh OSS** (single-binary deploy is dogma). |
| IP8 | **Workflow Snippet** | n/a | Community | Reusable workflow snippets. Dify builds templates; you build a **Go example library** (more code, less visual). |

**Completed (35) — relevant to avoid duplicate work:**

Items already in product: **RAG 2.0 (pipeline orchestration)**, **MCP in Dify**, **Human-in-the-loop**, **File upload/transfer between nodes**, **Elif/Loop/doc-extractor node**, **Custom branding & UI**, **Workflow async execute**, **Version Control**, **Parallel Execution**, **Structured output support**...

> **Important note:** Dify has **2 Planned + 8 In Progress + 35 Completed = 45 public roadmap items**. **None of them is "automatic knowledge graph" or "entity extraction from chunks".** Your Phase 4 (graph memory + entity extraction + semantic search) **is not Dify's territory**.

### 10.2 GratiaMesh roadmap — what is coming (summary of approved plans)

**Q3 2026 (in progress) — Phase 4 graph memory (5-6 weeks):**

| Task | Status | Convergence with Dify |
|-------|--------|------------------------|
| T4.1 — Migration `00029_graph_text_extraction.sql` | 🟡 uncommitted | ❌ Dify does not have it |
| T4.2 — `internal/textgraphsvc/` (extractor + prompt template + JSON Schema) | 🟡 uncommitted | ❌ |
| T4.3 — Worker `ExtractEntitiesJob` + ingest wiring | ⬜ | ❌ |
| T4.4 — Embeddings on nodes + semantic search with RRF | ⬜ | ❌ |
| T4.5 — Endpoints `extraction-config` + `graph/render` | ⬜ | ❌ |
| T4.6 — UI `knowledge.astro` Graph view + Settings (Cytoscape.js) | ⬜ | ❌ |
| T4.7 — E2E tests + merge + docs | ⬜ | ❌ |

**Q3-Q4 2026 (planned) — DUCKDB Phase 1 (text-graph on Parquet/CSV in S3):**

| Task | Convergence with Dify |
|-------|------------------------|
| Migration `00029_parquet_knowledge.sql` | ❌ Dify does not index Parquet/CSV on S3 directly (KB ingest yes, not SQL) |
| `internal/duckdbsvc/` with `Engine` + `AttachS3` | ❌ |
| Tool `internal/tools/parquet_query.go` (sync, read-only) | ❌ |
| `source_type=parquet` and `csv-tabular` as valid types | ❌ |

**Q4 2026 — Documented but not started:**

- Generic text-to-SQL on warehouses (DUCKDB Phase 2) — `docs/DUCKDB_OPPORTUNITIES.md`
- Sandbox system (custom script runtime) — `docs/WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`
- Guardrails system — `docs/GUARDRAILS_RULES.md`
- HITL on IM — **real gap vs Dify IP5** (see §10.3)
- Linear workflows (no LLM) — same plan
- Computer use (Firecrawl, Tavily, Browserbase) — `TODO.md` L49

**No formal roadmap but mentioned:**

- **MCP two-way (server side)** — Dify has it (Completed). You have partial client. Real gap for Segment A (integrators).
- **Full CLI CRUD** — initial scaffold in `gratiamesh-cli/`. Ahead of Dify (still planning).
- **Granular RBAC** — Dify 18 months late. You have nothing on roadmap; low priority for your segment.
- **External vector store (Qdrant)** — TODO §Parity v1. Optional, not core.

### 10.3 Comparative roadmap table

| Future item | Dify status | GratiaMesh status | Who arrives first (estimate) | Who ships OSS |
|-------------|-------------|-------------------|-------------------------------|---------------------|
| **Entity extraction from chunks** | ❌ not on roadmap | 🟡 **T4.2-T4.3 in progress** | **GratiaMesh (6 month lead)** | GratiaMesh only |
| **Visualizable knowledge graph** | ❌ not on roadmap | 🟡 T4.6 (month 3) | **GratiaMesh** | GratiaMesh only |
| **Semantic search by entities** | ❌ not on roadmap | 🟡 T4.4 (month 4) | **GratiaMesh** | GratiaMesh only |
| **Admin-editable prompts** | 🟡 P1 (Skill Mgmt) Planned | 🟡 T4.6 Settings tab | Even; Dify visual, you programmatic | Dify NOT OSS; GratiaMesh yes |
| **CLI to invoke apps** | 🟡 P2 Planned (Skill in Dify) | ✅ **`gratiamesh-cli` exists** (scaffold) | **GratiaMesh (1-2 year lead)** | GratiaMesh only |
| **Reusable sub-graphs** | 🟡 IP6 In Progress | ✅ **AgentTool in Eino** (commit `847be13a`) | **GratiaMesh (12-18 month lead)** | GratiaMesh only |
| **MCP two-way** | ✅ Completed v1.6 | 🟡 partial client; server not on roadmap | **Dify (6-12 month lead)** | Dify OSS (limited) |
| **HITL on IM** | 🟡 IP5 In Progress | ❌ not on roadmap | **Dify (12+ month lead)** | Dify OSS |
| **Multi-Environment Deploy** | 🟡 IP7 In Progress | ❌ against dogma (single-binary) | Dify (but not your target) | Dify Enterprise |
| **Granular RBAC / Role mgmt** | 🟡 IP1+IP2 In Progress (18m late) | ❌ not on roadmap | **Dify (when delivered)** | Dify Enterprise |
| **Custom branding & UI** | ✅ Completed | ✅ astro brand configs | Tie | Both |
| **Workflow async execute** | ✅ Completed | ✅ (`background_jobs`) | Tie | Both |
| **Structured output support** | ✅ Completed | ✅ (JSON Schema in Bifrost) | Tie | Both |
| **Parallel Execution** | ✅ Completed | ✅ (`errgroup`) | Tie | Both |
| **App Version Control** | ✅ Completed | ❌ not on roadmap | Dify | Dify (limited OSS) |
| **Secure sandbox for user code** | ✅ (`dify-sandbox`) | ⬜ `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` | **Dify (already in product)** | Dify OSS |
| **Visual RAG 2.0 pipeline orchestration** | ✅ Completed | ❌ (no visual editor) | **Dify** (different category) | Dify OSS |
| **OLAP / SQL on Parquet/CSV** | ❌ not on roadmap | 🟡 DUCKDB Phase 1 (Q3-Q4 2026) | **GratiaMesh** | GratiaMesh only |
| **Text-to-SQL warehouses** | ❌ not on roadmap | 🟡 DUCKDB Phase 2 (Q4 2026) | **GratiaMesh** | GratiaMesh only |

### 10.4 Convergences (Dify ships → GratiaMesh should react)

1. **MCP two-way** (Dify Completed). **Medium risk.** If MCP becomes standard (Claude Desktop, Cursor, Windsurf adopt it), you fall behind without server-side. **Recommendation:** prioritize MCP server for Phase 4 (graph via MCP = 2-3 extra weeks; low cost). High strategic value for Segment A.

2. **Skill Management / editable prompts** (Dify Planned). **Low risk.** Dify builds visual; you already plan programmatic (T4.6 Settings). Advantage: you are OSS and can integrate more flexibly. **Recommendation:** ensure T4.6 explicitly covers "editable prompts", not only "extraction prompt"; add "system prompt per agent" in same UI.

3. **HITL IM** (Dify In Progress). **Real gap** if target client lives in Slack/Teams. **Recommendation:** score low for current target (on-prem integrators); do not build.

4. **Granular RBAC** (Dify In Progress, 18 months late). **Not a priority for GratiaMesh** (target is not enterprise with SSO+RBAC; Apache-2.0 lets integrators extend). **Recommendation:** do not invest; leave open space.

### 10.5 Divergences (Dify does not → GratiaMesh should deepen)

1. **Entity extraction + visualizable graph memory + semantic search by entities.** **GratiaMesh's most defensible unique asset.** Dify has it on no roadmap. Accelerate T4.1-T4.7.

2. **OLAP on Parquet/CSV in S3 + Text-to-SQL warehouses.** Dify lacks it. **Differentiator for Segment E (integrators with tabular data on S3).** Accelerate DUCKDB Phase 1 (Q3-Q4 2026) and Phase 2 (Q4 2026).

3. **Go monolith + embedded UI + distroless.** **Nobody in "low-code AI builder" has this** (Dify is Python+Next.js+13 containers; Flowise is Node+TS; Langflow is Python). **Strong message for CTOs/SREs.** Document and communicate actively.

4. **Operational CLI-first.** Dify barely plans it (Skill in Dify, IP4). You already have `gratiamesh-cli`. **Keep it alive, expand to full CRUD, publish brew/deb/rpm binaries.**

5. **100% Apache-2.0 + unrestricted OSS multi-tenant.** Dify OSS forbids multi-tenant (license). You allow it. **Definitive for integrators who want to offer SaaS to their clients.** Communicate in README, repo home, talks.

### 10.6 Opportunity risks (Dify does not, but someone will)

1. **LightRAG + KGGen + Microsoft GraphRAG** (Python OSS, different authors) occupy graph extraction space. **If GratiaMesh does not ship Phase 4, others will.** Accelerating T4.1-T4.7 shrinks exposure window to 6-12 months.

2. **Microsoft GraphRAG** (official Microsoft) gains enterprise traction. If Microsoft pushes it as "default" in Power Platform / Fabric / Azure AI Foundry, **further from your target (GratiaMesh OSS = not Azure).** Positioning: "same outcome, without Microsoft vendor lock-in."

3. **MCP ecosystem** moves fast. If Anthropic/Claude ships official "Knowledge Base MCP server", **the "extract entities and expose as MCP" space fills from above.** **Recommendation:** monitor; if it happens, expose Phase 4 graph as MCP server (T4.x extra, does not break timeline).

4. **"Agentic RAG" movement** (Dify blog Jan 2026) pushes whole industry. GratiaMesh is already there (Eino ReAct + DAG + ADK). **Recommendation:** document "agent chooses graph + vector + tool" as canonical example in Phase 4 README.

### 10.7 Strategy implications

| Decision | Impact |
|----------|---------|
| **Keep Phase 4 (graph memory) as Q3 2026 priority** | ✅ Real differentiator vs Dify. |
| **Accelerate MCP server-side (optional T4.8)** | ⚠️ If MCP becomes standard, cannot lag. 2-3 weeks work, high value. |
| **Build visual editor (drag-and-drop workflows)** | ❌ **NO.** Wrong category; Dify wins by 5+ years. Target is not PM citizen developer. |
| **Build app/template marketplace** | ❌ **NO.** Dify has it and it is defensive. Target is integrator wanting Go copy-paste examples. |
| **Accelerate OLAP / Text-to-SQL (DUCKDB)** | ✅ Differentiator for Segment E. Zero OSS competitor in category. |
| **Accelerate full CLI CRUD + brew/deb/rpm** | ✅ Operational differentiator. Dify still planning. |
| **Build HITL on IM** | ⬜ Low. Target does not ask. Dify ships first. |
| **Invest in RBAC/SSO** | ⬜ Low. OSS target does not need it; Dify Enterprise covers it. |
| **Secure sandbox for user code (Python/JS)** | 🟡 **Medium term.** `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` documented. 4-6 weeks, real value for Segment A. |

### 10.8 Comparative roadmap summary

> **Dify is strong in its lane (MCP, RBAC, multi-env, HITL) — all enterprise / low-code things that are NOT GratiaMesh's target.** GratiaMesh **is stronger in its lane (graph memory, OLAP on Parquet/CSV, operational CLI, Go monolith) — all backend platform things Dify does not even have on roadmap.** The **competitive window** is open **12-18 months** (Dify is not chasing it). After that, some opportunity risk (§10.6) may close it.
>
> **Operational recommendation:** execute Phase 4 + DUCKDB Phase 1 + full CLI in Q3-Q4 2026. Communicate "GratiaMesh = OSS AI backend without vendor lock-in, with automatic graph memory and OLAP on S3" in README, docs, and at least one talk / post. That is the defensible position.

---

## 11. Deep technical analysis (concepts that need detailed explanation)

This section breaks down piece by piece the most relevant technical concepts in the Dify stack, compared with GratiaMesh's current implementation and roadmap. It is not "what they have", but **how it works internally and what it implies for your stack**.

### 11.1 Dify Sandbox — secure execution of untrusted code

**What it is.** DifySandbox (`github.com/langgenius/dify-sandbox`, Apache-2.0 since July 2024) is a **secure runtime to execute arbitrary code** that end users write inside Code Nodes, Template Transform nodes, LLM nodes, and Tool Code Interpreters. It answers: **"what happens if a user sends `os.system('rm -rf /')`?"**

**How it works internally** (source: `dify.ai/blog/difysandbox-goes-open-source-secure-execution-of-code`):

| Layer | Technique | Detail |
|------|---------|---------|
| **System call filtering** | Seccomp (Linux) | Whitelist of allowed syscalls; any other → killed. Not blacklisting. |
| **File system isolation** | chroot-like | Process runs in a confined FS. Cannot read `/etc/passwd`, `/var/lib/...`, etc. |
| **Network isolation** | Dedicated network + Squid proxy (same `ssrf_proxy`) | Process reaches the network only via the proxy, which applies the SSRF whitelist. |
| **Permission isolation** | `setuid`/`setgid` at minimum | Runs as zero-privilege user. |
| **Supported languages** | Python 3 and Node.js | Dependencies pre-installed in the image; user does not install at runtime. |
| **Execution model** | Single-container multi-task | Same container handles thousands of runs; not "one container per task" (Docker-per-task overhead, which Dify explicitly rejects). |

**Why they do not use WebAssembly, Docker, or kernel extensions** (from the blog):

- **WASM**: limited; third-party deps hard to support.
- **Docker per task**: ~1-2s overhead per task; container escape risk.
- **Per-language sandbox packages** (Pyodide, etc.): one language only.
- **Kernel extensions** (gVisor, Firecracker): complex config; system privileges required.

**What Dify Sandbox does NOT do**:

- Does not prevent infinite loops (external timeout needed).
- Does not limit memory (external cgroup needed).
- Does not prevent cryptomining (CPU monitoring + alerting needed).
- Does not audit execution (structured logging with captured output needed).

**Proposal for GratiaMesh**:

Your `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` already documents the plan. This analysis adds **3 technical decisions** that were not explicit:

1. **Mechanism: NO Docker, NO Wasm, YES seccomp/chroot-like** — same as Dify. Concrete Go options:
   - **Option A (simpler)**: Go subprocess with `syscall.SysProcAttr{NoNewPrivileges: true, Pdeathsig: SIGKILL}` + `seccomp-tools` for BPF. Library `kelseyhightower/seccomp-go` (Apache-2.0) generates Go profiles. Orchestrate with `os/exec` + `seccomp`. Advantage: 100% Go, no extra runtimes.
   - **Option B (more secure)**: gVisor (Google, Apache-2.0) on Kubernetes. More secure but needs K8s.
   - **Option C (rejected)**: Docker per task. Same problem Dify rejects.

2. **Language: start with Python (subprocess) + Go (inline)**. Python for data-scientist target; Go inline because native. **No Node.js in V1** — Python covers it; two runtimes is extra work.

3. **Audit: capture stdout/stderr to `background_jobs`** (mechanism exists). Each run records `user_id`, `tool_id`, code, output, latency, exit_code. Enterprise audit trail.

**Effort**: 4-6 weeks. Base plan exists; this refines decisions.

---

### 11.2 SSRF Proxy (Squid) — `ubuntu/squid` as outbound filter

**What it is.** Dify runs an `ssrf_proxy` (Squid 5, `ubuntu/squid:latest`) between all Dify components and the outside world. **Any outbound HTTP** from a Code node, Tool node, image download, knowledge URL fetch, etc. goes through this proxy.

**Why it exists** (source: `github.com/langgenius/dify/issues/25801`, `docs.dify.ai/en/self-host/deploy/configuration/environments`):

- An end user can put an arbitrary URL in a tool. Without a filter, could request `http://169.254.169.254/latest/meta-data/iam/security-credentials/` (cloud metadata) and steal IAM credentials.
- A Code node can call `requests.get("http://localhost:5432/")` to attack the database.
- A knowledge URL fetch can be used for SSRF internal port scanning.

**What rules Squid applies** (default):

- Deny `localhost`, `127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16` (link-local / metadata / RFC1918).
- Deny other private ranges per config.
- Allow what the admin explicitly permits via whitelist.
- Structured logging per request (ends up in Docker logs).

**What it is NOT**:

- Not a WAF (does not filter payloads, only destinations).
- Not a reverse proxy (not reachable from outside).
- Not a TLS terminator (transparent, forward proxy only).

**Does it make sense for GratiaMesh?**

**Short answer: NOT directly, YES in some specific cases.**

| GratiaMesh use case | SSRF proxy? | Rationale |
|--------------------------|--------------|---------------|
| **User code node (sandbox)** | ✅ YES | User code can call `requests.get("http://internal-stripe")`. Same risk as Dify. Use same Squid. |
| **Knowledge URL fetch** (web sources) | ✅ YES | Admin configures one URL (`https://docs.company.com`) and a user can supply another via mutation. Medium risk. |
| **Generic HTTP tool** (`tool_type=http`) | ✅ YES | Same risk. |
| **Bifrost LLM calls** | ❌ NO | Bifrost is internal, not user-controlled. No SSRF filter needed. |
| **SeaweedFS S3 calls** | ❌ NO | Same. Fixed endpoint in config. |
| **Tika extraction** | ❌ NO | Tika receives internal paths, not arbitrary URLs. |
| **External MCP server tool** | ⚠️ EVALUATE | If MCP server is on private network, NO. If external, YES (outbound). |

**Implementation**: Do NOT add Squid as a global sidecar (unnecessary overhead). Enable **only when** user code or an HTTP tool runs. Same Dify `ssrf_proxy` image, connected only to the sandbox network.

**Effort**: 1 week if you reuse Dify's image (OSS Apache-2.0). Document in `WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md`.

---

### 11.3 Chunking strategies in Dify — technical analysis

Dify offers two main chunking modes (`docs.dify.ai/en/cloud/use-dify/knowledge/create-knowledge/chunking-and-cleaning-text`):

#### Mode 1: General

- **How**: document split into **uniform-size** chunks by delimiter and max chunk length.
- **Parameters**: delimiter (`\n\n`, `\n`, custom), max length (chars), **chunk overlap** (overlapping chars between adjacent chunks to preserve context).
- **Optional pre-processing**: strip URLs/emails, normalize whitespace.
- **When**: simple content, FAQs, glossaries, short self-contained documents.

#### Mode 2: Parent-child

- **How**: two chunk levels. **Child chunks** (small, for retrieval) and **parent chunks** (large, to return to the LLM).
- **Parent mode**: two sub-modes:
  - **Paragraph**: parent split by paragraphs/sections (good for long manuals with independent sections).
  - **Full Doc**: parent is the entire document (good for short cohesive documents, limited to 10,000 tokens).
- **When**: dense documents (technical manuals, papers) where the match must be precise but the LLM needs broad context.

#### Mode 3: Q&A (mentioned in original doc, discontinued today)

- **How**: document treated as question-answer pairs using an LLM that extracts Q&A from text.
- **Status**: deprecated in v1.x, replaced by Parent-child.

**What GratiaMesh has today** (current commit on main):

- **`internal/extraction/` chunker 800/100** — simple implementation: fixed 800 chars with 100 chars overlap, split on sentences.
- **No** Parent-child, Q&A, or configurable pre-processing.
- **No** cleanup pre-processing (URLs, emails).

**Concrete proposal for GratiaMesh** (4-6 weeks, prioritized):

| Task | Effort | Value | Plan |
|-------|---------|-------|------|
| **Cleanup pre-processing** (URLs, emails, whitespace) | 2-3 days | medium | T-extra-1 — Add `extraction/cleaner.go` with configurable regex |
| **Per-knowledge chunker config** (not global) | 3-5 days | medium | T-extra-2 — `knowledge.chunk_strategy` enum: `fixed`, `recursive`, `paragraph`, `parent_child` |
| **Recursive chunker** (LangChain-style: `\n\n` → `\n` → `.` → space) | 1 week | high | T-extra-3 — Replace `chunker 800/100` with recursive algorithm (LangChain RecursiveCharacterTextSplitter port to Go) |
| **Parent-child chunking** | 1.5 weeks | high | T-extra-4 — New `knowledge_chunks_parent` table; embeddings on child only; on retrieve return parent |
| **Q&A mode** (deprecated in Dify) | 0 | low | Do NOT — Dify discontinued due to low quality |
| **Chunk preview in admin** | 2-3 days | medium | T-extra-5 — UI `/knowledge/{id} → Content tab` with preview + manual edit |
| **Chunk metadata** (heading path, page number, source offset) | 1 week | high | T-extra-6 — Add columns `heading_path TEXT[]`, `page_no INT`, `char_offset INT` on chunks table; improves citation |

**Recommended decision**: start with T-extra-1 + T-extra-3 + T-extra-6 (4-5 weeks). Defer T-extra-4 (Parent-child) to Phase 5 if Phase 4 works well. Dify discontinued Q&A mode; do not follow that path.

**Strategic reasoning**: Parent-child is the only thing Dify has that you do not. But Parent-child adds complexity (two tables, two-level retrieval, duplicate embeddings). If your target is dense documents (papers, technical manuals), it is worth it. For FAQs or short documents, fixed/recursive covers 80% of cases.

---

### 11.4 App Version Control — concept and how to apply it

**What Dify does** (source: `docs.dify.ai/en/cloud/use-dify/build/version-control`):

- Each Chatflow or Workflow app has **Current Draft** (where you edit), **Latest Version** (what users see), and **Previous Versions** history with name + release notes.
- Workflow: draft → publish → live → iterate on new draft → publish → live...
- Per-version actions: name, edit info, delete (except draft and live), **restore** (loads a historic version into draft).
- Chatflow/Workflow apps only. NOT agents (Dify does not do this for agents yet).

**For GratiaMesh** — what is the equivalent?

| Dify concept | GratiaMesh equivalent | Proposed implementation |
|--------------|---------------------------|-----------------------------|
| **App (workflow)** | Agent | `agents` table has one row per agent; you need history |
| **Current Draft** | Agent "working copy" | Field `agents.is_draft` or `agents.status` enum: `draft`, `live`, `archived` |
| **Latest Version** | "Live copy" | Same `status` |
| **Previous Versions** | History | New table `agent_versions(agent_id, version, name, release_notes, config_snapshot JSONB, created_at, created_by, is_archived)` |
| **Publish** | Admin action | `POST /api/v1/agents/{id}/publish` → snapshot to live |
| **Restore** | Admin action | `POST /api/v1/agents/{id}/restore/{version}` → load config_snapshot into draft |
| **Name + release notes** | Metadata | Columns on `agent_versions` |

**Is it worth it?** **Yes, in V2 of agent management** (not V1). Reasons:

1. **Audit**: knowing "which agent config ran on 2026-06-30 at 14:23" requires an immutable snapshot. Without versioning, you cannot reproduce a result.
2. **Rollback**: in production, if you publish an agent with a bad prompt, you need to revert in 30 seconds, not 30 minutes editing JSON.
3. **Compliance**: SOC2/ISO27001 requires change management with who-changed-what history. Versioning is the native answer.
4. **Dify has it, you do not** — another gap in "enterprise-grade" your target expects.

**Effort**: 2-3 weeks. Migration `00030_agent_versioning.sql` + endpoints + UI on `agents.astro` with Draft/Live/History tabs.

**Recommendation**: add as **research in TODO.md** with medium priority; do not start implementation until Phase 4 graph memory is done.

---

### 11.5 Citation/Attribution, Parent-child retrieval, Retrieval testing tool

**Citation/attribution** (Dify blog "Dify.AI's New Dataset Feature Enhancements: Citations and Attributions"):

- Each chunk returned to the LLM includes metadata: `document_id`, `segment_id`, `position`, `score`, `content`.
- In the generated response, the LLM includes `[1]`, `[2]` references the user can click to see the original chunk.
- This answers "the LLM told me X — where did it come from?"

**What GratiaMesh has**: ❌ **Nothing**. Chunks go to the LLM without metadata visible to the end user. The agent cites from memory.

**Proposal**: add `citations JSONB` on `chat_messages_enhanced` (migration 00026 already anticipated this — verify if implemented). If not, 1-2 weeks (migration + endpoint + UI on `chat.astro` with citation rendering).

---

**Parent-child retrieval** (explained in §11.3 Mode 2): concept already described. Effort and strategic decision above.

---

**Retrieval testing tool** (source: `docs.dify.ai/en/use-dify/knowledge/test-retrieval`):

- Page `/knowledge/{id}/retrieval-test` where admin writes a query and simulates retrieval **before** spending an LLM call.
- Shows top-K chunks returned, their scores, and the query embedding generated.
- Adjust retrieval settings live (vector weight, BM25 weight, top-K) and see the effect immediately.
- Log of all tested queries in `retrieval_test_records`.

**What GratiaMesh has**: ❌ **Nothing comparable**. Your `internal/metrics/rag.go` (commit `a60bcba0`) has `precision@k` and programmatic eval helpers, but no testing UI.

**Proposal**: add `/knowledge/{id}/retrieval-test` with similar UX. **Highest-value admin feature** without spending tokens. 1-2 weeks.

**Combined effort for 11.5**: 4-6 weeks (citations + retrieval-test UI). Parent-child is extra (already estimated in §11.3).

---

### 11.6 Agentic RAG — why Dify wins and what GratiaMesh lacks

**What Dify does exactly** (source: `dify.ai/blog/agentic-rag-smarter-retrieval-with-autonomous-reasoning`, January 2026):

Dify defines "Agentic RAG" as retrieval **inside an agent reasoning loop**, not one-shot preprocessing. Components:

1. **Intent Analysis**: agent interprets the query, extracts key concepts, infers search goal.
2. **Tool Selection & Query Construction**: agent picks tool (vector search, hybrid, keyword, web) and builds an optimized query for that tool.
3. **Source/Collection Selection**: with multiple knowledge bases, agent picks which using metadata, schema, or prior experience.
4. **Query Execution**: runs retrieval with the chosen tool.
5. **Evaluation Loop**: agent judges chunk quality. If insufficient, refines query, switches tool, or falls back (e.g. web search). Loop until satisfactory or N iterations.
6. **Grounded Answer Generation**: generates answer only when evidence is strong.

**Compared with traditional (one-shot) RAG**: the agent can iterate, improving grounding on multi-step or ambiguous queries.

**What GratiaMesh has**:

- ✅ Eino ADK runtime (commit `847be13a`) with DAG, ReAct, Function Calling.
- ✅ `RAG middleware` (`adk_rag.go`) with `rag_mode`.
- ✅ Router agent delegating to RAG agents (commit `847be13a`).
- ✅ Vector + lexical retrieval with RRF (HNSW + pg_trgm).
- ✅ Semantic entity search tool (T4.4 roadmap).
- ❌ **Retrieval evaluation loop**: agent does not judge chunk quality and refine.
- ❌ **Dynamic multi-tool selection**: agent can use vector OR lexical, but does not choose between them per query.
- ❌ **Cross-collection selection**: with 5 knowledge bases, agent does not pick which to use; you configure it.
- ❌ **Iterative refinement**: agent does one retrieval and stops.

**What GratiaMesh lacks for parity with Dify Agentic RAG**:

| Feature | Effort | Value |
|---------|--------|-------|
| **Evaluation loop** ("are these chunks sufficient?") | 2-3 weeks | high |
| **Query refinement** (rewrite on bad results) | 1-2 weeks | high |
| **Multi-tool selection** (vector vs lexical vs graph) | 2-3 weeks | medium (requires T4.4) |
| **Cross-collection agent** (pick which KB) | 2-3 weeks | medium |
| **Iteration limits + early-stop** | 1 week | low |
| **Quality metrics** (p@k, nDCG, recall per retrieval) | 1-2 weeks | high (you already have precision@k) |

**Total effort**: 8-14 weeks (Q1 2027 if you start Q4 2026). **Can run in parallel with Phase 4 + DUCKDB.**

**Strategic recommendation**: do NOT ship "Agentic RAG v1" as an isolated feature. Build as **incremental improvements** on the existing pipeline:

1. T4.4 (graph embeddings) enables multi-tool (vector + graph).
2. T-extra-7 (retrieval evaluation loop) is Q1 2027.
3. T-extra-8 (query refinement) is Q1 2027.

**Verdict**: Dify has better visual ergonomics for Agentic RAG (Agent Node UI). You have a better technical base (declarative DAG in Go). The gap closes in 1-2 quarters of work; not a critical missing feature.

---

### 11.7 Dify RBAC + comparison with Keycloak

**Dify has 5 roles** (Cloud Pro/Team): Owner, Admin, Editor, Normal, Dataset Operator. Roadmap (IP1+IP2 on `roadmap.dify.ai`) is **18 months late** on "granular per-resource access control" (resource = specific knowledge, app, tool). Current state: global roles, not resource-scoped.

**Keycloak** (what you already use on `pstd.ayto-demo.es` per your DEMO project):

- **RBAC** built-in: realm roles, client roles, groups, composite roles.
- **ABAC** (Attribute-Based) since 26.2 with Fine-Grained Admin Permissions V2.
- **Authorization Services**: policy-based rules combining roles + attributes (resource owner, group membership, time of day, IP).
- **UMA 2.0**: owner-driven access (each user controls access to their resources).

**Comparison**:

| Capability | Dify 2026 | Keycloak 26.2 | GratiaMesh 2026 |
|-----------|-----------|---------------|-----------------|
| **Global roles** | ✅ 5 roles | ✅ unlimited | ✅ 2 (admin/user) |
| **Resource-scoped RBAC** | 🟡 In Progress (18m late) | ✅ via Authorization Services | ❌ not planned |
| **ABAC** | ❌ | ✅ V2 (May 2025) | ❌ |
| **Policy-based** | ❌ | ✅ | ❌ |
| **Multi-realm / multi-tenant** | ✅ (Enterprise, multi-workspace) | ✅ (realms) | ✅ (multi-tenant in PG row-level) |
| **OAuth/OIDC** | ✅ | ✅ (core) | ❌ (not in OSS) |
| **SAML** | 🟡 Enterprise | ✅ | ❌ |
| **LDAP/AD federation** | 🟡 Enterprise | ✅ | ❌ |

**What should GratiaMesh do?**

Three options by effort/value:

| Option | Effort | Value | For whom |
|--------|---------|-------|------------|
| **A. In-house granular RBAC** (`gratia_role_permissions` table, check middleware) | 3-4 weeks | medium | Target that does not want Keycloak |
| **B. Keycloak/Auth0/Okta integration via OIDC** | 2-3 weeks | high | Enterprise target (already has Keycloak for other reasons) |
| **C. Both** (in-house RBAC + optional OIDC) | 5-7 weeks | very high | Enterprise target + flexibility |

**Recommendation**: start with **B (OIDC)**, not A. Reason: you have a target (Demo, Grupo Aguas) that likely has Keycloak. OIDC opens enterprise without rewriting auth. In-house RBAC can come later.

**Effort B**: 2-3 weeks. Migration `00031_oidc_providers.sql` + OIDC middleware + UI at `/admin/oidc` with per-workspace config. Similar effort to login audit.

**Limitation**: OIDC alone does not give ABAC. If the client asks "this user may only see apps in their group during business hours", you need Keycloak Authorization Services. That is a second layer.

**When**: add as priority research in `TODO.md` (enterprise target).

---

### 11.8 Compliance — SOC2 / ISO27001 — what it implies

**What SOC2 is** (Service Organization Control 2):
- Audit of 5 Trust Services Criteria: Security, Availability, Processing Integrity, Confidentiality, Privacy.
- Process: implement controls → hire auditor (Big 4 or similar) → wait 3-12 months → certificate.
- Cost: $30k-$200k for a small company; more for enterprise.
- Annual renewal.

**What ISO27001 is**:
- International standard for Information Security Management System (ISMS).
- Process: gap analysis → implement ISMS → stage 1 + 2 audit → certificate.
- Cost: $50k-$300k+ depending on size.
- Renewal every 3 years with annual surveillance audits.

**What Dify has**: SOC2 Type II on Cloud plans (covers SaaS, not code). OSS code is not certified because each self-hosted instance is separate.

**What GratiaMesh has**: ❌ **Nothing certified**. Apache-2.0 without formal certification. Enterprise target (Grupo Aguas, banks, gov) typically asks for some certification.

**Should GratiaMesh get certified?**

**Answer: NOT directly (costs millions), but YES facilitate certification for the integrator** who deploys.

**Concrete actions you CAN take now** (without formal certification):

| Action | Effort | Value |
|--------|--------|-------|
| **Document security controls** in `SECURITY.md` | 1 week | medium |
| **Public threat model** (STRIDE-style) | 1-2 weeks | high |
| **Structured audit log** for critical operations | ✅ you already have (login audit) | — |
| **Encryption at rest** (PostgreSQL TDE or filesystem) | 2-3 weeks | high |
| **TLS 1.3 enforced** + configurable certificates | 1 week | high |
| **Secret rotation** (Bifrost API keys, JWT secret, DB passwords) | 1 week | high |
| **Automated dependency scanning** (Trivy in Makefile) | ✅ you already have | — |
| **SBOM** (Software Bill of Materials) generated in CI | 1 week | high |
| **Annual penetration test** by third party | external | high |
| **Compliance evidence collection** (Vanta, Drata, Comp AI) | 1 week setup | high |
| **GDPR compliance** (DPA, data export, right to delete) | 2-3 weeks | high (already compliant by design) |
| **SOC2** (implement controls + auditor) | 6-12 months | very high but $ |
| **ISO27001** (ISMS + auditor) | 6-12 months | very high but $ |

**Comp AI** (`trycomp.ai`) is OSS Apache-2.0 to automate SOC2/ISO27001 evidence. You could integrate it.

**Recommendation**:
1. Short term (1-2 months): SECURITY.md, threat model, SBOM, secret rotation.
2. Medium term (Q4 2026): encryption at rest, formal GDPR compliance, OIDC for enterprise.
3. Long term (2027+): if integrators ask for SOC2, certify through a partner (not as GratiaMesh OSS, but as a service).

**When**: add as **priority research in TODO.md**.

---

### 11.9 Tool ecosystems — what Dify has and what GratiaMesh needs

**Dify has 50+ built-in tools** (source: `github.com/langgenius/dify` README). Categories:

| Category | Dify tools | Your status (Jun 2026) | Gap |
|-----------|-----------|----------------------|--------|
| **Web search** | Google Search, Tavily, SerpAPI, Bing, DuckDuckGo, Serper, Brave Search | ❌ none | **CRITICAL** |
| **Generic HTTP/API** | HTTP Request (OAuth2, Bearer, etc.) | ✅ `tool_type=http` | Covered |
| **Productivity** | Slack, Notion, Confluence, Jira, Asana, Trello, Linear, Monday, ClickUp, Lark, DingTalk | ❌ none | Medium |
| **Communication** | Twilio (SMS), SendGrid/Mailgun/Resend (email), Discord, Telegram, WhatsApp Business | ❌ none | Medium |
| **Cloud** | AWS (Lambda, S3, SES, SNS, SQS), Azure (Blob, Functions, OpenAI), GCP (Storage, Functions) | 🟡 partial (storage already) | Medium |
| **Code/Dev** | GitHub, GitLab, Bitbucket | 🟡 partial via knowledge sources | Low |
| **Data** | PostgreSQL, MySQL, SQL Server, MongoDB, Notion DB, Airtable, Supabase | 🟡 `datasources` covers Postgres | Medium |
| **Math/Science** | WolframAlpha, Calculator | ❌ | Low |
| **Media** | DALL-E, Stable Diffusion, Midjourney, Flux, Suno, Replicate (various) | ❌ | Medium |
| **Search engines** | Brave Search, Tavily, Exa, Kagi | ❌ | Low |
| **Custom HTTP/Webhook** | Yes | ✅ | Covered |
| **MCP** | Yes (Two-way) | 🟡 client | Partially covered |

**Critical gap to close first** (by real demand, not to hit 50 tools):

1. **Google Search or Tavily** (web search) — without this, an agent cannot answer "what is the weather today". **1 week** per integration.
2. **SendGrid or Resend (email)** — for support flows that notify the customer. **1 week**.
3. **Slack or Teams** — for HITL (human-in-the-loop). **2 weeks** per integration + webhooks.
4. **GitHub API** — for developers. **1 week** (you already have Git as knowledge source; only API calls).
5. **Generic S3** (not only SeaweedFS) — for integrators on AWS. **1 week**.

**Total**: 6-8 weeks to cover 80% of enterprise demand. Without this, a GratiaMesh agent is "query your knowledge and nothing else".

**Recommendation**: prioritize 1-2 (Google Search + SendGrid) in Q3 2026, 3-5 (Slack, GitHub, S3) in Q4 2026. Rest waits for 2027.

**When**: add as **research in TODO.md** with high priority.

---

### 11.10 Final matrix — what to do with each user point

| User point | Section | Action in GratiaMesh | TODO.md research |
|-------------------|---------|---------------------|------------------------|
| Detail Dify Sandbox | 11.1 | 4-6 wk Q1 2027 | No (already documented in WORKFLOWS_SANDBOX) |
| Explain ubuntu/squid SSRF | 11.2 | 1 wk in sandbox V1 | No |
| Dify chunking strategies | 11.3 | 4-5 wk Q4 2026 | **Yes — recursive chunker + parent-child** |
| Agent versioning | 11.4 | 2-3 wk Q1 2027 | **Yes — agent versioning research** |
| GratiaMesh MCP server | §10.4 | 2-3 wk Q4 2026 | **Yes — MCP server research** |
| Public marketplace for agents/tools/knowledges | 11.11 (new) | n/a | **Yes — marketplace research** |
| Multi-tenant/workspaces enterprise | 11.12 (new) | depends | **Yes — multi-tenant research** |
| RBAC + Keycloak (OIDC) | 11.7 | 2-3 wk OIDC, 3-4 wk RBAC | **Yes — RBAC + Keycloak research** |
| SOC2 / ISO27001 | 11.8 | short term 1-2 months | **Yes — compliance research** |
| Other vector store providers | 11.13 (new) | depends | **Yes — vector store providers research** |
| Citation/attribution | 11.5 | 1-2 wk | No (covered by 11.13) |
| Parent-child retrieval | 11.3, 11.5 | 1.5 wk | Yes (same) |
| Retrieval testing tool | 11.5 | 1-2 wk | No (together with citation) |
| Agentic RAG — what is missing | 11.6 | 8-14 wk Q1-Q2 2027 | No (covered by Phase 4 + extras) |
| Tool ecosystems | 11.9 | 6-8 wk Q3-Q4 2026 | **Yes — tool ecosystem research** |

**When**: the 9 "Yes — research" items go to `TODO.md` with explicit priority.

---

### 11.11 Public marketplace for agents/tools/knowledges — analysis

**What Dify has**: web marketplace with 100+ apps/workflows/templates, open contribution, optional monetization. Defensive: more users, more content, more lock-in.

**What GratiaMesh needs**: the equivalent for your OSS model. Three options:

| Option | Effort | Value | Apache-2.0 compatible |
|--------|---------|-------|---------------------------|
| **A. Separate `gratiamesh-marketplace` repo** (like n8n-templates) | 1 week (repo + README) + curation | medium | ✅ |
| **B. Catalog on docs.gratiamesh.com** (Dify marketplace web style) | 4-6 weeks (web + auth + upload) | high | ✅ |
| **C. Reuse GitHub as marketplace** (each agent in its repo, `gratiamesh-cli install owner/repo`) | 2-3 weeks (CLI exists, add install) | high | ✅ |

**Recommendation**: **C (GitHub-as-marketplace)**. Reason:
- Reuses stars, forks, issues, code review GitHub already provides.
- You do not need to maintain hosting infrastructure.
- 100% compatible with Apache-2.0 (convention only).
- Community can contribute without asking permission.
- CLI is already there to wire it.

**Effort**: 2-3 weeks. `gratiamesh marketplace install <github-url>` + `gratiamesh marketplace publish` + example repo with `gratiamesh.yaml` manifest.

**When**: add as **research in TODO.md**.

---

### 11.12 Multi-tenant / Workspaces — analysis

**What Dify Enterprise has**: multiple isolated workspaces, each with its apps, users, knowledge. Single workspace on OSS (forbidden by license).

**What GratiaMesh has**: multi-tenant at PostgreSQL row-level security level (each `knowledge` has `owner_id`, each `user` belongs to a tenant). But no explicit "workspace" entity.

**Conceptual difference**:

- **Multi-tenant** (what you have): one `user` can belong to N tenants; each `knowledge/agent` is tied to a tenant via `owner_id`. Data isolated by `WHERE tenant_id = X` on each query.
- **Workspace** (what Dify has): a workspace is a "wrapper" holding apps, knowledges, users, tools. Explicit namespace. You can have 1 or N workspaces, each with its billing, SSO, branding.

**Do you need an explicit Workspace?** Depends on your SaaS model:

| If you sell... | You need... |
|--------------|--------------|
| To an integrator running one instance per client | ❌ PG multi-tenant is enough |
| To multi-customer SaaS (many clients on one instance) | ✅ Explicit workspace (billing, branding isolation) |
| Hybrid (some self-hosted, some SaaS) | ✅ Explicit workspace |

**Recommendation**: do NOT build now. Reason: current Apache-2.0 + PG row-level multi-tenant is enough for your target (integrators with one instance per client). If you later offer managed SaaS, then yes.

**Effort if you did**: 4-6 weeks. Migration + endpoint + UI.

**When**: add as **research in TODO.md** with low priority.

---

### 11.13 Other vector store providers — analysis

**What Dify supports**: 9 vector stores (Weaviate, Qdrant, Milvus, PGVector, OceanBase, Cassandra, Elasticsearch, OpenSearch, Chroma, others).

**What GratiaMesh supports**: pgvector only.

**When does it matter?**

| Case | pgvector only | Multiple providers |
|------|---------------|---------------------|
| < 1M vectors, < 10GB | ✅ enough | over-engineering |
| 1M-10M vectors | 🟡 pgvector works, HNSW tuning | useful |
| > 10M vectors or ultra-low latency | ❌ pgvector struggles | Qdrant/Milvus win |
| Multi-tenant with cost isolation | 🟡 | useful |
| Managed vector store (Pinecone, Weaviate Cloud) | 🟡 | useful |

**Providers to evaluate** (Jun 2026):

| Provider | Type | License | Why consider it |
|----------|------|---------|----------------------|
| **Qdrant** | OSS self-hosted | Apache-2.0 | Better than pgvector at scale. Rust, fast. Managed Cloud available. |
| **Milvus** | OSS self-hosted | Apache-2.0 | Scales to billions of vectors. More complex to operate. |
| **Weaviate** | OSS self-hosted | BSD-3 | Dify default. Official Go client. |
| **Chroma** | OSS self-hosted | Apache-2.0 | Simple, embeddable. Good DX. Does not scale as far. |
| **Pinecone** | SaaS only | proprietary | Does not fit OSS principle. |
| **Vespa** | OSS | Apache-2.0 | Full search engine. Steep learning curve. |
| **LanceDB** | OSS embedded | Apache-2.0 | Recent; interesting for embedded. |
| **OpenSearch k-NN** | OSS | Apache-2.0 | If you already use OpenSearch for something else. |

**What Dify does not support but you have as advantage**:

- **In-process DuckDB** (`docs/DUCKDB_OPPORTUNITIES.md`) — not a vector store but an adjacent OLAP layer Dify does NOT have.
- **Your graph in PG** (Phase 4) — vector + graph in one datastore, no network hop.

**Recommendation**:
1. **Short term**: do NOT add providers. pgvector covers 90%.
2. **Medium term** (if demand appears): Qdrant first (best balance OSS + scale + DX + Go client). Weaviate second (if client asks).
3. **Long term**: keep pgvector default; allow per-knowledge override via `knowledge.vector_store` enum.

**Effort to add Qdrant**: 2-3 weeks (Go driver, parallel repo, `BuildRetriever` with switch).

**When**: add as **research in TODO.md** with medium priority.

---

### 11.14 Reranker — why GratiaMesh is not "green" yet

**What a reranker is** (reminder). In a RAG pipeline:

```
[Query]
   ↓
[Vector search top-50]   ← high recall, low precision
[Lexical BM25 search top-50] ← high recall, low precision
   ↓
[RRF fusion] → top-50 candidates
   ↓
[Cross-encoder reranker] → final top-5 with needle precision
   ↓
[LLM]
```

The reranker (cross-encoder such as Cohere `/v1/rerank`, ColBERT, Jina, BGE-reranker) **re-scores each candidate document against the query** using a model that sees both at once (not precomputed embeddings). It is **the step that most increases RAG precision** (at the cost of +200-400 ms latency and API cost).

**Actual GratiaMesh status** (Jun 2026):

| Layer | Status | Detail |
|------|--------|---------|
| **`Reranker` interface** | ✅ implemented | `gratia-backend/internal/retrieval/reranker.go` defines `type Reranker interface { Rerank(ctx, query, docs, topN) ([]Scored, error) }` |
| **`NoopReranker`** | ✅ implemented | returns docs as-is (truncates to topN). Tests cover 3 cases (truncate, return all, topN ≤ 0) |
| **`CohereReranker`** | ✅ implemented | `gratia-backend/internal/llmgateway/reranker_cohere.go` with `NewCohereRerankerFromEnv()` and `NewCohereRerankerForTest()`. When `COHERE_API_KEY` is missing, returns `NoopReranker{}` |
| **Cohere tests** | ✅ 5 tests | no-key fallback, request/response roundtrip with httptest, 401, empty docs, malformed JSON |
| **Metrics** | ✅ | `rag_reranker_requests_total`, `rag_reranker_errors_total`, `rag_reranker_degraded_total` on `/metrics` |
| **Wiring in `BuildRetriever`** | 🟡 **NOT DONE** | `EinoHybridRetriever` in `internal/retrieval/eino_adapter.go` has `reranker Reranker` but default `nil` |
| **Widened candidate pool** | 🟡 **NOT DONE** | Today top-20 → rerank → top-5. Should be top-50 → rerank → top-5 per `RAG_ARCHITECTURES_ANALYSIS.md` |
| **Other providers** (Jina, BGE-reranker, local ColBERT) | ❌ not implemented | |

**Why it is not green** (priority order):

1. **Scope decision**: Phase 2 (commit `a60bcba0`) delivered "stub + metrics + precision@k helpers", leaving wiring for Phase 3. Explicit and conscious — PR documents the TODO.
2. **`BuildRetriever` dependency**: wiring requires refactoring `internal/retrieval/eino_adapter.go` so `New(...)` accepts optional `Reranker` and uses it only when set. 30-50 lines + tests, but must decide where it is set (global, per-agent, per-knowledge). Design decision required.
3. **Regression risk**: wiring changes retrieval behavior. If wrong, can degrade RAG quality instead of improving it. Team deferred until precision@k metrics can measure impact.
4. **Cost**: Cohere reranker costs money. Without wiring, unclear if worth it. Metric `rag_reranker_degraded_total` can measure fallback.

**How to close the gap** (3-5 days, once approved):

1. **Design decision**: `Reranker` per-agent, per-knowledge, or global?
2. **Refactor `eino_adapter.go`**: add `WithReranker(r Reranker) Option`; when set, widen pool to `min(topK*5, 100)`, call `Rerank(ctx, q, candidates, topK)`, return result.
3. **E2E test with precision@k**: retrieval with Cohere reranker vs without. Threshold: reranker must improve precision@5 ≥ 10% on test set.
4. **Wire in `BuildRetriever` (server startup)**: read `COHERE_API_KEY` from env; if present → `NewCohereRerankerFromEnv()` → inject into retriever. If not, `nil` → current behavior.
5. **Document in README** that reranker is opt-in via env var.

**When**: after merging `feat/rag-fase2-adk-streaming` to `main`, open PR `feat/reranker-wiring` with the 5 points. Effort: 3-5 days.

**Verdict**: the short answer: **"GratiaMesh has the reranker at 70% — the stub works, tests pass, metrics are there, but wiring in the main retrieval flow is not done yet"**. Explicit, known gap. Not a bug; planned feature.

---

## 12. Revised strategic matrix — what each item means for GratiaMesh

| Item | Status | Next step |
|-------|--------|--------------|
| **Dify Sandbox** | documented | Implement V1 (4-6 wk Q1 2027) |
| **SSRF Proxy** | documented | Include in sandbox V1 (1 wk extra) |
| **Chunking strategies** | T-extra-1 to T-extra-6 | Q4 2026 (4-5 wk) |
| **Agent versioning** | research | 2-3 wk Q1 2027 |
| **MCP server** | research | 2-3 wk Q4 2026 |
| **Public marketplace** | research (option C) | 2-3 wk Q1 2027 |
| **Multi-tenant / workspaces** | implicit in PG multi-tenant | build if future SaaS |
| **RBAC + Keycloak (OIDC)** | research | OIDC 2-3 wk Q4 2026 |
| **SOC2 / ISO27001** | research | short term 1-2 months + medium term 6-12 months |
| **Vector store providers** | research | Qdrant 2-3 wk if demand appears |
| **Citation/attribution** | partial | 1-2 wk Q4 2026 |
| **Parent-child retrieval** | not started | 1.5 wk Q4 2026 (with chunker) |
| **Retrieval testing tool** | not started | 1-2 wk Q4 2026 |
| **Agentic RAG** | partial (Eino ADK) | 8-14 wk Q1-Q2 2027 |
| **Tools ecosystems** | research | 6-8 wk Q3-Q4 2026 |

**When** all these items land in `TODO.md` with explicit priority is detailed in the next section.

---

## 13. Sources and references

- `https://github.com/langgenius/dify` (147k stars, 1,364 contributors, 11,378 commits, 165 releases, v1.15.0)
- `https://dify.ai/` (overview, Volvo/Ricoh/Assessment Co. cases)
- `https://dify.ai/pricing` (Cloud and self-hosted plans)
- `https://docs.dify.ai/en/self-host/deploy/quick-start/docker-compose` (stack: api, worker, web, plugin_daemon, sandbox, ssrf_proxy, redis, postgres, weaviate, nginx)
- `https://docs.dify.ai/en/use-dify/knowledge/readme` (Knowledge/RAG)
- `https://dify.ai/blog/agentic-rag-smarter-retrieval-with-autonomous-reasoning` (Agentic RAG, January 2026)
- `https://github.com/langgenius/dify/blob/main/LICENSE` (Apache 2.0 with multi-tenant restrictions)
- `https://github.com/langgenius/dify/discussions/32254` (Community vs Premium vs Enterprise)
- `https://checkthat.ai/brands/dify/pricing` (estimate $24-180/month minimum self-hosted infra)
- `https://www.getdynamiq.ai/post/best-dify-alternatives-for-ai-workflow-automation` (alternatives overview)
- `https://www.reddit.com/r/n8n/comments/1q1dgg3/can_anyone_compare_n8n_vs_langflow_vs_dify_vs/` (Dify vs Flowise vs n8n vs Langflow comparison)
- `https://medium.com/iris-by-argon-co/a-review-of-low-code-ai-agents-development-platforms-f68e837af190` (Dify vs Flowise vs Langflow)
- `https://roadmap.dify.ai/en/roadmap` (official Dify roadmap: 2 Planned + 8 In Progress + 35 Completed)
- `https://dify.ai/blog/difysandbox-goes-open-source-secure-execution-of-code` (DifySandbox internals: seccomp, chroot, single-container multi-task)
- `https://github.com/langgenius/dify-sandbox` (DifySandbox repo, Apache-2.0)
- `https://docs.dify.ai/en/cloud/use-dify/knowledge/create-knowledge/chunking-and-cleaning-text` (General + Parent-child chunking strategies)
- `https://dify.ai/blog/introducing-parent-child-retrieval-for-enhanced-knowledge` (Parent-child retrieval v0.15.0)
- `https://docs.dify.ai/en/cloud/use-dify/build/version-control` (App version control: draft, latest, history, restore)
- `https://docs.dify.ai/en/use-dify/knowledge/test-retrieval` (Retrieval testing tool UI)
- `https://github.com/langgenius/dify/issues/25801` (SSRF proxy Squid default config)
- `https://docs.dify.ai/en/self-host/deploy/configuration/environments` (SSRF protection environment vars)
- `https://dify.ai/blog/dify-agent-node-introduction-when-workflows-learn-autonomous-reasoning` (Agent Node and Agentic RAG)
- `https://www.trycomp.ai/` and `https://www.helpnetsecurity.com/2026/04/07/comp-ai-open-source-compliance-platform/` (Comp AI — OSS to automate SOC2/ISO27001 evidence)
- `https://www.keycloak.org/2025/05/fgap-kc-26-2` (Keycloak 26.2 Fine-Grained Admin Permissions V2)
- `https://embesozzi.medium.com/keycloak-integration-with-openfga-based-on-zanzibar-for-fine-grained-authorization-at-scale-d3376de00f9a` (Keycloak + OpenFGA / Zanzibar)
- `https://sprinto.com/blog/soc-2-requirements/` (SOC2 Trust Services Criteria overview)

### Internal reference documents

- `AGENTS.md` — architecture, stack, commands
- `ARCHITECTURE.md` — technical decisions
- `STATUS.md` — current feature status
- `docs/OPEN_SOURCE_STRATEGY.md` — GratiaMesh OSS strategy
- `docs/GRAPH_MEMORY_PLAN.md` — Phase 4 (graph memory + extraction + semantic search)
- `docs/DUCKDB_OPPORTUNITIES.md` — DuckDB as adjacent OLAP layer analysis
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` — RAG architecture comparison

