# GratiaMesh — Public roadmap

> Direction summary for the OSS community. Detailed status: [`STATUS.md`](STATUS.md). Installation: [`docs/ONBOARDING.md`](docs/ONBOARDING.md).
> Internal execution plans are not published in the repository (see [`docs/private/README.md`](docs/private/README.md)).

---

## Priorities (work order)

| # | Area | Experience unlocked | Status |
|---|------|---------------------------|--------|
| — | **Install GratiaMesh** (Compose; local or VPS) | Try agents on your data without k8s | **P0** done [`deploy/compose/`](../deploy/compose/) · wizard in progress |
| — | **Bare-metal / Linux binaries** | Deploy api+worker without mandatory Kubernetes | **P0** done [`docs/RELEASE_BINARIES.md`](docs/RELEASE_BINARIES.md) |
| — | **Agent tracing** | See LLM/tool/knowledge steps and loops | partial done · Runs + Tool invocations (2026-11-17); deep OTel trace still opt-in |
| — | **Red team (Eval)** | Adversarial dataset + judge on an agent | research backlog |
| — | **Agent blueprints** | Reuse behavior without copying tools/knowledge | deferred · **duplicate** agent is enough for now (`?from=` / editor) |
| — | **Fuzzing / property tests** | Regression without spending LLM (`make fuzz`) | F1–F2 done · `make fuzz` |
| — | **RBAC / OIDC** | Each user sees only what is allowed | paused |
| 1 | L2 gates (pause-HITL + schema) | Human approval before acting | Schema done · HITL engine+Audit done · **Operate inbox / chat HITL deferred** |
| 2 | Tools runtime | Audited tools, no doom-loops | A–C done (doom UI, invocations, tool_policy) · MCP PoC done |
| 3–6 | NHI, MCP policy, sandboxes, grants | Governed autonomy | Planned · MCP `allowed_tools` done; egress FQDN paused |
| 7–14 | Multi-tenant, FinOps, … | See internal backlog | Various |

---

## OSS core today

- Go platform (Chi + eino + Bifrost + PostgreSQL 18), api/worker roles, embedded Console UI **`/admin/*`**.
- OpenAI-compatible **`/v1/responses`** (recommended) and **`/v1/chat/completions`**, hybrid RAG, MCP/sandbox tools.
- **Evaluation (MVP):** datasets, suites, runs — Console `/admin/operate/eval-*`.
- **Self-host:** Docker Compose (default) or binaries + Compose deps; k3s = advanced.
- Core vs optional map: [`docs/PRODUCT_MAP.md`](docs/PRODUCT_MAP.md).
- Technical defense (rate limit, Postgres ceiling, open security items): [`docs/INFORME_DEFENSA_TECNICA.md`](docs/INFORME_DEFENSA_TECNICA.md).

---

## Participate

- [`docs/ONBOARDING.md`](docs/ONBOARDING.md) · [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) · [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)
- License: [`LICENSE`](LICENSE) · Security: [`SECURITY.md`](SECURITY.md)