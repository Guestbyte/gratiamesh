# Security Policy — GratiaMesh v2

## Supported versions

Security fixes are published for the **current minor release** of GratiaMesh v2 (see `VERSION` in this directory). Older lines are not supported unless covered by a commercial support agreement (**GratiaMesh Enterprise**).

| Version | Supported |
|---------|-----------|
| `0.33.x` (current minor release) | Yes |
| Development `main` / default branch | Best effort |
| Older `0.x` minor lines | No |
| Historical Python stack (removed from this tree) | **Not supported** |

## Reporting a vulnerability

**Do not** open a public GitHub issue for security-sensitive reports.

1. Preferred: open a private report through [GitHub Private Vulnerability Reporting](https://github.com/Guestbyte/gratiamesh/security/advisories/new).
2. Alternatively, email `https://github.com/Guestbyte/gratiamesh/security/advisories/new` (the contact published at `/.well-known/security.txt`) with subject `GratiaMesh Security`.
3. Include: affected version, component (GratiaMesh api/worker, embedded UI, CLI, MCP sandbox, Bifrost, PostgreSQL config, Tika), steps to reproduce, and impact assessment.
4. Allow up to **5 business days** for an initial acknowledgment.

We will coordinate disclosure after a fix or mitigation is available.

## Scope

**In scope**

- GratiaMesh Go binary, embedded UI, and CLI (repository root)
- Default deployments: **k3s-dev** Helm chart (`deploy/k3s-dev/`) and Docker Compose (`deploy/compose/`)
- Authentication (JWT, cookies, API keys, OIDC), authorization (RBAC, `resource_acl`), and audit paths
- Data Product governance (PII masking, row-level rules) and read-only SQL access to external Connections
- MCP sandbox runners and the sandbox operator
- `/v1/chat/completions` proxy behavior toward Bifrost/upstream LLMs

**Out of scope (report to upstream when appropriate)**

- Vulnerabilities in **Bifrost**, **PostgreSQL**, **Apache Tika**, or cloud LLM providers when not introduced by GratiaMesh configuration defaults
- Deployments that expose admin interfaces or PostgreSQL to the public internet without hardening
- Third-party dependencies (Bifrost, PostgreSQL, Tika, LLM providers) when the issue is upstream

## Security controls (verified in code)

GratiaMesh is a **single-tenant** control plane: one deployment, shared agents/knowledge/LLMs, operated by admins, with multiple users governed by roles and permissions.

- **Authentication:** passwords hashed with Argon2id; access JWT TTL 15 minutes; session cookies are `HttpOnly` and `SameSite=Strict`; user API keys are stored as SHA-256 hashes; optional OIDC login uses PKCE, state, and nonce. The API refuses to boot with an empty, short, or known-dev `JWT_SECRET`.
- **Default admin:** on an empty install the seed login is `root` / `root`. With `APP_ENV=production` (or `prod`) the API refuses to start, and login is rejected, while `root` still uses that password.
- **Authorization:** granular RBAC permissions; catalog mutations (agents, knowledge, LLMs, tools, MCP servers, datasources, app settings) require admin permissions; `POST /api/v1/auth/register` requires `users.manage` (no public self-signup). `resource_acl` adds optional per-resource allow-lists (read/write) on agents, knowledge, and data products, and fails closed when a restricted resource is accessed without a user.
- **Knowledge documents:** `knowledge_documents.allowed_groups` filters hybrid retrieval by the caller's groups.
- **Data Products:** PII registry masks, redacts, or blocks columns (queries cannot filter, group, or aggregate on a masked column); `data_product_row_rules` enforce row-level rules per user or group.
- **Read-only SQL (SQL Data Products and Direct SQL Connections):** queries are parsed and validated as a single `SELECT`/`UNION` (no comments, dollar-quoting, lock clauses, or system schemas; function allowlist); execution runs in `SET TRANSACTION READ ONLY` with `statement_timeout`; certified DP PII/RLS rules are applied (Direct SQL Connections fall back to heuristic PII by default); per-user/agent/connection rate and concurrency limits apply.
- **Outbound connections / SSRF:** user-influenced fetches go through `internal/ssrf` (blocks private/loopback/link-local/CGNAT/metadata; pins resolved IPs; re-checks redirects). Postgres Connections may reach private hosts only if listed in `GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS`. The **Self-DB Guard** rejects Connections to GratiaMesh's own database unless `GRATIA_DATASOURCE_ALLOW_SELF_DB=true`.
- **Secrets at rest:** recoverable credentials (LLM provider keys, datasource secrets, webhook secrets, inline knowledge-source credentials) are sealed with AES-256-GCM (`GRATIA_DATA_KEY`, with legacy fallback to `WEBHOOK_SECRET_KEY`/`JWT_SECRET`); a startup backfill moves legacy plaintext rows into sealed columns. The optional Vault stores secrets under a KEK keyring (`GRATIA_VAULT_KEK_DIR`).
- **MCP sandboxes:** runners execute in separate containers/pods. Docker runners use a read-only `/app` mount, tmpfs `/tmp`, memory and PID limits, `no-new-privileges`, and a dedicated Docker network (the Compose `mcp_isolated` network is `internal: true`; sandboxes with web egress use `mcp_web`). Kubernetes runners use NetworkPolicies (ingress from the API only) unless disabled. Script policies (`open`/`standard`/`strict`) statically validate runner source.
- **Rate limiting and audit:** authenticated callers are limited per user; anonymous callers per IP+path; `X-Forwarded-For` is trusted only from a private or loopback proxy. Admin mutations and logins are recorded in audit tables. `GET /metrics` requires `metrics.view` or `GRATIA_METRICS_SCRAPE_TOKEN`.

| ID | Open item |
|----|-----------|
| S-JWT | Logout clears the cookie but does not revoke the JWT; it stays valid until expiry |
| S-INLINE | Review any secret still stored in public inline JSON (legacy rows are backfilled only when a seal key is configured) |
| S-SQLRL | SQL rate/concurrency limits are in-memory per replica |

## Secure deployment reminders

- Change the default `root` / `root` admin immediately after first boot, and run production with `APP_ENV=production` so the default password cannot be used.
- Set `JWT_SECRET` to ≥32 random bytes, and set a dedicated `GRATIA_DATA_KEY` (and `GRATIA_VAULT_KEK_DIR` if using the Vault) instead of relying on the legacy fallback.
- Change default datastore credentials (Helm `postgres.auth.password`, SeaweedFS/MinIO `rootPassword`).
- Do not expose port `5432`, Bifrost admin, SeaweedFS, Tika, or `/metrics` publicly. Terminate TLS at a reverse proxy; cookies use `Secure` when TLS or `X-Forwarded-Proto=https` (override with `GRATIA_COOKIE_SECURE`).
- Give SQL Connections a **read-only, least-privilege** database role on the external database; never point a Connection at GratiaMesh's own database.
- Keep `GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS` and `GRATIA_MCP_ALLOWED_PRIVATE_HOSTS` limited to exact hosts you operate, and leave `GRATIA_DATASOURCE_ALLOW_SELF_DB` unset.
- Keep sandbox NetworkPolicies enabled (`GRATIA_MCP_NETWORK_POLICY` not `false`).
- Review [THREAT_MODEL.md](THREAT_MODEL.md), [docs/DEPLOY.md](docs/DEPLOY.md), [docs/OPERATIONS.md](docs/OPERATIONS.md), and [docs/SANDBOX_ADMIN.md](docs/SANDBOX_ADMIN.md).

## Trademarks

This policy does not grant rights to the **GratiaMesh** name. Unofficial distributions must not imply endorsement. See [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md).
