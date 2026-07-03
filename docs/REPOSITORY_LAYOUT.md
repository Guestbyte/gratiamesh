# Repository layout (2026-07)

GratiaMesh **vive en la raíz** del repositorio (antes `v2/`).

| Ruta | Contenido |
|------|-----------|
| `gratia-backend/` | API Go + migraciones Goose + UI embebida (`internal/static/web/dist`) |
| `gratia-frontend/` | Astro 5 (fuente UI; `make frontend-embed` sincroniza al backend) |
| `deploy/k3s-dev/` | **Entorno dev local** (k3s + Helm + air hot reload) |
| `docs/` | Operación, OSS, educación, planes |
| `fixtures/seed/` | Fixture demo (`dev-baseline.json` → `make seed`) |
| `presets/education/` | Packs precreados |
| `legacy/python-v1/` | Stack Python/FastAPI archivado (tag `legacy/python-v1-final`) |
| `docker-compose.yml` | **Deprecado** — sustituido por `deploy/k3s-dev/` |
| `Makefile` | Build, tests, E2E, frontend-embed |

**Quickstart dev:**

```bash
cp .env.example .env
cd deploy/k3s-dev
make install && make mkcert-generate && make hosts-add
make dev && make seed    # opcional
```

→ https://gratiamesh.local (login `root` / `root`)

Si queda un directorio `v2/` residual (volúmenes Docker con permisos root), eliminarlo con `sudo rm -rf v2`.
