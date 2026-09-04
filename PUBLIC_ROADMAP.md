# GratiaMesh — Roadmap público

> Resumen público del backlog. Detalle completo y estrategia: repositorio privado / `docs/private/`.
> Última actualización: 2026-09-05.

---

## Prioridades (orden de trabajo)

| # | Área | Estado |
|---|------|--------|
| 1 | L2 gates (pause-HITL + ARS-1 + G3 schema) | Planificado |
| 2 | Tools runtime (tipos + executor) | En curso — PoC MCP Fase 1 ✅ (auditoría + doom-loop); gate #4 pendiente |
| 3 | NHI A+B (sponsor + `ga_*` + run autónomo) | Planificado |
| 4 | MCP dinámica + admin gate | Planificado |
| 5 | Sandbox V1 + custom scripts | Planificado |
| 6 | Grupos / PAR + NHI C grants | Planificado |
| — | **RBAC** (permisos, user groups, gate Admin UI) | **P0 activo** — [`PLAN_RBAC_AND_KEYCLOAK.md`](docs/PLAN_RBAC_AND_KEYCLOAK.md); OIDC después |
| 7–14 | Tokens/tenant, financiación, … | Ver detalle privado |

## Estado del producto

- Plataforma Go (Chi + eino + Bifrost + PostgreSQL 17), pods api/worker, UI Astro embebida.
- OpenAI-compatible (`/v1/chat/completions`, `/v1/responses`), RAG híbrido, tools MCP/sandbox.
- **Evaluation (MVP):** datasets versionados, suites, runs async, comparación vs baseline, schedule — UI Operate `/v2/operate/eval-*` · [`PLAN_AGENT_EVALUATION.md`](docs/PLAN_AGENT_EVALUATION.md).
- Detalle de features: [`STATUS.md`](STATUS.md).

## Participar

- [`CONTRIBUTING.md`](docs/CONTRIBUTING.md) · [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)
- Licencia: [`LICENSE`](LICENSE) (Apache-2.0) · Seguridad: [`SECURITY.md`](SECURITY.md)