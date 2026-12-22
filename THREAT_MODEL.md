# Threat Model — GratiaMesh

> STRIDE overview for the default OSS deployment (single-tenant, Docker Compose).  
> **Last updated:** 2026-12-22

## Assets

| ID | Asset | Notes |
|----|-------|-------|
| A1 | PostgreSQL (`gratia` schema) | Users, agents, knowledge, embeddings, jobs, audit |
| A2 | SeaweedFS (S3) | Documents, branding, attachments |
| A3 | JWT / session cookies | `SameSite=Strict` auth |
| A4 | API keys (`users.api_key`) | Programmatic access |
| A5 | LLM provider API keys (+ optional Bifrost) | Direct or gateway LLM traffic, encrypted config in PG |
| A6 | Embedded Astro UI + `/v1/*` API | Attack surface HTTP |
| A7 | Background job queue | `background_jobs`, DLQ |
| A8 | Git / M365 / S3 datasource credentials | Stored in `datasources.config` |

## Trust boundaries

```
[Browser / Roo Code / CLI] → TLS (operator) → [GratiaMesh :8080]
      → [PostgreSQL] [SeaweedFS] [Tika] [MCP Sandboxes] [Optional Bifrost / External LLM APIs]
```

Operators are trusted to harden the host network. End users are authenticated; anonymous access is limited to `/health`, `/api/v1/version`, branding, and `.well-known/security.txt`.

## STRIDE (summary)

| Threat | Example | Mitigations in Core |
|--------|---------|---------------------|
| **S**poofing | Stolen JWT / API key | Argon2id passwords, HTTP-only cookies, key rotation endpoint |
| **T**ampering | Job payload injection | JSON validation, sqlc parameterized queries, idempotency keys |
| **R**epudiation | Deny admin action | `usage_log`, `login_audit`, graph mutation audit, index run history |
| **I**nformation disclosure | PG exposed, verbose errors | Fail closed auth, redacted git URLs, login_audit anti-injection |
| **D**enial of service | Chat flood, huge uploads | Rate limit middleware, ingest caps, job concurrency |
| **E**levation of privilege | `user` → `admin` | Role check on admin routes; RBAC granular planned (Enterprise) |

## High-risk flows

1. **`POST /v1/chat/completions`** — multimodal content, tool-calling; upstream LLM exfiltration if agent misconfigured.
2. **Knowledge ingest** — Tika on untrusted files; size limits and sandboxing of extraction recommended in prod.
3. **Datasource sync (git/s3/web)** — SSRF/path traversal; git clone in temp dir, web crawl allowlists in config.
4. **Graph mutations** — async writes; idempotency + audit trail.
5. **MCP tool execution** — untrusted or side-effecting tool calls; isolated in dedicated MCP sandboxes with scoped permissions and audit logs.

## Out of scope (operator responsibility)

- TLS termination and WAF
- Network segmentation (PostgreSQL, sandboxes, and optional Bifrost not public)
- Key rotation policy for cloud LLM providers
- Backup/restore drills — see `docs/OPERATIONS.md`

## References

- [SECURITY.md](SECURITY.md) — disclosure policy
- [docs/DEPLOY.md](docs/DEPLOY.md) — production checklist
- [docs/OPERATIONS.md](docs/OPERATIONS.md) — DLQ, jobs, observability
