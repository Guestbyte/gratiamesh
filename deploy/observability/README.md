# Observability assets (Prometheus / Grafana)

Canonical plan: [`docs/PLAN_PROMETHEUS_GRAFANA.md`](../../docs/PLAN_PROMETHEUS_GRAFANA.md).

| Path | Role |
|------|------|
| `dashboards/*.json` | Official dashboards (source of truth) |
| `scripts/gen-official-dashboards.mjs` | Regenerates Overview / CISO / FinOps / Education |
| `../k3s-dev/helm/gratiamesh/files/observability/dashboards/` | Copy used by Helm `Files.Get` — keep in sync |
| Helm `observability.*` | Bundled Prometheus + Grafana (`make observability-up`) |

Official dashboards (folder **GratiaMesh / Official**):

| File | Avatar | Focus |
|------|--------|--------|
| `overview.json` | Platform | Process, DB pool, HTTP, jobs, RAG, agents/tokens, context, graph, eval |
| `ciso.json` | CISO | Guardrails, doom-loop, RAG degraded, context pressure, eval fails |
| `finops.json` | FinOps | Token rates, quota/spend-cap, model top-k (PG rollups = F3) |
| `education.json` | Education | Pedagogical quotas, run cutoffs, classroom load |

**Fresh install:** with `observability.enabled=true` (or `make observability-up`), Helm provisions all four JSONs from `files/observability/dashboards/` into Grafana. The API also gets `GRATIA_PROMETHEUS_URL` + `GRATIA_GRAFANA_PUBLIC_URL` so `gm_prometheus_query` / `gm_metrics_overview` work on new instances.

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
