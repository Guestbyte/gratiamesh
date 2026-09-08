# GratiaMesh — Roadmap público

> Resumen público del backlog. Detalle completo y estrategia: repositorio privado / `docs/private/`.
> Última actualización: 2026-09-08.

---

## Prioridades (orden de trabajo)

| # | Área | Estado |
|---|------|--------|
| — | **Bare-metal / binary deploy** (Linux api+worker, deps compose, sin k8s obligatorio) | **P0 activo** — [`PLAN_BARE_METAL_DEPLOY.md`](docs/PLAN_BARE_METAL_DEPLOY.md) · F0–F2 ahora |
| — | **RBAC** (permisos, user groups, gate Admin UI) | ⏸ pausado (retomar tras bare F0–F2) — [`PLAN_RBAC_AND_KEYCLOAK.md`](docs/PLAN_RBAC_AND_KEYCLOAK.md) |
| 1 | L2 gates (pause-HITL + ARS-1 + G3 schema) | Planificado |
| 2 | Tools runtime (tipos + executor) | En curso — PoC MCP Fase 1 ✅ (auditoría + doom-loop); gate #4 pendiente |
| 3 | NHI A+B (sponsor + `ga_*` + run autónomo) | Planificado |
| 4 | MCP dinámica + admin gate | Planificado |
| 5 | Sandbox V1 + custom scripts | Planificado |
| 6 | Grupos / PAR + NHI C grants | Planificado |
| 7–14 | Tokens/tenant, financiación, … | Ver detalle privado · #10 CLI pivota a install binary · #14 Prom/Grafana ✅ |

## Estado del producto

- Plataforma Go (Chi + eino + Bifrost + PostgreSQL 18), pods api/worker **o** binarios bare Linux, UI Astro embebida.
- OpenAI-compatible (`/v1/chat/completions`, `/v1/responses`), RAG híbrido, tools MCP/sandbox.
- **Evaluation (MVP):** datasets versionados, suites, runs async, comparación vs baseline, schedule — UI Operate `/v2/operate/eval-*` · [`PLAN_AGENT_EVALUATION.md`](docs/PLAN_AGENT_EVALUATION.md).
- **Self-host path:** plan bare-metal (binario + compose deps; k8s advanced) — [`PLAN_BARE_METAL_DEPLOY.md`](docs/PLAN_BARE_METAL_DEPLOY.md).
- Detalle de features: [`STATUS.md`](STATUS.md).

## Participar

- [`CONTRIBUTING.md`](docs/CONTRIBUTING.md) · [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)
- Licencia: [`LICENSE`](LICENSE) (Apache-2.0) · Seguridad: [`SECURITY.md`](SECURITY.md)
