# Testing

How to run checks after code changes. Prefer [`Makefile`](../Makefile) targets.

---

## Prerequisites

| Need | Used by |
|------|---------|
| PostgreSQL `:5432` (user `gratiamesh`) | `make test`, most integration tests |
| API on `:8080` | Playwright E2E |
| Node ≥ 22.12 | `make frontend-embed`, E2E |
| `OPENROUTER_API_KEY` (optional) | `make seed` in k3s-dev only |

Cloud agent / bare host: `make bare-compose-up` then:

```bash
DATABASE_URL='postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public' make test
```

---

## Common targets

| Target | Scope |
|--------|--------|
| `make lint` | go vet (+ staticcheck when installed) |
| `make test` | `go test ./...` (needs DATABASE_URL) |
| `make test-v` | verbose |
| `make test-race` | race detector (concurrency changes) |
| `make frontend-embed` | sync Astro → embed (required after UI edits) |
| `make test-e2e` | Playwright (embed + waits for health) |
| `make test-e2e-targeted E2E_ARGS='e2e/console/…'` | single spec |
| `make fuzz` | property/fuzz targets (stdlib) |

**Minimal bar:** `make lint` + package-scoped `go test` for touched code. Full `make test-all` before release-quality changes.

**CI (GitHub Actions):**
- `.github/workflows/ci-go.yml` — `go vet` + `go test ./...` **without** Postgres (DB cases `t.Skip`) + agents boundary + CLI tests (`main` + PRs).
- `.github/workflows/ci-security.yml` — Trivy filesystem (`vuln,secret`, HIGH/CRITICAL, ignore-unfixed) on backend + CLI; `govulncheck` informational (`continue-on-error`).
- `.github/workflows/docker-publish.yml` → job `trivy-images` — after Hub push, scans `:api` / `:worker` / `:sandbox-operator` / `:mcp-go` (same severity rules). Local: `make trivy-container`.

---

## E2E

Config: `gratia-frontend/playwright.config.ts`. Seed login: `root` / `root`.

Console flows: `gratia-frontend/e2e/console/`. Confirm dialogs: click `#app-confirm-ok`, not native `window.confirm`.

---

## Boundaries (agents)

```bash
cd gratia-backend && go test ./internal/agents/ -run TestBoundaryAgentsNoPersistence
```

Agents must not import persistence except via `internal/agents/memory`.
