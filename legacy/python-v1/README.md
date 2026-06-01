# GratiaMesh Python v1 (archivado)

Copia de la línea **Python 3.12 + FastAPI + Astro** antes de promover el monolito Go a la raíz del repositorio.

| Contenido | Descripción |
|-----------|-------------|
| `backend/` | API FastAPI (`/api/v1`, `/raw`) |
| `frontend/` | SPA Astro v1 |
| `docker-compose.yml` | Postgres 16, Redis, LiteLLM, MinIO, etc. |
| `Dockerfile` | Imagen `gratiamesh` uvicorn |
| `features/` | Especificaciones de features v1 |
| `Makefile.python-root` | Makefile raíz previo (parcialmente desalineado) |

Recuperación histórica: `git checkout legacy/python-v1-final -- backend` (ejemplo).

**No usar para desarrollo nuevo.** Ver [`../../README.md`](../../README.md).
