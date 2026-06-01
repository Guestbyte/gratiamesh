# Repository layout (2026-06)

GratiaMesh **vive en la raíz** del repositorio (antes `v2/`).

| Ruta | Contenido |
|------|-----------|
| `gratia-backend/` | API Go + migraciones Goose + UI embebida (`internal/static/web/dist`) |
| `gratia-frontend/` | Astro 5 (fuente UI; `make frontend-embed` sincroniza al backend) |
| `docs/` | Operación, OSS, educación, planes |
| `presets/education/` | Packs precreados |
| `legacy/python-v1/` | Stack Python/FastAPI archivado (tag `legacy/python-v1-final`) |
| `Makefile` | `make dev`, tests, build |

Quickstart: `cp .env.example .env && make secrets-init && make dev` → http://localhost:8080

Si queda un directorio `v2/` residual (volúmenes Docker con permisos root), eliminarlo con `sudo rm -rf v2`.
