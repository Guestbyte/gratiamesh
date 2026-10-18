# Draft: Bifrost integration review

## Requirements (confirmed)
- User wants to revisit plans `gratiamesh-v2-go-bifrost-poc-mejorado.md` and `pmv-gratia-v2.md` focusing on Bifrost integration.
- Playground version should not implement user control/auth because Bifrost will not include that.
- Registration flow for provider/model keys must live in Bifrost for now.
- Priority is to validate everything inside the playground before tackling the full-stack plan.

## Technical Decisions
- Plan `gratiamesh-v2-go-bifrost-poc-mejorado` asume autenticación de usuarios (T4) y UI embebida, con reconciler declarativo entre tablas `gratia.llm_providers` y el estado real de Bifrost.
- PMV `pmv-gratia-v2` plantea un backend Go sin frontend ni auth, enfocado en exponer proxies hacia Bifrost (providers, modelos, chat completions) usando Docker Compose con Bifrost y PostgreSQL.

## Research Findings
- Plan mejorado establece tareas T3 y T7 para configurar Bifrost sobre PostgreSQL compartido y crear un reconciler controlador que sincroniza proveedores declarados en Gratia con Bifrost.
- El mismo plan incluye T4 (Auth & Users) y múltiples tareas de gobierno y UI que podrían ser redundantes para un playground sin control de usuarios.
- El PMV evita auth y centra la API en exponer `/v1/providers`, `/v1/models` y `/v1/chat/completions` como proxies directos hacia Bifrost, manteniendo sólo el CRUD de providers en Bifrost.
- Ambos planes contemplan PostgreSQL con pgvector, pero sólo el plan mejorado detalla orquestación completa (River, eino, knowledge ingest) que quizá exceda el alcance actual del playground.

## Open Questions
- ¿Debemos adaptar el plan grande para excluir autenticación y UI en esta fase o mantenerlo para iteraciones posteriores?
- ¿El playground debe seguir usando PostgreSQL compartido con Bifrost como en el plan grande o basta con SQLite efímero como el PMV?
- ¿Qué funcionalidades mínimas debe cubrir el playground además del registro de providers/modelos y chat completions?

## Scope Boundaries
- INCLUDE: Review of plan #1 (`gratiamesh-v2-go-bifrost-poc-mejorado.md`) and plan #2 (`pmv-gratia-v2.md`) with emphasis on Bifrost integration details.
- EXCLUDE: Any new plan generation or implementation until requirements clarified.
