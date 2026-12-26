<p align="center">
  <img src="landing/assets/grati/greet-480.webp" alt="Grati, the GratiaMesh mascot" width="200" />
</p>

<h1 align="center">GratiaMesh</h1>

<p align="center">
  <strong>Connect your knowledge. Govern your AI.</strong><br/>
  <a href="LICENSE">Apache-2.0</a> · <a href="CHANGELOG.md">v0.36.0</a> · Self-hosted · <a href="https://gratiamesh.com">gratiamesh.com</a> · <a href="docs/ONBOARDING.md">Quickstart</a>
</p>

> **Gratia** is gratitude made concrete. **Mesh** is connected knowledge under your control. Everything learned along the way, left as free working software.

**GratiaMesh** turns your team’s documents, data, and internal tools into AI agents you run on your own infrastructure. Agents search company knowledge, answer data questions with certified metrics, remember context across sessions, and run tools safely — backed by a single Go binary, PostgreSQL, an OpenAI-compatible API, and strict limits on access, cost, and auditability.

---

## Where teams use GratiaMesh

- **Internal knowledge & SOP assistant (Engineering, Legal, HR, Support):** Give teams instant answers grounded in Git repos, Drive/SharePoint, PDFs, and internal runbooks — with mandatory source citations and zero documents leaving your infrastructure.
- **Governed analytics & KPI copilot (Finance, Ops, Data teams):** Let business users ask questions about revenue, SLAs, or operational metrics backed by certified Gold definitions and glossaries — eliminating conflicting numbers and invented formulas.
- **Sovereign AI gateway for regulated environments (Public sector, Healthcare, Financial services):** Run multi-provider AI agents inside your own VPC or on-prem cluster with per-team budgets, access policies, and full audit trails stored in your PostgreSQL.
- **Sandboxed IT & DevOps automation (Platform, IT, Security teams):** Connect internal APIs and MCP tools in isolated sandboxes so agents can triage tickets, inspect datasets, or run routine checks within explicit permission boundaries.
- **Pre-production AI evaluation (Product & ML teams):** Test prompt, model, and knowledge updates against your own golden datasets before release — using the exact same agent definition in evaluation and in production.
- **Self-hosted assistants for education & NGOs (Schools, Universities, Nonprofits):** Deploy curriculum-grounded tutors or public-records assistants on modest hardware with no per-seat SaaS lock-in.

---

## Why GratiaMesh exists

Most AI tools force a bad trade-off: hand your organization's knowledge to someone else's cloud, or stitch together fragile prototypes with no cost limits, no audit trail, and no proof they actually work.

*Gratia* is Latin for **gratitude**. GratiaMesh turns hard-won experience into one self-hostable platform you can run freely under Apache-2.0 — with no feature gates and no lock-in. Whatever we learn building real systems, we leave here as working software anyone can use.

> Govern in production. Prove with your data before you ship. — [Full founding intent](docs/WHY_GRATIAMESH.md)

---

## Who it is for

| You care about… | GratiaMesh helps you… |
|-----------------|------------------------|
| **Education, NGOs, SMEs** | Self-host a tutor or help desk that cites *your* materials |
| **Platform / IT / security** | Keep knowledge and traces in **your** PostgreSQL; set quotas and audit |
| **Product / ML teams** | Run the **same** agents in chat and in evaluation suites before go-live |
| **Developers** | One self-hosted stack with an OpenAI-compatible API and CLI |

It is **not** “another ChatGPT clone.” The product is **governed context**: answers grounded in your knowledge, spending under control, and evaluation on datasets you define.

---

## What you can do

1. **Upload knowledge** (files, web, Drive, Git, …) and ask agents that **cite sources**.
2. **Certify business definitions** in the **Gold semantic catalog** (glossary terms with full CRUD + metric data products with `CertifyGate`) so agents use governed definitions instead of guessing. Create **custom schema-first data products** and let several knowledge bases fill the same product through per-link `extract_config` (field ownership, file filters, `upsert`/`enrich_only`, key normalization, dry-run preview).
   **Data-level RBAC V2** adds row-level security and column PII masking (`mask|redact|block`, with anti-inference) on data products, plus per-document ACLs on knowledge.
3. **Build agents** with models, tools, optional persistent **AI Memory**, and guardrails (quotas, policies).
4. **Chat** in the Console (`/admin`), end-user app (`/app`), **`gratiamesh-cli`**, or **`POST /v1/responses`**.
5. **Evaluate** agents on your own datasets before trusting them in production.
6. **Operate** jobs, usage, and runs from one place — same database as runtime — including the built-in `gratia-assistant` admin copilot (195 `gm_*` platform tools). The Admin Console is usable on mobile.
7. **External agents** install `gratia-operate` from `GET /skills/gratia-operate/SKILL.md` (CLI if present, else REST). See [`docs/OPERATOR_SKILL.md`](docs/OPERATOR_SKILL.md).

More detail: [docs/PRODUCT_MAP.md](docs/PRODUCT_MAP.md) · [PUBLIC_ROADMAP.md](PUBLIC_ROADMAP.md)

### Architecture

```mermaid
flowchart TB
    subgraph Clients["Clients & Integrations"]
        C1["Console (/admin)"]
        C2["End-User Chat (/app)"]
        C3["CLI (gratiamesh-cli)"]
        C4["OpenAI-Compatible API<br/>(/v1/responses)"]
    end

    Ingress["Ingress (Caddy / Traefik · TLS)"]

    C1 --> Ingress
    C2 --> Ingress
    C3 --> Ingress
    C4 --> Ingress

    subgraph Runtime["GratiaMesh Go Binary (single codebase, two roles)"]
        API["GRATIA_ROLE=api<br/>Embedded Astro UI · Chi REST/SSE<br/>Eino Agents · Gold Semantic Catalog"]
        Worker["GRATIA_ROLE=worker<br/>background_jobs runner<br/>Ingest · Evals · Webhooks"]
    end

    Ingress --> API

    subgraph Data["Core Data Plane"]
        PG[("PostgreSQL 18<br/>gratia schema · pgvector + FTS hybrid RAG<br/>background_jobs queue")]
        S3[("SeaweedFS S3<br/>Documents · Attachments · Avatars")]
    end

    subgraph Services["LLM Routing & Optional Profiles"]
        LLM["LLM Routing<br/>Direct Providers (OpenRouter)<br/>or Optional Bifrost Gateway"]
        Mem["AI Memory (optional)<br/>--profile memory"]
        Sbx["Sandbox Operator + MCP (optional)<br/>--profile sandbox"]
        Ext["Optional Integrations<br/>Apache Tika · OIDC IdP"]
    end

    API -->|"queries & enqueues"| PG
    Worker -->|"claims jobs"| PG
    Runtime --> S3
    Runtime --> LLM
    Runtime -.-> Mem
    Runtime -.-> Sbx
    Runtime -.-> Ext
```

Diagram source: [docs/architecture.mmd](docs/architecture.mmd) · [SVG](docs/assets/architecture.svg) · Overview: [ARCHITECTURE.md](ARCHITECTURE.md)

---

## Try it in minutes (Docker Compose)

No need to clone the repo or compile anything. On a machine with Docker Compose v2:

**Local (HTTP on your computer):**

```bash
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml

cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
GRATIA_COOKIE_SECURE=false
GRATIA_PUBLIC_BASE_URL=http://127.0.0.1:8080
EOF
chmod 600 .env

docker compose --profile memory up -d
```

Open the Console: [http://127.0.0.1:8080/admin/login](http://127.0.0.1:8080/admin/login)

On a **new empty install**, the bootstrap admin is `root` / `root`. **Change that password before any real use.** It is not a public demo login. With `APP_ENV=production`, the API will not start while that password is still `root`.

**First value after login:** Discover → Knowledge (upload a document) → Build → Agents / Playground → ask a question that needs the document.

Full Compose guide (including a public VPS with HTTPS): [deploy/compose/README.md](deploy/compose/README.md).  
Step-by-step paths: [docs/ONBOARDING.md](docs/ONBOARDING.md).

Keep your `.env`. Regenerating secrets breaks sessions and volumes.

```bash
docker compose --profile memory --profile public down   # stop; volumes kept
```

---

## Documentation map

| I want to… | Go here |
|------------|---------|
| Install / try the product | [docs/ONBOARDING.md](docs/ONBOARDING.md) · [deploy/compose/README.md](deploy/compose/README.md) |
| Understand the product (non-dev) | [docs/PRODUCT_MAP.md](docs/PRODUCT_MAP.md) · [docs/EDUCATION_QUICKSTART.md](docs/EDUCATION_QUICKSTART.md) |
| Connect apps to Data Products | [docs/PLAN_GOVERNED_DP_API_MCP.md](docs/PLAN_GOVERNED_DP_API_MCP.md) · [docs/PLAN_HYBRID_SQL_RAG_DP.md](docs/PLAN_HYBRID_SQL_RAG_DP.md) |
| Deploy / operate | [docs/DEPLOY.md](docs/DEPLOY.md) · [docs/OPERATIONS.md](docs/OPERATIONS.md) |
| Contribute code | [docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) · [docs/TESTING.md](docs/TESTING.md) |
| Security / ethics | [SECURITY.md](SECURITY.md) · [docs/ETHICAL_USE.md](docs/ETHICAL_USE.md) |
| Strategy (OSS + services) | [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md) |
| Why the name / learn-it-all | [docs/WHY_GRATIAMESH.md](docs/WHY_GRATIAMESH.md) |
| Full index | [docs/README.md](docs/README.md) |

Architecture diagrams: [docs/architecture.mmd](docs/architecture.mmd) · [docs/C4.md](docs/C4.md). API docs appear on a running instance at `/docs` (OpenAPI).

---

## For contributors

```bash
git clone https://github.com/Guestbyte/gratiamesh.git
cd gratiamesh
cp .env.example .env
make compose-up          # or: make bare-compose-up — see `make help`
```

- **UI changes:** edit `gratia-frontend/`, then `make frontend-embed` (Node ≥ 22.12). The Go binary embeds the built UI.
- **CLI:** Go module in `gratiamesh-cli/` for scripting and operator workflows.
- **Tests:** `make test` needs Postgres; CI also runs vet/tests without a DB (DB cases skip). Details: [docs/TESTING.md](docs/TESTING.md).
- **Advanced local cluster:** [deploy/k3s-dev/README.md](deploy/k3s-dev/README.md) (k3s + hot reload) — not required to evaluate the product.
- **Commands:** `make help` (public) · `make help-advanced`.

Contributions use [DCO](https://developercertificate.org/) (`git commit -s`).

---

## How it is built (technology as guarantee)

You do not need this to *use* GratiaMesh. It explains why self-hosting stays operable:

| Piece | Role |
|-------|------|
| **One PostgreSQL** | App data, vectors (`pgvector` + FTS), job queue — no Redis required for the core |
| **Go api + worker** | Same codebase; HTTP/UI/agents vs background jobs |
| **LLM routing** | Direct provider routing (e.g. OpenRouter) or optional **Bifrost** multi-provider gateway (OpenAI-compatible) |
| **Gold semantic catalog** | Certified glossary + metric data products exposed via `lookup_definition` and `list_certified_objects` |
| **RAG** | Hybrid search (vectors + text) with citation-oriented agents |
| **AI Memory** | Optional persistent agent memory service (`--profile memory`) |
| **Astro UI & CLI** | Console (`/admin`) and chat (`/app`) embedded in the api binary, plus `gratiamesh-cli` |
| **Optional** | Apache Tika (documents), SeaweedFS (S3 files), Sandbox Operator + MCP (`--profile sandbox`), OIDC IdP |

Stack keywords for searchers: Go, Chi, Eino, Bifrost, PostgreSQL, pgvector, Astro.  
Deeper: [ARCHITECTURE.md](ARCHITECTURE.md).

---

## Security

- Report vulnerabilities privately — see [SECURITY.md](SECURITY.md).
- Rotate the bootstrap `root` password on every new install.
- Set a strong `JWT_SECRET` (≥ 32 random bytes) in `.env`.

---

## Name and intent

**Gratia** (Latin: *gratitude*) — the project is a way to give back: experience dumped into one self-hostable platform anyone can use for free. The working habit is **learn-it-all**: what we learn, we try to leave as something that *runs* here. Full note: [docs/WHY_GRATIAMESH.md](docs/WHY_GRATIAMESH.md).

---

## License and model

Software in this repository is **[Apache-2.0](LICENSE)**. There is **no feature gate** that hides capabilities behind a paid binary: the same software is what you run.

Optional paid offerings are **services** (install, hardening, support, managed hosting) — see [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md).

---

## Status

GratiaMesh is under active development. See what works today and what is next in [docs/PRODUCT_MAP.md](docs/PRODUCT_MAP.md) and [PUBLIC_ROADMAP.md](PUBLIC_ROADMAP.md).

## Connect applications and external agents to Data Products

- **Governed Data Products API:** `/api/v1/data-products/{id}` exposes record CRUD (`/records`, with keyset pagination and `ETag` concurrency), aggregations (`POST /aggregate`), and read-only SQL (`POST /query`). Materialized Data Products support record writes; SQL Data Products are read-only. Every call enforces RBAC, resource ACLs, row-level security, and PII masking. External data reads require a `production` or `published` Data Product.
- **Hybrid SQL + RAG:** Link Knowledge collections in a Data Product's **Sources** tab, then call `POST /api/v1/data-products/{id}/search` or the `search_data_product` MCP/agent tool. The response contains permission-filtered document chunks and, optionally, governed SQL rows. See [docs/PLAN_HYBRID_SQL_RAG_DP.md](docs/PLAN_HYBRID_SQL_RAG_DP.md).
- **OAuth 2.0 + PKCE:** GratiaMesh acts as an identity provider for external apps using Authorization Code + PKCE (`S256`), rotating refresh tokens, and allowlisted CORS. Discovery: `/.well-known/oauth-authorization-server`. Scoped `sl_*` API keys can be limited to specific Data Products.
- **MCP server:** `POST /api/v1/mcp` is a stateless Streamable HTTP MCP server for Cursor, Claude, and other clients, with the same governance as REST.
- **Admin UI:** **Discover → Data Products → Connect** provides copyable REST, MCP, and OAuth instructions and creates scoped API keys. **Manage → Identity** manages OAuth clients and API keys.

See [docs/PLAN_GOVERNED_DP_API_MCP.md](docs/PLAN_GOVERNED_DP_API_MCP.md) and the runtime API reference at `/docs`.

## Live SQL Access (SQL Data Products & Direct SQL)

GratiaMesh supports governed read-only SQL over PostgreSQL Connections in two modes (0 DB migrations):

- **Mode A — SQL Data Products (recommended):** Discover tables/views from a Postgres Connection (`POST /api/v1/datasources/{id}/discover-data-products` or `gratiamesh connections discover-dp`), review PII/Glossary/RLS, certify to `production`, and bind to agents via `data_product_ids` (`query_data_products`).
- **Mode B — Direct SQL Connections:** Bind a Postgres Connection directly on an agent via `context_policy.sql_connections` (`gratiamesh agents sql-connections set`), inheriting certified DP PII/RLS when present or applying heuristic PII masking by default.

See `docs/PLAN_SQL_DATA_TOOL.md` and `docs/UC_09_SQL_DATA_OPS.md` for full architecture, security controls, and UAT scenarios.
