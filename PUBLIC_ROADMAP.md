# GratiaMesh — Roadmap público

> Resumen de dirección para la comunidad OSS. Estado detallado: [`STATUS.md`](STATUS.md). Instalación: [`docs/ONBOARDING.md`](docs/ONBOARDING.md).
> Planes de ejecución internos no se publican en el repositorio (ver [`docs/private/README.md`](docs/private/README.md)).

---

## Prioridades (orden de trabajo)

| # | Área | Experiencia que desbloquea | Estado |
|---|------|---------------------------|--------|
| — | **Instalar GratiaMesh** (Compose; local o VPS) | Probar agentes con mis datos sin montar k8s | **P0** ✅ [`deploy/compose/`](../deploy/compose/) · wizard en curso |
| — | **Bare-metal / binarios Linux** | Desplegar api+worker sin Kubernetes obligatorio | **P0** ✅ [`docs/RELEASE_BINARIES.md`](docs/RELEASE_BINARIES.md) |
| — | **Tracing de agentes** | Ver pasos LLM/tools/knowledge y bucles | ✅ parcial · Runs + Tool invocations (2026-11-17); traza deep OTel sigue opt-in |
| — | **Red team (Eval)** | Dataset adversarial + juez sobre un agente | 📋 investigación |
| — | **Blueprints de agente** | Reutilizar conducta sin copiar tools/knowledge | ⏸ postergado · basta **duplicar** agente (`?from=` / editor) por ahora |
| — | **Fuzzing / property tests** | Regresión sin gastar LLM (`make fuzz`) | ✅ F1–F2 · `make fuzz` |
| — | **RBAC / OIDC** | Cada usuario ve solo lo permitido | ⏸ pausado |
| 1 | L2 gates (pause-HITL + schema) | Aprobación humana antes de actuar | Schema ✅ · HITL motor+Audit ✅ · **bandeja Operate / chat HITL postergada** |
| 2 | Tools runtime | Tools auditadas, sin doom-loops | ✅ A–C (doom UI, invocations, tool_policy) · MCP PoC ✅ |
| 3–6 | NHI, MCP policy, sandboxes, grants | Autonomía gobernada | Planificado · MCP `allowed_tools` ✅; egress FQDN ⏸ |
| 7–14 | Multi-tenant, FinOps, … | Ver backlog interno | Varios |

---

## Core OSS hoy

- Plataforma Go (Chi + eino + Bifrost + PostgreSQL 18), roles api/worker, UI Console **`/admin/*`** embebida.
- OpenAI-compatible **`/v1/responses`** (recomendado) y **`/v1/chat/completions`**, RAG híbrido, tools MCP/sandbox.
- **Evaluation (MVP):** datasets, suites, runs — Console `/admin/operate/eval-*`.
- **Self-host:** Docker Compose (default) o binarios + Compose deps; k3s = avanzado.
- Mapa core vs opcional: [`docs/PRODUCT_MAP.md`](docs/PRODUCT_MAP.md).

---

## Participar

- [`docs/ONBOARDING.md`](docs/ONBOARDING.md) · [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) · [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)
- Licencia: [`LICENSE`](LICENSE) · Seguridad: [`SECURITY.md`](SECURITY.md)
