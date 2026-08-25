# GratiaMesh — Playbook de desarrollo (seed)

## Stack backend

- Router: chi/v5
- Orquestación IA: cloudwego/eino
- LLM gateway: Bifrost OSS
- Vectores: pgvector + pg_trgm + fusión RRF en PostgreSQL

## Reglas de código Go

- Errores con `fmt.Errorf("contexto: %w", err)`
- `context.Context` siempre primer parámetro
- CRUD plano vía sqlc (`queries/*.sql`); operadores vectoriales solo en `internal/repository/vectorrepo/`
- **`internal/agents/*` no importa** `pgx`, `sqlc`, `internal/db` (excepto `memory/`)

## Frontend

- Astro 5 + Tailwind v4, JS vanilla (`is:inline`)
- Confirmaciones: `window.sofiaConfirm()`, nunca `window.confirm`

## Tests

- Go: `make test` con Postgres en `:5432` (`make port-forward-postgres` en k3s-dev)
- E2E: `make port-forward-api` + `make test-e2e`

## Convención de agentes en chat

Usar modelo `agent:{indicator}` o el campo `agent` en el body de chat. Ejemplos de indicadores seed: `gratia-assistant` (copiloto admin), `chat-assistant`, `code-assistant`, `support-rag`.

## Chunking de knowledge

Tika extrae texto; chunking por defecto ~800 tokens con solapamiento 100. Reindexar con `POST /api/v1/knowledge/{id}/reindex` tras subir documentos.
