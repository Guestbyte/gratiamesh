---
name: gratia-operate
description: >-
  Connect an external agent to a running GratiaMesh instance and operate it
  (health, agents, knowledge, glossary, data products, data-level RBAC, jobs, users, eval). Use when the user wants to
  administer or inspect a deployed Gratia environment. Prefer the gratiamesh
  CLI when it is on PATH; otherwise use REST. Do not use this skill to change
  the GratiaMesh source tree.
license: Apache-2.0
compatibility: Requires network access to the target GratiaMesh URL. Optional gratiamesh CLI.
metadata:
  author: gratiamesh
  version: "0.41.0"
---

# Operate a GratiaMesh instance

This skill is for an **external** agent (Cursor, Claude Code, or similar) talking to a **running** instance. It is not a contributor guide and not the in-product `gratia-assistant`.

## When to use

- Connect to a Gratia URL, check health, list or change instance resources.
- Admin, builder, analyst, or end-user credentials — stay inside that caller's permissions.

## When not to use

- Editing `gratia-backend/`, Astro, migrations, or `make` targets in the GratiaMesh repo.
- Invoking the CLI from inside a Gratia agent runtime.

## Load order

1. Read [references/connect.md](references/connect.md) and complete the handshake.
2. If `command -v gratiamesh` succeeds, follow [references/cli.md](references/cli.md).
3. If the CLI is missing, follow [references/rest.md](references/rest.md). Do not install the CLI unless the user asks.
4. For resource playbooks, read [references/operate.md](references/operate.md).

Fetch those files from the **same origin** as this `SKILL.md` (the instance `/skills/gratia-operate/…`, or the matching folder on the public site). Prefer the instance copy: it matches `/api/v1/version`.

## Hard rules

- Ask for the base URL if the user did not give one. Never assume `https://gratiamesh.local`.
- Prefer a user API key `sl_*` over a password. Never print keys, JWTs, vault values, or datasource secrets.
- Call `GET /api/v1/auth/me` before writes. If `ui.admin_access` is absent, only chat / own-history flows.
- Probe the CLI once per session. CLI present → CLI. CLI absent → REST (`curl` + `/openapi.json`). Same outcome either way.
- Confirm destructive or mutating actions with the user before running them. Do not pass `--yes` unless the user already confirmed.
- Pin docs to the instance: `GET /api/v1/version` and `GET /openapi.json`. Do not follow `main` on GitHub for API shape.
- `--insecure` / `curl -k` only when the user says the host uses a lab or mkcert certificate.
- Job IDs are numeric. Other resources resolve by UUID, 8-char prefix, or exact name.

## Handshake (always)

```bash
BASE="${GRATIA_URL:?set GRATIA_URL}"
curl -fsS "$BASE/health"
curl -fsS "$BASE/api/v1/version"
curl -fsS "$BASE/skills/gratia-operate/SKILL.md" | head
command -v gratiamesh && gratiamesh version --server "$BASE" || true
```

Then authenticate and `GET /api/v1/auth/me` (CLI: `gratiamesh auth whoami`). Report version, identity, and whether this session will use CLI or REST.

## SQL Connections, SQL Data Products (Mode A) & Direct SQL (Mode B)

- **Mode A (recommended):** Configure `config.sql_access` on a Postgres Connection (`enabled: true`, `allowed_schemas`), run `gratiamesh connections discover-dp <conn> --schemas <schema>` to create candidate `sql_query` Data Products (`in_review`), review PII/Glossary/RLS, certify to `production`, and bind to an agent via `data_product_ids`. The agent queries live via `list_certified_objects` + `query_data_products`.
- **Mode B (direct SQL without DP):** Bind a Postgres Connection in `agents.context_policy.sql_connections` (`gratiamesh agents sql-connections set <agent> --datasource <conn> --schemas <schema>`). Exposes `inspect_sql_schema_<conn>` and `query_sql_connection_<conn>`. Tables that already have a certified SQL DP inherit its PII/RLS automatically; others apply heuristic PII masking by default.
- **Traces:** Every SQL execution records structured `sql` metadata (`mode`, normalized SQL, `sql_sha256`, `row_count`, `truncated`, `duration_ms`, `pii_masked_cols`, `rls_applied`, `error_code`) inside `GET /api/v1/agent-runs/{id}/trace`.

## Consuming Data Products (REST, MCP, OAuth)

- REST: `GET /api/v1/data-products/{id}/records`, `GET …/records/{rid}`, `POST …/aggregate`, and `POST …/query` (read-only SQL). Materialized Data Products also support governed record writes.
- **Production gate:** external REST and MCP data reads require `production` or `published`; otherwise REST returns `409` and MCP returns an error. Preview draft SQL Data Products with `POST /api/v1/knowledge/catalog/products/{pid}/test-query`.
- **Hybrid SQL + RAG:** link Knowledge collections to a Data Product, then `POST /api/v1/data-products/{id}/search` with `{"query":"...","top_k":5}` and optional `sql` + `limit` for SQL Data Products. Results require access to both the Data Product and the Knowledge collection/document. Do not materialize SQL Data Products.
- MCP `POST /api/v1/mcp` offers `search_data_product` and `describe_data_product` (includes `knowledge_sources`). Internal agents use the dedicated `search_data_product` tool; `search_knowledge` is unchanged.
- External apps use OAuth 2.0 + PKCE (`/.well-known/oauth-authorization-server`) or scoped API keys. The console's Data Product **Connect** tab and **Manage → Identity** configure these connections.

## Agent Linux Sandboxes

- Internet is all-or-nothing and admin-controlled (`agent_sandbox_settings.internet_enabled`). An agent sandbox with `network.mode=internet` cannot load private Gratia sources (Knowledge, Data Products, My Documents); saving, publishing or restoring such a config returns HTTP 400. Chat attachments uploaded by the user are still loaded.
- Verify isolation with `sudo -E make sandbox-doctor` on the Docker host (see `docs/SANDBOX_ADMIN.md`).

## Agent Sandbox v0.43.0 (Docker only)
- **Egress allowlist proxy (`GRATIA_ROLE=egress-proxy`):** `agent_sandbox_web` is `internal: true`; internet sessions route exclusively through `http://egress-proxy:3128` with SSRF IP pinning and domain allowlist (`agent_sandbox_settings.egress_allowlist`).
- **Context-leak guard:** `network.mode=internet` is rejected (HTTP 400 + runtime guard) if the agent or orchestrated sub-agents have Knowledge, Data Products, Glossary, SQL connections, shared memories, or MCP/platform tools (`web_search` allowed).
- **Persistence (`lifecycle=persistent`):** per-(agent, user) tar.gz snapshots in SeaweedFS (max 256 MB, 30d retention, `.cache` excluded). Invalidated on `network.mode` change; Docker only.
- **Quotas & FinOps:** daily active-minute and persistent storage quotas (with RBAC role overrides) and separate `sandbox_costs` reporting in `GET /api/v1/metrics/costs` and `GET /api/v1/admin/agent-sandboxes`.
