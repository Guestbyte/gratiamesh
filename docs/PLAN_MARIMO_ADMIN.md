# PLAN_MARIMO_ADMIN.md — Marimo embebido en admin (viabilidad)

> **Estado:** **Descartado para el core** (2026-09-05) · spike futuro opcional documentado abajo  
> **Complejidad (doc):** `S` · **Riesgo:** bajo (solo decisión)  
> **Refs:** Operate metrics · roadmap **#14** Grafana ([`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) · [`PLAN_ALERTS.md`](PLAN_ALERTS.md) fase 7) · FinOps [`PLAN_FINOPS_TOKEN_QUOTAS.md`](PLAN_FINOPS_TOKEN_QUOTAS.md)

---

## 0. Veredicto

**No embeber Marimo en el admin Go** ni como WASM estático “conectado a Postgres”.

| Objetivo admin | Camino de producto |
|----------------|--------------------|
| KPIs / time-series / anomaly ROI | Operate nativo + **Grafana (#14)** |
| Gestión avanzada (CRUD, jobs, RBAC) | UI/API Go (`metrics.view`, `ui.admin_access`, …) |
| Exploración SQL ad-hoc (power user) | **Fuera de core**; spike sidecar opcional (§4) |

---

## 1. Matriz de enfoques

| Enfoque | ¿PG privado? | ¿Encaja stack? | Conclusión |
|---------|--------------|----------------|------------|
| WASM / `html-wasm` / iframe molab | No (Pyodide; sin drivers PG a red privada) | Sí como static, inútil para datos vivos | **No** |
| `marimo run` / ASGI en el pod api | Sí | Rompe distroless / Go-only | **No** |
| Sidecar Python + Traefik + iframe | Sí (SQLAlchemy) | Pod aparte; auth/WS propios | Solo **spike** (§4) |
| Grafana + Prometheus scrape | Vía `/metrics` | Plan dedicado | **Sí** ([`PLAN_PROMETHEUS_GRAFANA`](PLAN_PROMETHEUS_GRAFANA.md)) |

---

## 2. Por qué no en el core

1. **Runtime:** api = binario Go, imagen `distroless/static:nonroot`. Sin intérprete Python.
2. **UI:** Astro prerender + `go:embed` — no hay servidor de notebooks en proceso.
3. **WASM ≠ Postgres interno:** el cluster PG no es alcanzable desde el browser; DuckDB/HTTP no sustituye el datastore.
4. **Auth:** JWT cookie `SameSite=Strict` + RBAC en handlers. Iframe cross-origin no hereda sesión sin reverse-proxy same-site.
5. **Gestión vía SQL:** DML directo a `gratia.*` **bypassea** permisos, auditoría y validación de API — anti-patrón frente a Operate/Manage.

Marimo server *sí* soporta SQL/Postgres (`mo.sql` + SQLAlchemy / env `PG*`) y deploy ASGI con middleware propio; eso es **otro servicio**, no embed en GratiaMesh.

---

## 3. Qué ya cubre el producto (sin Marimo)

- Operate: `/admin/operate/overview`, `metrics`, jobs/DLQ, autoscaling, eval.
- APIs: `GET /api/v1/dashboard/*`, `/api/v1/metrics/*`, `GET /metrics` (Prom).
- Analytics avanzado planificado: **#14** [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) (fase 7 en [`PLAN_ALERTS.md`](PLAN_ALERTS.md)).

---

## 4. Spike futuro (opcional, no roadmap)

Solo si un admin necesita **notebook SQL read-only** y Grafana no basta. Criterios:

| Criterio | Requisito |
|----------|-----------|
| Deploy | Pod/sidecar Python aparte; **no** en imagen api |
| DB | Rol PG **solo SELECT** sobre vistas/métricas (no tablas operativas / secretos) |
| Auth | Same-site Traefik + gate `metrics.view` (middleware ASGI); sin token público |
| Modo | `marimo run` (app), no `edit` multi-usuario libre |
| Writes | **Prohibidos** — gestión sigue en API Go |
| Prod default | **Off** (opt-in k3s-dev / chart feature flag) |

**No-go del spike:** DML, embed en distroless, WASM “con PG”, sustituir Grafana #14.

Estimación si se abre: Complejidad `M`–`L` / ~helm+auth+notebooks / riesgo medio (auth+WS) / superficie `deploy/` + docs / verificación: iframe Operate + SELECT-only smoke.

---

## 5. Anti-patrones

- Embeber Marimo WASM en Astro esperando queries a Postgres.
- Meter Python en la imagen api/worker.
- Dar a un notebook la misma `DATABASE_URL` de escritura que usa gratiamesh.
- Usar Marimo como capa de “gestión avanzada” en lugar de handlers RBAC.
