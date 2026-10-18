# PLAN_BARE_METAL_DEPLOY.md — Retorno a despliegue por binario (sin k8s obligatorio)

> **Estado (2026-10-04):** F0 + F1 + F2 **completados** — bare compose/systemd deps, binarios Linux amd64/arm64, sandbox remoto por URL + probe MCP en admin. El probe no añade autenticación ni envía el secreto MCP compartido; endpoints que la exijan requieren un diseño seguro de credenciales por endpoint. Siguiente wave aprobada: R3/G-1 (kill-switch global + circuit breaker Bifrost), en [`PLAN_PRODUCTION_READINESS.md`](PLAN_PRODUCTION_READINESS.md) §4.
> **Naturaleza:** simplificar entrega OSS y self-host: **procesos binario** (`api` + `worker`), deps por env (misma VM o remotas), sandboxes MCP opcionales por **URL + probe**.  
> **Relacionado:** [`DEPLOY.md`](DEPLOY.md) · [`../deploy/bare/README.md`](../deploy/bare/README.md) · [`PLAN_CLI_PLATFORM_INSTALL.md`](PLAN_CLI_PLATFORM_INSTALL.md) · [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) §12.4 · [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md) · [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) · [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md)

---

## TL;DR

Hoy el camino oficial es **k3s + Helm**. Eso encaja para plataforma/dev/HA, pero **eleva la barrera** para clientes OSS y VPS.

**Objetivo:** instalación típica =

```text
bin/gratia   GRATIA_ROLE=api
bin/gratia   GRATIA_ROLE=worker
(+ runners MCP opcionales, URL pegada en admin + probe)
+ Postgres / Bifrost / S3 / Tika?  → URLs en .env (local o otras VMs)
+ reverse proxy TLS opcional
+ deps compose: Postgres, Bifrost, S3, Tika?, **Prometheus?, Grafana?**
```

- **k8s opcional** (dev/HA/operator). Default OSS = binario + systemd.
- Prom/Grafana = **misma clase de deps** que PG/Bifrost (compose), no un stack aparte.
- **Servidor Gratia = Linux only** (api y worker; ver §6). CLI puede seguir multi-OS.
- Escala: UI **advise** topología-consciente (misma VPS ≠ “otro worker”).
- Sandboxes bare: **New → URL → probe** (sin register/heartbeat obligatorio).
- Cuello intensivo: **PG + Bifrost**, no el binario Go.

### Orden de ejecución (roadmap; F0–F2 implementados)

1. **F0** — `deploy/bare/` (systemd + Caddy + compose deps **PG18 pin/AIO** + profile observability scrape `:8080`/`:9091`) + docs `DEPLOY` bare-first.
2. **F1** — release binarios Linux amd64/arm64 (Go 1.26.8, `CGO=0`).
3. **F2** — sandbox admin: New → URL → probe.
4. **F3** — Operate capacity advice topología-consciente (§5).
5. **F4** — wizard setup inicial.
6. **F5** — CLI `platform install --mode=binary`.
7. **P1** (paralelo/después) — SSE retry jitter + kill cliente lento (§8).

Valor usable temprano: **F0+F1+F2**. PG18/uuidv7/AIO **ya están** en el producto (k3s); F0 solo los **consume** en el path bare.

---

## 1. Motivación

| Problema actual | Efecto |
|-----------------|--------|
| k3s obligatorio | Fricción OSS; VPS ~8 Gi “cómodo” |
| Imágenes + chart | Entrega pesada |
| Sandboxes = operator k8s | Sin cluster → 501 |
| Autoscaler asume Deployments | Ruido en bare |
| Wizard incompleto | Poca guía LLM/auth |

**Hipótesis:** con escala manual, el límite es **Postgres** (IOPS/RAM) y **Bifrost** (CPU/latency LLM), no Gratia.

---

## 2. Decisiones

| # | Tema | Decisión |
|---|------|---------|
| D1 | Path default OSS | **Bare metal / systemd + binarios Linux** |
| D2 | k8s / Helm | **Opcional** (dev, HA, sandboxes managed). Revisar D2 CLI install |
| D3 | Roles | `GRATIA_ROLE=api\|worker` sin cambio |
| D4 | Sandboxes bare | **URL + probe en admin** (crear/editar `internal_base_url` / `mcp_servers.url`). Sin register/heartbeat en MVP. k8s Deploy sigue en perfil cluster |
| D5 | Deps | Solo env/URL; misma VM o remotas |
| D6 | Escala UI | **Advise** según señales + topología; **no** “añade worker” ciego en monovm |
| D7 | Autoscale apply | Solo si operator k8s; bare = dry-run / off |
| D8 | OS servidor | **Solo Linux** amd64/arm64 para `gratia` (api+worker). Darwin/Windows **fuera** del soporte servidor |
| D9 | Wizard | Checklist post-install (JWT, LLM, S3, auth, password seed) |
| D10 | Compose deps | `deploy/bare/docker-compose.deps.yml` (PG18, Bifrost, Seaweed, Tika, Prom/Grafana). **DEV default:** `make bare-compose-up` = api/worker **Air** (`docker-compose.api.dev.yml`). Smoke: `bare-compose-prod` (imágenes). Host fallback: `bare-dev`. k3s-dev = advanced |
| D11 | Tika | Opcional; bare recomienda `extraction_mode=internal` si aplica |
| D12 | Metrics | `/metrics` siempre (api + **worker `:9091`**). Auth scrape Bearer `metrics.view`. Prom+Grafana arrancan con el stack compose. Operate in-app no exige Grafana |
| D13 | Proxy TLS | **Caddy** (single-binary, TLS automático) como reverse proxy recomendado; Nginx/otro válido |
| D14 | Postgres en bare | Pin **`pgvector/pgvector:0.8.6-pg18`**. Volume **`/var/lib/postgresql`** (no `/…/data`). `io_method=worker` default; `io_uring` solo kernel reciente. uuidv7 vía Goose al boot (`00091`). Managed PG 16/17 aún “posible” hasta que release notes OSS fijen mínimo 18 ([`PLAN_POSTGRES_18`](PLAN_POSTGRES_18.md) D2) — el **compose bare pinnea 18** |

---

## 3. Arquitectura objetivo

```text
                    ┌──────────────────────────────────────┐
                    │  Cliente / reverse proxy (:443)      │
                    └──────────────────┬───────────────────┘
                                       │
                    ┌──────────────────▼───────────────────┐
                    │  gratia (api)                        │
                    │  chat, UI, encola jobs, llama MCP    │
                    └──────────┬─────────────┬─────────────┘
                               │             │
                               ▼             ▼
                    ┌──────────────────┐  ┌────────────────────┐
                    │ gratia (worker)  │  │ MCP runners        │
                    │ background_jobs  │  │ (proceso externo)  │
                    │ NO habla MCP*    │  │ URL en admin+probe │
                    └────────┬─────────┘  └────────────────────┘
                             ▼
                    Postgres · Bifrost · S3 · Tika?
                    
   * Excepción menor: jobs de autoscale sandbox solo si operator k8s.
```

### 3.1 Worker ↔ MCP runners

**El worker de jobs no se comunica con los runners MCP en el camino normal.**

| Quién | Habla con MCP runner |
|-------|----------------------|
| **api** (agente / tool `mcp` / test admin) | Sí → `mcp_servers.url` + `X-Gratia-MCP-Key` |
| **worker** (`background_jobs`) | No (ingest, reindex, reconcile Bifrost, sync knowledge, …) |
| Runner → api | Opcional: pull de snapshot publicado (`/sandboxes/by-name/…/published`) con la publish key |

Los runners son **sidecars de tools**, no réplicas del worker.

### 3.2 Qué no cambia

- Mismo módulo; migraciones al boot; UI embebida en api.
- Contrato MCP por URL (independiente de k8s).

---

## 4. Variables mínimas

| Variable | Obligatoria | Notas |
|----------|-------------|--------|
| `GRATIA_ROLE` | sí | `api` \| `worker` |
| `DATABASE_URL` | sí | PG **18** + pgvector (pin compose `0.8.6-pg18`; [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)). Migraciones Goose (incl. uuidv7) al boot |
| `JWT_SECRET` | sí | ≥32 chars |
| `BIFROST_BASE_URL` | para LLM | |
| `S3_*` | si knowledge/adjuntos | |
| `TIKA_BASE_URL` | no | Solo mode `tika` |
| `PORT` / metrics | no | api HTTP default `:8080`; worker metrics **`:9091`** ([`PLAN_PROMETHEUS_GRAFANA`](PLAN_PROMETHEUS_GRAFANA.md) D5) |
| `GRATIA_MCP_PUBLISH_KEY` | si runners usan snapshot/auth | |
| `GRATIA_SANDBOX_OPERATOR` | no | Vacío/noop en bare; `k8s` solo con cluster |

---

## 5. Admin UI: monitorización y consejo de escala

### 5.1 Principio

En **una sola VPS** (api + worker + a menudo deps), clonar otro proceso worker **casi no aporta capacidad nueva**: compiten por el mismo CPU/RAM. Un worker ya paraleliza jobs (`max_concurrent_jobs`, default **4**, máx. 64).

Gratia **no reserva** toda la VPS (salvo cgroups systemd); igual, el techo es el host.

### 5.2 Árbol de sugerencias (recomendación de producto)

| Señales | Consejo UI (bare) |
|---------|-------------------|
| Cola profunda + CPU **baja** en el host del worker | **Sube `max_concurrent_jobs`** (settings) — mismo proceso |
| Cola profunda + CPU **alta** / RAM al límite | **VM más grande** o **mover worker** a otra máquina; no “otro worker aquí” |
| Latency/errores LLM altos, cola OK | Cuello **Bifrost** / proveedor — no escalas Gratia |
| PG lento / locks / IOPS | Cuello **Postgres** — upsizing o VM dedicada |
| API 5xx / saturación HTTP, workers OK | Segunda **api** detrás del proxy **o** VM más grande |
| Solo si topología **multi-host** y cola alta con CPU holgada en un host | “Arranca otro worker **en otro host**” + unidad systemd ejemplo |
| Sandbox URL falla probe | “Runner no alcanzable — revisa proceso/URL/firewall” |
| Perfil k8s + operator | Mantener apply HPA/autoscaler actual |

**Nunca** `kubectl scale` / Docker scale desde el monolito en bare. Solo advise + deep-links a settings/docs.

### 5.3 Topología (mínimo viable)

- Setting o detección blanda: `deployment_topology=single_host|multi_host` (default `single_host` en bare).
- Con `single_host`, **ocultar** copy “añade otro worker en esta máquina”.

Complejidad: `M` · ~250–400 LOC · riesgo bajo · Operate + settings + i18n.

---

## 6. OS: Linux only para el servidor

**Decisión D8:** el producto servidor (**api + worker**) se declara compatible solo con **Linux** (amd64/arm64).

Razones:

- Worker es **obligatorio** para ingest/RAG/jobs; sin worker la plataforma no “vive” en producción.
- DuckDB / CGO worker y ops reales (systemd, cgroups, distroless) son Linux-first.
- Darwin/Windows como target de servidor añaden soporte y CI sin beneficio OSS primario (self-host = VPS Linux).
- El **CLI** `gratiamesh` sí puede seguir multi-OS (gestión remota de una instancia Linux).

| Artefacto | Linux | Darwin / Windows |
|-----------|-------|------------------|
| `gratia` (api/worker, `CGO=0`) | ✅ release | ❌ no soportado (no publicar) |
| `gratia` + DuckDB (`CGO=1`) | ✅ opt-in | ❌ |
| Runners MCP (Go/Py) | ✅ | docs “por tu cuenta”; sin SLA |
| CLI | ✅ | ✅ (cliente) |

**MVP release:** `linux/amd64` + `linux/arm64`, tarball + SHA256. Sin fase Darwin/Windows servidor.

**Toolchain:** Go **1.26.8+** (mismo pin que k3s/Docker; `make go-update`). Release flags: `CGO_ENABLED=0` (api), `-tags duckdb` + CGO=1 solo para worker con DuckDB.

Tamaños/tiempos medidos (ref. 2026-09-08, amd64, UI embed ~13 Mi): api ~**109 MiB** / ~2.5 min frío; worker+DuckDB ~**160 MiB**; gzip api ~34 MiB.

---

## 7. Métricas, Prometheus, Grafana (bare)

### 7.1 Sí: como las demás deps

Prometheus y Grafana **no son un producto aparte**. En bare van en el **mismo compose de dependencias** que Postgres / Bifrost / S3 / Tika:

```bash
# núcleo
make bare-deps-up
# núcleo + observability
make bare-deps-up OBSERVABILITY=1
# o: docker compose --profile observability up -d
```

| Servicio en compose | ¿Default? | Rol |
|---------------------|-----------|-----|
| postgres (`0.8.6-pg18`) | sí | datastore; ver §7.3 |
| bifrost | sí | LLM gateway |
| seaweedfs / minio | sí | S3 |
| tika | no | extracción legacy |
| **prometheus** | **no** (profile) | scrape host → **api `:8080/metrics`** + **worker `:9091/metrics`** (Bearer `metrics.view`) |
| **grafana** | **no** (profile) | datasource → prometheus; dashboards Official (`make observability-sync-dashboards`); `postgresVersion: 1800` |

Gratia (api/worker) **sigue fuera del compose** (binario/systemd); solo se scrapean sus `/metrics`.

Alinear semántica con [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md) (Bearer `metrics.view`, opt-in, scrape api+worker). En k3s sigue `make observability-up`.

| Capa | Notas |
|------|--------|
| **Operate in-app** | Funciona **sin** levantar Prom/Grafana |
| **Scale advice (§5)** | No depende de Prom |
| **Con profile observability** | Misma UX mental que “deps up”: un comando más |

### 7.2 Qué no hacer

- No exigir Prom/Grafana para instalar Gratia.
- No meter Grafana dentro del binario.
- No inventar otro orquestador solo para métricas.

### 7.3 Postgres en compose bare (alineado PG18)

Checklist obligatorio del servicio `postgres` en `docker-compose.deps.yml`:

| Ítem | Valor |
|------|--------|
| Image | `pgvector/pgvector:0.8.6-pg18` (no tag flotante `pg18`) |
| Volume mount | **`/var/lib/postgresql`** — montar en `/var/lib/postgresql/data` **aborta** el contenedor PG18+ |
| AIO | `-c io_method=worker` (portable). `io_uring` solo si kernel lo soporta (ops bare; ver [`OPERATIONS.md`](OPERATIONS.md)) |
| Extensiones | `vector`, `pg_trgm`, `pgcrypto` (+ `pg_stat_statements` opcional) + schemas `gratia`, `bifrost` |
| App | No config extra: Goose aplica `uuidv7()` defaults (`00091`) al arrancar api/worker |

Complejidad: `S`–`M` / ~compose + scrape config + docs / bajo. Vive en **Fase 0**.

---

## 8. Lecciones single-box (Ark Protocol, 2026-08-29)

Referencia: *“I Serve 10,000 Live Users On One 4-Core Server. No Redis, No Kubernetes”* (Ark Protocol). No aplica 1:1 (SQLite single-writer vs nuestro Postgres multi-escritor), pero valida varias decisiones del plan y aporta refinamientos baratos.

### 8.1 Qué refuerza el plan

| Lección | Impacto en bare |
|---------|-----------------|
| **systemd sustituye a k8s** (restart, logs, memory limits, startup order, health) | **F0 tal cual**: `Restart=always` + `MemoryMax` + `LimitNOFILE` en las units; deploy = build + copy + restart |
| **Caddy** single-binary + TLS automático como proxy | **D13**; servicio en compose deps o systemd. Coherente con entrega por binarios |
| **Sin Redis** — map+RWMutex en proceso (~200ns) vs Redis (~400µs) | GratiaMesh ya es sin-Redis. Si se plantea caché/pub-sub: con **1 proceso api** un map en proceso gana; api y worker no comparten memoria (correcto, roles distintos) |
| **Backup nunca restaurado = rumor** | bare: `pg_dump` → object storage cada X + **restauración semanal en scratch** (ya en `DEPLOY.md`; hacerlo ritual en docs bare) |

### 8.2 Refinamientos a incorporar

1. **Retry con jitter en clientes SSE** (chat end-user `/app`): al caer el api, los clientes reintentan en lockstep → stampede. Añadir backoff con multiplicador aleatorio en el reconectar del frontend.

```js
const base = Math.min(1000 * 2 ** n, 30000)
setTimeout(open, base * (0.5 + Math.random()))
```
   Referencia: `docs/PLAN_END_USER_CHAT.md`. **P1**, no bloquea bare.

2. **Kill cliente SSE lento** en el fan-out: un `default: c.kill()` (cut loose) evita que un socket malo frene a los demás. Hardening del path SSE existente.

3. **Limitar `MemoryMax`/`LimitNOFILE`** en las units api/worker — primera línea de contención en bare (el artículo lo usa donde k8s ponía limits).

### 8.3 Qué NO copiar (y por qué está bien)

| Él | GratiaMesh | Por qué |
|----|-----------|--------|
| SQLite single-writer | **Postgres** | jobs RAG / workers = multi-escritor; PG correcto |
| Todo-en-un-proceso | api + worker separados | el worker de jobs necesita su proceso (rol), no es “más boxes” |
| 1 box = 1 failure domain | igual | ya asumido: bare sin HA; backup = plan de recuperación |

---

## 9. Sandboxes bare: New + URL + probe (simple)

Sustituye el diseño “register + heartbeat” del borrador anterior para MVP.

### 8.1 Flujo admin

1. Admin **New sandbox** (o editar).
2. Campo **MCP base URL** (ej. `http://127.0.0.1:9100/mcp`).
3. **Probe** (initialize / `tools/list` o health MCP) → OK/FAIL + latencia.
4. Si OK: persistir `internal_base_url`, enlazar/crear `mcp_servers` con esa URL, `status=running` (o `connected`).
5. Publish de commands/snapshot sigue igual (runner ya levantado por el operador tira del snapshot si lo necesita).
6. Botones Deploy/Stop/Logs k8s: ocultos o disabled en bare con tooltip “requiere operator k8s”.

### 8.2 Qué gana / qué pierde

| Gana | Pierde (aceptable en bare) |
|------|----------------------------|
| Cero protocolo register | “Connected” no es heartbeat vivo — el **probe on-demand** (o probe periódico ligero desde api) basta |
| UX alineada con “trae tu proceso” | No auto-descubrimiento de runners |
| Menos LOC / menos superficie | Logs/restart remotos sin k8s |

Probe periódico opcional (cron 60s desde api, status stale si falla) — **P1**, no bloquea MVP.

Complejidad MVP: `S`–`M` · ~150–250 LOC · riesgo bajo · handlers sandboxes + UI form + probe endpoint (parte ya existe en test MCP).

---

## 9. Wizard de configuración inicial

Sin cambio de intención: password seed, Bifrost, S3, extracción, auth local, checklist health/ready/worker vivo.

Complejidad: `L` · ~500–800 LOC · riesgo medio.

---

## 10. Fases y complejidad

| Fase | Alcance | Estimación |
|------|---------|------------|
| **0** | `deploy/bare/` (env, **systemd `MemoryMax`/`LimitNOFILE`**, **Caddy**, **compose deps PG18+pin/AIO**, profile observability scrape api+worker) + `DEPLOY.md` bare-first | `S`–`M` / ~300 / bajo |
| **1** | Release binarios **linux** amd64+arm64 (`CGO=0`) | `M` / ~100 CI / medio |
| **2** | Sandbox UI: URL + probe; ocultar deploy k8s en bare | `S`–`M` / ~200 / bajo |
| **3** | Operate capacity advice (§5) + flag topología | `M` / ~300 / bajo |
| **4** | Wizard setup | `L` / ~600 / medio |
| **5** | CLI `platform install --mode=binary` | `L` / ~500 / medio |
| **P1** | SSE retry jitter + kill cliente lento (§8.2) | `S`–`M` / ~150 / medio / chat SSE |

**Fuera de MVP:** Darwin/Windows servidor, register/heartbeat sandbox, operator-docker, autoscale apply sin k8s, DuckDB fuera de Linux.

---

## 11. Checklist de implementación

### Backend

- [ ] Boot bare documentado (noop operator).
- [ ] Sandbox create/update acepta URL; endpoint **probe**; status según probe.
- [ ] Scale-advice API (cola + reglas §5; respeta `single_host`).
- [ ] Wizard `setup_completed` + probes.

### Frontend

- [ ] Sandboxes: form URL + botón Probe; sin Deploy k8s en bare.
- [ ] Operate: Capacity con árbol de consejos §5.
- [ ] Wizard post-login.

### Deploy / release

- [ ] `deploy/bare/**` + Makefile `bare-*` (deps ± observability, Caddy, systemd hardening)
- [ ] Compose postgres: pin `0.8.6-pg18`, mount `/var/lib/postgresql`, `io_method=worker`
- [ ] Scrape jobs: api `:8080` + worker `:9091` + Bearer `metrics.view`
- [ ] GoReleaser **linux only** / Go 1.26.8 para `gratia`
- [ ] Docs: Linux required; k8s = advanced; Prom/Grafana = deps opt-in; bare compose ≠ “compose app”
- [ ] Docs bare: ritual backup (pg_dump→object storage + restore semanal en scratch)

### CLI

- [ ] Reabrir D2: binary-first Linux; k3s opcional
- [ ] `platform doctor` sin kubectl

---

## 12. Requisitos cliente (simplificados)

| Antes | Después |
|-------|---------|
| k3s, Helm, mkcert | Binario Linux + `.env` |
| ~8 Gi | ~4 Gi si Tika off / S3 remoto |
| Registry | Tarball |
| Operator MCP | Proceso propio + URL en admin |

Deps mínimas: **PostgreSQL 18+pgvector** (compose pin `0.8.6-pg18`; managed 16/17 aún posible hasta min OSS — [`PLAN_POSTGRES_18`](PLAN_POSTGRES_18.md) D2), **Bifrost**, **S3-compatible**.

---

## 13. Riesgos

| Riesgo | Mitigación |
|--------|------------|
| Dos paths bare + k8s | Bare default docs; k8s advanced; CI ambos |
| “Añade worker” en monovm confunde | Reglas §5 + `single_host` |
| Probe ≠ liveness continuo | Probe on-demand + P1 periódico |
| Clientes Mac quieren servidor local | Docs: Linux VM/container; CLI desde Mac OK |
| Drift CLI install k3s | Actualizar D2 |

---

## 14. Verificación

- [ ] Ubuntu limpia: tarball → api+worker → login.
- [ ] Deps remotas por URL → health OK.
- [ ] Sandbox: New + URL + probe OK → tool MCP desde agente.
- [ ] UI single_host: cola alta recomienda `max_concurrent_jobs`, no segundo worker local.
- [ ] `/metrics` scrapable en api **y** worker `:9091`; Operate metrics sin Grafana.
- [ ] Compose PG: `SHOW server_version` 18.x; `SHOW io_method`; volume path OK.
- [ ] k3s-dev / `make prod` sin regresión.

---

## 15. Relación con otros planes

| Plan | Acción |
|------|--------|
| `PLAN_CLI_PLATFORM_INSTALL` | D2 → binary Linux MVP; `--mode=k3s` opt; datos = PG18 |
| `PLAN_POSTGRES_18` | ✅ A–C hechos; bare F0 **consume** pin/mount/AIO; D2 managed 16/17 documentado |
| `SANDBOX_PLAN` §12.4 | Bare = URL+probe (simplifica register-only) |
| `PLAN_INTERNAL_AUTOSCALER` | Bare: Decide* → advice; Apply* solo k8s |
| `PLAN_PROMETHEUS_GRAFANA` | Compose/opt-in bare; scrape api+`:9091` worker + Bearer |
| `DEPLOY.md` | Bare Linux primero; k8s advanced; compose solo deps bare |

---

## 16. Resumen ejecutivo

Bare metal = **Linux binarios** api/worker, deps por parámetro, sandboxes = **pegar URL y probe**, métricas in-app + Prom/Grafana opt-in, UI que **no** sugiere otro worker en la misma VPS saturada sino concurrencia / upsizing / deps. Worker **no** es el path MCP (lo es la api). Sin promesa Darwin/Windows servidor.

Complejidad programa (fases 0–5): ~`L`–`XL` agregado; valor temprano en **0+1+2** (`S`/`M`).
