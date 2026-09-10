# Observability assets (Prometheus / Grafana)

Canonical plan: [`docs/PLAN_PROMETHEUS_GRAFANA.md`](../../docs/PLAN_PROMETHEUS_GRAFANA.md).

| Path | Role |
|------|------|
| `dashboards/*.json` | Official dashboards (source of truth) |
| `rules/gratiamesh-platform-health.yml` | Ops alert seed PromQL reference (§3.6-B); provisioned via Helm Grafana `rules.yaml` |
| `scripts/gen-official-dashboards.mjs` | Regenerates Overview / CISO / FinOps / Education |
| `../k3s-dev/helm/gratiamesh/files/observability/dashboards/` | Copy used by Helm `Files.Get` — keep in sync |
| Helm `observability.*` | Bundled Prometheus + Grafana (`make observability-up`) |

Official dashboards (folder **GratiaMesh / Official**):

| File | Avatar | Focus |
|------|--------|--------|
| `overview.json` | Platform | Process + HTTP/jobs (Prom) + **tokens/jobs/firings (PG)** |
| `ciso.json` | CISO | Guardrails/doom-loop (Prom) + **audit volume (PG)** |
| `finops.json` | FinOps | Token rates (Prom) + **usage_log rollups / top agents·users·models (PG)** |
| `education.json` | Education | Pedagogical quotas (Prom) + **classroom load (PG)** |
| `data-engineer.json` | Data Engineer | Ingest/size (Prom) + **knowledge health / job inventory (PG)** |
| `agent.json` | Agent | **Filtro Agent + time range**: usage, runs, tools, sessions, eval (PG) |

**Datasources provisionados:** Prometheus (default) + **GratiaMesh PG** (rol `gratiamesh_grafana` → schema `gratia_metrics`, migraciones `00082`/`00083`). Password: `observability.postgres.password` / `OBSERVABILITY_GRAFANA_PG_PASSWORD`.

**Fresh install:** with `observability.enabled=true` (or `make observability-up`), Helm provisions all Official JSONs from `files/observability/dashboards/` into Grafana. `make observability-up` always runs `observability-sync-dashboards` first, verifies the ConfigMap matches source uid/title/panel counts, restarts Grafana so `provision-heal` re-imports Official, and checks live SQLite titles. The API also gets `GRATIA_PROMETHEUS_URL` + `GRATIA_GRAFANA_PUBLIC_URL` so `gm_prometheus_query` / `gm_metrics_overview` work on new instances.

Plan Data Engineer: [`docs/PLAN_DATA_ENGINEER_DASHBOARD.md`](../../docs/PLAN_DATA_ENGINEER_DASHBOARD.md).

Regenerate + sync to Helm:

```bash
export PATH="$HOME/.nvm/versions/node/v22.12.0/bin:$PATH"
make observability-sync-dashboards
# then: make observability-up   # or helm upgrade
```

Or manually:

```bash
node deploy/observability/scripts/gen-official-dashboards.mjs
cp deploy/observability/dashboards/*.json \
  deploy/k3s-dev/helm/gratiamesh/files/observability/dashboards/
```
