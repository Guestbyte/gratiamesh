# Repository layout

GratiaMesh lives at the **repository root** (Go monorepo + embedded Astro UI).

| Path | Content |
|------|---------|
| `gratia-backend/` | Go API, Goose migrations, embedded UI (`internal/static/web/dist`) |
| `gratia-frontend/` | Astro 5 source; `make frontend-embed` syncs into backend |
| `deploy/compose/` | **Default OSS install** (Docker Compose, no clone required) |
| `deploy/k3s-dev/` | Advanced dev (k3s + Helm + air) |
| `docs/` | **Public** documentation — index [`README.md`](README.md) |
| `docs/private/` | **Internal** plans/ops (gitignored except `README.md`; also VPS `~/gratiamesh-private/`) |
| `fixtures/seed/` | Demo fixture (`make seed` in k3s-dev) |
| `presets/education/` | Education packs |
| `Makefile` | Build, tests, E2E, `compose-up`, `frontend-embed` |

**Quickstart (evaluate):** [`ONBOARDING.md`](ONBOARDING.md) · [`../deploy/compose/README.md`](../deploy/compose/README.md)

**Quickstart (contribute with clone):**

```bash
cp .env.example .env
make bare-compose-up
# Console: http://127.0.0.1:8080/admin/login
```

Advanced k8s: [`../deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md).
