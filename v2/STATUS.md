# Estado Actual del POC — GratiaMesh v2

> Última actualización: 2026-05-18
> Paridad SofIA: fases 0–5 (fase 6 gobierno diferida)

## TL;DR

- **Compila** (Go 1.25): `docker run ... golang:1.25-alpine go build .`
- **Migración 00004**: `data_retrievers`, `tools`, `mcp_servers`, `background_jobs`
- **LLM**: CRUD `/api/v1/llm/*` + sync a Bifrost en create/update/delete
- **Jobs**: cola `background_jobs` + runner en `server.Run()` + reconcile cada 5 min
- **RAG**: embedder Bifrost + `POST /api/v1/knowledge/{id}/search` + index tras upload/reindex
- **Datasources**: `POST /api/v1/datasources/{id}/probe`
- **Data retrievers / Tools / MCP**: CRUD REST + UI básica
- **Pendiente fase 6**: import/export, auditoría, API keys programáticas
- **Roadmap fuentes knowledge** (SharePoint, Git, SMB, SQL, web, …): [`docs/KNOWLEDGE_SOURCES_PLAN.md`](docs/KNOWLEDGE_SOURCES_PLAN.md)

## Verificación rápida

```bash
cd v2 && make dev
# Migraciones: se aplican solas al arrancar gratiamesh (goose embebido)

# Tests unitarios (Go 1.25+):
make test

# LLM + Bifrost
curl -X POST http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"root","password":"root"}' -c /tmp/gm.txt
curl http://localhost:8080/api/v1/llm -b /tmp/gm.txt

# Knowledge search (requiere embeddings y API key en Bifrost)
curl -X POST http://localhost:8080/api/v1/knowledge/{id}/search -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"query":"test"}'

# Datasource probe
curl -X POST http://localhost:8080/api/v1/datasources/{id}/probe -b /tmp/gm.txt
```

## Nuevos endpoints (fases 1–5)

| Método | Ruta |
|--------|------|
| POST | `/api/v1/knowledge/{id}/search` |
| POST | `/api/v1/datasources/{id}/probe` |
| CRUD | `/api/v1/data-retrievers`, `POST .../sync` |
| CRUD | `/api/v1/tools`, `PUT /api/v1/agents/{id}/tools` |
| CRUD | `/api/v1/mcp/servers` |
