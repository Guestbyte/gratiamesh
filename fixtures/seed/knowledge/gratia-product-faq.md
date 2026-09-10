# GratiaMesh — FAQ de producto (seed)

## Qué es GratiaMesh

GratiaMesh es una plataforma OSS (Apache-2.0) de orquestación de agentes IA y RAG. Un único binario Go sirve API REST y UI Astro embebida. PostgreSQL 17 almacena datos, vectores y cola de background jobs. Bifrost actúa como gateway multi-proveedor LLM.

## URLs de desarrollo local (k3s-dev)

- API + UI: https://gratiamesh.local
- OpenAI-compatible: https://gratiamesh.local/v1
- Login seed: `root` / `root`

## Credenciales seed

Usuario administrador por defecto tras migraciones: `root` / `root`. Cambiar en producción.

## Comandos habituales

- `cd deploy/k3s-dev && make dev` — despliega stack en k3s (air + hot reload)
- `make seed` — importa LLMs, knowledge y agentes demo desde `fixtures/seed/dev-baseline.json`
- `make logs-api` — logs del pod API

## Soporte al usuario

GratiaMesh **no** ofrece SLA comercial en la edición OSS. Para incidencias de despliegue local, revisar `make logs-api` y comprobar `https://gratiamesh.local/health`.

## Límites de la edición OSS

No incluye: conectores enterprise certificados, rotación automática de secretos multi-tenant, ni import/export completo de snapshots (roadmap fase 6).
