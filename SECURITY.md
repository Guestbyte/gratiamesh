# Security Policy — GratiaMesh v2

## Supported versions

Security fixes are published for the **current minor release** of GratiaMesh v2 (see `VERSION` in this directory). Older lines are not supported unless covered by a commercial support agreement (**GratiaMesh Enterprise**).

| Version | Supported |
|---------|-----------|
| Latest `v2` release | Yes |
| Development `main` / default branch | Best effort |
| Historical Python stack (removed from this tree) | **Not supported** |

## Reporting a vulnerability

**Do not** open a public GitHub issue for security-sensitive reports.

1. Email the maintainers with subject `GratiaMesh Security` (use your organization's security contact if you have one on file).
2. Include: affected version, component (GratiaMesh api/worker, Bifrost, PostgreSQL config, Tika), steps to reproduce, and impact assessment.
3. Allow up to **5 business days** for an initial acknowledgment.

We will coordinate disclosure after a fix or mitigation is available.

## Scope

**In scope**

- GratiaMesh Go binary and embedded UI (repository root)
- Default deployment: **k3s-dev** Helm chart (`deploy/k3s-dev/`)
- Authentication (JWT, cookies, API keys), authorization, and audit paths
- `/v1/chat/completions` proxy behavior toward Bifrost/upstream LLMs

**Out of scope (report to upstream when appropriate)**

- Vulnerabilities in **Bifrost**, **PostgreSQL**, **Apache Tika**, or cloud LLM providers when not introduced by GratiaMesh configuration defaults
- Deployments that expose admin interfaces or PostgreSQL to the public internet without hardening
- Third-party dependencies (Bifrost, PostgreSQL, Tika, LLM providers) when the issue is upstream

## Threat model (current product posture)

GratiaMesh is treated as a **single-tenant** control plane: one deployment, shared agents/knowledge/LLMs, admin-operated. Multi-user Internet exposure requires finishing the P0 security backlog (maintainer private notes; see audit [docs/audits/security-audit-2026-07-16.md](docs/audits/security-audit-2026-07-16.md)).

**Hardened (2026-07-21):** Bifrost provider/key routes and user CRUD are admin-only; chat sessions are owner-scoped; LLM API keys are redacted (`has_api_key` only); weak/empty `JWT_SECRET` refuses boot; access JWT TTL is 15 minutes; rate limit no longer bypasses on invalid Bearer.

**Rate limit (2026-12-18):** a valid JWT, cookie, or API key is limited per user. Anonymous callers stay on an IP+path bucket. `X-Forwarded-For` is accepted only from a private or loopback proxy. Posture and open items: [docs/INFORME_DEFENSA_TECNICA.md](docs/INFORME_DEFENSA_TECNICA.md).

| ID | Open item |
|----|-----------|
| S-PAR | Document and chunk ACL |
| S-JWT | Logout does not revoke the JWT |
| S-INLINE | Review any secret still stored in public inline JSON |

**Catalog mutations (H5):** creating/updating/deleting agents, knowledge, LLMs, tools, MCP servers, datasources, retrievers, data-agents, and app settings requires **admin**. `POST /api/v1/auth/register` is admin-only (no public self-signup; no extra env flag). Authenticated non-admins may still chat, run agents, and read catalogs.

**SSRF (H6):** user-influenced outbound fetches go through `internal/ssrf` (block private/loopback/link-local/CGNAT/metadata; HTTP client pins resolved IPs and re-checks redirects). Applies to webcrawl, RSS, Git, custom S3 endpoints, Postgres probe hosts, and generated-image URLs.

**Still deferred:** rotate seed `root`/`root` (H4); Helm secret hygiene and no public Bifrost/S3/Tika Ingress (H7).

## Secure deployment reminders

- Change the default `root` / `root` admin immediately after first boot on **new installs** (bootstrap seed only — not a public shared password).
- Set `JWT_SECRET` to ≥32 random bytes. The API **will not start** with an empty, short, or known-dev secret.
- Do not expose port `5432`, Bifrost admin, SeaweedFS, Tika, or `/metrics` publicly.
- Prefer TLS end-to-end; cookies use `Secure` when TLS or `X-Forwarded-Proto=https` (override with `GRATIA_COOKIE_SECURE`). Login/register omit `access_token` in JSON unless `X-Gratia-Token-In-Body: 1` (CLI).
- `GET /metrics` requires admin auth.
- Disable or gate `POST /api/v1/auth/register` before multi-user exposure (H5).
- Review [docs/DEPLOY.md](docs/DEPLOY.md), [docs/OPERATIONS.md](docs/OPERATIONS.md), and the audit remediation table.

## Trademarks

This policy does not grant rights to the **GratiaMesh** name. Unofficial distributions must not imply endorsement. See [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md).
