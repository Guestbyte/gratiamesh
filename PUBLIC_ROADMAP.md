# GratiaMesh — Roadmap público

> Resumen público del backlog. Detalle completo y estrategia: detalle de backlog en equipo (no publicado en el clon OSS).
> Última actualización: 2026-10-28.

---

## Prioridades (orden de trabajo)

> Cada prioridad se justifica por la **experiencia** que desbloquea (principio *experience-first*, [`docs/OPEN_SOURCE_STRATEGY.md`](docs/OPEN_SOURCE_STRATEGY.md) §0.5) — la tecnología es el medio, no el fin.

| # | Área | Experiencia que desbloquea | Estado |
|---|------|---------------------------|--------|
| — | **Tracing temporal de agentes** (armar en el editor, caduca solo; panel Operate) | "Veo cada paso del agente — LLM, tools, knowledge — y dónde se quedó en bucle" | 📋 propuesto — [`PLAN_AGENT_TRACING.md`](docs/PLAN_AGENT_TRACING.md) |
| — | **Red team** (apartado de Eval: agente RED genera el dataset, juez LLM marca fallos) | "Elijo un agente RED, estudia al destino, corre la eval y veo las preguntas que el juez dio por fallidas" | 📋 investigación — [`PLAN_AGENT_RED_TEAM.md`](docs/PLAN_AGENT_RED_TEAM.md) |
| — | **Blueprints de agente** (prompt y opciones, sin tools ni knowledge; el asistente también los crea) | "Guardo la conducta de un agente y la reutilizo; el acceso lo engancho después" | 📋 propuesto — [`PLAN_AGENT_BLUEPRINTS.md`](docs/PLAN_AGENT_BLUEPRINTS.md) |
| — | **Fuzzing / property-based testing** (palanca de verificación; `fuzz` judge en Eval) | "La plataforma aguanta entradas inesperadas sin romperse y sin gastar LLM" | 📋 propuesto — [`PLAN_FUZZING_PROPERTY_TESTS.md`](docs/PLAN_FUZZING_PROPERTY_TESTS.md) · prioridad alta |
| — | **Instalar GratiaMesh** (Compose + wizard; local o VPS; sin clone) | "En media hora tengo la plataforma y pruebo un agente con mis datos" — adopción OSS | **P0** ✅ `deploy/compose/` · **P1** wizard — [`PLAN_ADOPTION_ONE_COMMAND.md`](docs/PLAN_ADOPTION_ONE_COMMAND.md) |
| — | **Bare-metal / binary deploy** (Linux api+worker, deps compose, sin k8s obligatorio) | "Despliego en mi propio servidor sin k8s" — la soberanía se vuelve real para PYME/educación | **P0 activo** — [`PLAN_BARE_METAL_DEPLOY.md`](docs/PLAN_BARE_METAL_DEPLOY.md) · F0–F2 ✅ |
| — | **RBAC** (permisos, user groups, gate Admin UI) | "Cada persona ve y hace solo lo que le corresponde" — gobernanza fluida para CISO/platform | ⏸ pausado (retomar tras bare F0–F2) — [`PLAN_RBAC_AND_KEYCLOAK.md`](docs/PLAN_RBAC_AND_KEYCLOAK.md) |
| 1 | L2 gates (pause-HITL + ARS-1 + G3 schema) | "El sistema se detiene y pide aprobación humana antes de actuar" | Planificado |
| 2 | Tools runtime (tipos + executor) | "Mis herramientas corren donde debe, con auditoría y sin loops" | En curso — PoC MCP Fase 1 ✅ (auditoría + doom-loop); gate #4 pendiente |
| 3 | NHI A+B (sponsor + `ga_*` + run autónomo) | "Los agentes operan de forma autónoma con un responsable humano" | Planificado |
| 4 | MCP dinámica + admin gate | "Controlo qué tools pueden usar mis agentes, por política" | Planificado |
| 5 | Sandbox V1 + custom scripts | "Ejecuto código aislado sin tocar mi cluster" | Planificado |
| 6 | Grupos / PAR + NHI C grants | "Equipos con permisos graduales y trazabilidad" | Planificado |
| 7–14 | Tokens/tenant, financiación, … | Ver detalle privado · #10 CLI pivota a install binary · #14 Prom/Grafana ✅ |

## Estado del producto

- Plataforma Go (Chi + eino + Bifrost + PostgreSQL 18), pods api/worker **o** binarios bare Linux, UI Astro embebida.
- OpenAI-compatible (`/v1/chat/completions`, `/v1/responses`), RAG híbrido, tools MCP/sandbox.
- **Evaluation (MVP):** datasets versionados, suites, runs async, comparación vs baseline, schedule — UI Operate `/admin/operate/eval-*` · [`PLAN_AGENT_EVALUATION.md`](docs/PLAN_AGENT_EVALUATION.md).
- **Fuzzing / property-based testing (propuesto):** tercera palanca de verificación — `make fuzz` stdlib (0 deps), fuzzers LLM-generados, `fuzz` judge determinista en Eval, regresión permanente · [`PLAN_FUZZING_PROPERTY_TESTS.md`](docs/PLAN_FUZZING_PROPERTY_TESTS.md).
- **Tracing de agentes (propuesto):** ventana temporal por agente y panel de spans (petición, LLM, tools, knowledge, coste, doom-loop) · [`PLAN_AGENT_TRACING.md`](docs/PLAN_AGENT_TRACING.md).
- **Red team (investigación, apartado de Eval):** el admin elige un agente RED que estudia prompt, tools, knowledge y reglas del destino, genera el dataset, lanza la suite y lista las filas que el juez LLM marcó fallidas · [`PLAN_AGENT_RED_TEAM.md`](docs/PLAN_AGENT_RED_TEAM.md).
- **Blueprints de agente (propuesto):** plantilla de prompt y opciones de run, sin tools ni knowledge. El admin la guarda desde un agente; el widget puede crear otra. Aplicar copia, no hereda · [`PLAN_AGENT_BLUEPRINTS.md`](docs/PLAN_AGENT_BLUEPRINTS.md).
- **Self-host path:** plan bare-metal (binario + compose deps; k8s advanced) — [`PLAN_BARE_METAL_DEPLOY.md`](docs/PLAN_BARE_METAL_DEPLOY.md).
- Detalle de features: [`STATUS.md`](STATUS.md).

## Participar

- [`CONTRIBUTING.md`](docs/CONTRIBUTING.md) · [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)
- Licencia: [`LICENSE`](LICENSE) (Apache-2.0) · Seguridad: [`SECURITY.md`](SECURITY.md)
