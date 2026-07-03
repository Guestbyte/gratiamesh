# Security Policy — GratiaMesh v2

## Supported versions

Security fixes are published for the **current minor release** of GratiaMesh v2 (see `VERSION` in this directory). Older lines are not supported unless covered by a commercial support agreement (**GratiaMesh Enterprise**).

| Version | Supported |
|---------|-----------|
| Latest `v2` release | Yes |
| Development `main` / default branch | Best effort |
| Python stack at repository root (`backend/`, legacy) | **Not supported** — deprecated |

## Reporting a vulnerability

**Do not** open a public GitHub issue for security-sensitive reports.

1. Email the maintainers with subject `GratiaMesh Security` (use your organization's security contact if you have one on file).
2. Include: affected version, component (GratiaMesh monolith, Bifrost, PostgreSQL config, Tika), steps to reproduce, and impact assessment.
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
- The deprecated Python v1 tree at the repository root

## Secure deployment reminders

- Change the default `root` / `root` admin immediately after first boot.
- Do not expose port `5432` or Bifrost admin ports publicly in production.
- Use TLS termination in front of GratiaMesh; set strong `JWT_SECRET` and database passwords in `.env`.
- Review [docs/DEPLOY.md](docs/DEPLOY.md) and [docs/OPERATIONS.md](docs/OPERATIONS.md).

## Trademarks

This policy does not grant rights to the **GratiaMesh** name. Unofficial distributions must not imply endorsement. See [docs/OPEN_SOURCE_STRATEGY.md](docs/OPEN_SOURCE_STRATEGY.md).
