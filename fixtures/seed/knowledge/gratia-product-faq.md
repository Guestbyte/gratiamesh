# GratiaMesh — FAQ de producto (seed)

## Qué es GratiaMesh

GratiaMesh es una plataforma OSS (Apache-2.0) de orquestación de agentes IA y RAG. Un único binario Go sirve API REST y UI Astro embebida. PostgreSQL 17 almacena datos, vectores y cola River. Bifrost actúa como gateway multi-proveedor LLM.

## URLs de desarrollo local

- API + UI embebida: http://localhost:8080
- UI con hot reload: http://localhost:4321
- Bifrost: http://localhost:8082
- PostgreSQL: localhost:5432 (usuario `gratia`, contraseña `gratia`)

## Credenciales seed

Usuario administrador por defecto tras migraciones: `root` / `root`. Cambiar en producción.

## Comandos Makefile habituales

- `make dev` — levanta stack Docker Compose
- `make seed` — importa LLMs, knowledge y agentes demo desde `fixtures/seed/dev-baseline.json`
- `make dev-clean` — borra volúmenes de Postgres y object storage (instalación limpia)
- `make dev-reset` — dev-clean + dev + seed

## Soporte al usuario

GratiaMesh **no** ofrece SLA comercial en la edición OSS. Para incidencias de despliegue local, revisar logs del contenedor `gratiamesh` y comprobar `/health` y `/api/v1/ready`.

## Límites de la edición OSS

No incluye: conectores enterprise certificados, rotación automática de secretos multi-tenant, ni import/export completo de snapshots (roadmap fase 6).
