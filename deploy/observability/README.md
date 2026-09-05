# Observability assets (Prometheus / Grafana)

Canonical plan: [`docs/PLAN_PROMETHEUS_GRAFANA.md`](../docs/PLAN_PROMETHEUS_GRAFANA.md).

| Path | Role |
|------|------|
| `dashboards/overview.json` | Official Overview dashboard (source of truth) |
| `../k3s-dev/helm/gratiamesh/files/observability/dashboards/` | Copy used by Helm `Files.Get` — keep in sync |
| Helm `observability.*` | Bundled Prometheus + Grafana (`make observability-up`) |

After editing `dashboards/overview.json`:

```bash
cp deploy/observability/dashboards/overview.json \
  deploy/k3s-dev/helm/gratiamesh/files/observability/dashboards/overview.json
```
