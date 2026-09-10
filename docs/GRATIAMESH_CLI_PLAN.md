# GratiaMesh CLI — Plan de implementación

> **Estado:** propuesta (2026-06-05)  
> **Binario:** `gratiamesh`  
> **Carpeta fuente:** `gratiamesh-cli/` (raíz del monorepo)  
> **UX:** estilo kubectl — `gratiamesh <verbo> <recurso> [nombre]`

---

## Tabla de contenidos

1. [Contexto y objetivos](#1-contexto-y-objetivos)
2. [Arquitectura](#2-arquitectura)
3. [Autenticación y configuración](#3-autenticación-y-configuración)
4. [Comandos y verbos](#4-comandos-y-verbos)
5. [Salud (`health`)](#5-salud-health)
6. [Logs (`logs`)](#6-logs-logs)
7. [Ayuda (`help`)](#7-ayuda-help)
8. [Backup y restore](#8-backup-y-restore)
9. [Cambios en la API](#9-cambios-en-la-api)
10. [Cliente HTTP y registry](#10-cliente-http-y-registry)
11. [Instalación multi-plataforma](#11-instalación-multi-plataforma)
12. [Buenas prácticas](#12-buenas-prácticas)
13. [Roadmap](#13-roadmap)
14. [Archivos a crear/modificar](#14-archivos-a-crearmodificar)
15. [Checklist de implementación](#15-checklist-de-implementación)

---

## 1. Contexto y objetivos

### Situación actual

| Hoy | Limitación |
|-----|------------|
| [`Makefile`](../Makefile) | Operación dev/ops local (compose, build, tests) |
| [`scripts/seed-import.sh`](../scripts/seed-import.sh) | curl + jq + cookie jar |
| UI Astro embebida | Gestión humana, no automatización |
| **Sin CLI** | No hay binario cliente para CI/CD ni operadores |

### Objetivo

Un binario **`gratiamesh`** que gestione GratiaMesh **completo vía REST API**:

- CRUD de agents, knowledge, llms, users, jobs…
- Subida de ficheros a knowledge
- Análisis de salud operativo
- Logs de actividad y tareas
- Backup/restore orquestado desde el servidor
- Auth dual: JWT interactivo + API key `sl_*` para CI

### Principios de diseño

1. **kubectl-style:** verbo primero, recurso como argumento (`gratiamesh get agents`).
2. **`get` = tabla** por defecto; JSON/YAML solo con `-o` explícito; sin `describe`.
3. **CLI separado del backend:** carpeta `gratiamesh-cli/`, módulo Go propio, solo HTTP.
4. **Naming producto:** binario `gratiamesh`, env `GRATIAMESH_*`, config `~/.config/gratiamesh/`.
5. **`gratiamesh api`** como escape hatch hasta cubrir todos los endpoints.

```mermaid
flowchart LR
  subgraph cli [gratiamesh CLI]
    Cobra[Cobra commands]
    Viper[Viper config]
    Client[HTTP client]
  end
  subgraph server [GratiaMesh server]
    API["/api/v1/*"]
    Bifrost["/v1/* passthrough"]
  end
  User --> Cobra
  Cobra --> Viper
  Cobra --> Client
  Client -->|"Bearer JWT o sl_*"| API
  Client --> Bifrost
```

### Auth ya usable (con fricción)

- JWT: `Authorization: Bearer` ([`internal/auth/middleware.go`](../gratia-backend/internal/auth/middleware.go))
- API keys `sl_*` en todos los endpoints `withAuth` ([`internal/auth/apikey.go`](../gratia-backend/internal/auth/apikey.go))
- Login: `access_token` + `refresh_token` ([`internal/handlers/auth.go`](../gratia-backend/internal/handlers/auth.go))
- OpenAPI incompleto: muchas rutas con `doc: nil` en [`routes_knowledge.go`](../gratia-backend/internal/server/routes_knowledge.go), [`routes_dashboard.go`](../gratia-backend/internal/server/routes_dashboard.go), etc.

---

## 2. Arquitectura

### Naming

| Concepto | Nombre |
|----------|--------|
| **Binario CLI** | `gratiamesh` |
| **Carpeta fuente** | `gratiamesh-cli/` |
| **Build local** | `bin/gratiamesh` (`make build-cli`) |
| **Servidor API** | `bin/gratia` / imagen `gratiamesh-api:[VERSION]` (sin cambio en fase CLI) |

Nunca publicar: `gratia`, `gratia-cli`, `gratiamesh-cli` como ejecutables.

### Stack

| Capa | Tecnología |
|------|------------|
| Comandos | [Cobra](https://github.com/spf13/cobra) |
| Config | [Viper](https://github.com/spf13/viper) — `SetEnvPrefix("GRATIAMESH")` |
| Tablas | `olekukonko/tablewriter` |
| Colores | `fatih/color` (opcional, con detección TTY) |
| Distribución | [GoReleaser](https://goreleaser.com/) |

### Estructura del repo

```
./
├── gratia-backend/          # servidor (módulo Go gratia)
├── gratia-frontend/         # UI Astro
├── gratiamesh-cli/          # CLI (módulo Go propio)
│   ├── go.mod
│   ├── main.go              # → binario gratiamesh
│   └── internal/
│       ├── cmd/             # verbos Cobra + help
│       ├── resources/       # registry kubectl-style
│       ├── health/          # análisis de salud
│       ├── logs/            # agregación logs
│       ├── client/          # HTTP + upload multipart
│       ├── config/          # perfiles XDG
│       └── output/          # tablas, -o json|yaml|wide
├── bin/
│   ├── gratia               # servidor
│   └── gratiamesh           # CLI
└── Makefile
```

### Makefile (nuevos targets)

```makefile
CLI := $(ROOT)/gratiamesh-cli

build-cli:    # → bin/gratiamesh
install-cli:  # → ~/go/bin/gratiamesh o /usr/local/bin
test-cli:     # go test ./... en gratiamesh-cli
```

---

## 3. Autenticación y configuración

### Modelo dual

```mermaid
sequenceDiagram
  participant User
  participant CLI as gratiamesh CLI
  participant CFG as config.yaml
  participant API as GratiaMesh API

  alt Login interactivo
    User->>CLI: gratiamesh auth login
    CLI->>API: POST /api/v1/auth/login
    API-->>CLI: access_token, user
    CLI->>CFG: guardar token + url + profile
  else API key CI/CD
    User->>CLI: export GRATIAMESH_API_KEY=sl_...
    CLI->>API: Bearer sl_... en cada request
  end
  CLI->>API: GET /api/v1/auth/me
```

### Precedencia Viper

1. Flags CLI
2. Variables `GRATIAMESH_*`
3. Archivo de perfil
4. Default `http://localhost:8080`

### Variables de entorno

| Variable | Flag | Uso |
|----------|------|-----|
| `GRATIAMESH_URL` | `--server`, `-s` | URL base |
| `GRATIAMESH_API_KEY` | `--api-key` | API key `sl_*` |
| `GRATIAMESH_TOKEN` | `--token` | JWT override |
| `GRATIAMESH_PROFILE` | `--profile` | Perfil (`default`, `prod`) |
| `GRATIAMESH_OUTPUT` | `-o`, `--output` | `json`, `yaml`, `wide`, `name` |
| `GRATIAMESH_INSECURE` | `--insecure` | Skip TLS (solo dev) |

### Rutas config file

| OS | Ruta |
|----|------|
| Linux | `~/.config/gratiamesh/config.yaml` |
| macOS | `~/Library/Application Support/gratiamesh/config.yaml` |
| Windows | `%APPDATA%\gratiamesh\config.yaml` |

Permisos `0600` en Unix. Nunca loguear tokens.

### Comandos `auth`

| Comando | Descripción |
|---------|-------------|
| `gratiamesh auth login` | Email/password → JWT en config |
| `gratiamesh auth login --api-key sl_...` | Guardar API key |
| `gratiamesh auth logout` | Borrar credenciales del perfil |
| `gratiamesh auth whoami` | `GET /api/v1/auth/me` |
| `gratiamesh auth status` | URL, método auth, exp JWT |
| `gratiamesh auth api-key show` | Requiere API nueva (P0); interim: solo visible en `register` |
| `gratiamesh auth api-key regenerate` | Self-service (P0); interim admin: `POST /users/{id}/api-key/regenerate` |

---

## 4. Comandos y verbos

### Patrón

```text
gratiamesh <VERBO> <TIPO_RECURSO> [NOMBRE] [flags]
```

### Política de salida (`get`)

| Contexto | Default | JSON/YAML |
|----------|---------|-----------|
| TTY | Tabla columnas | `-o json` / `-o yaml` |
| Un recurso | Tabla FIELD \| VALUE | solo con `-o` explícito |
| `-o wide` | Más columnas, sigue tabla | — |

**Sin verbo `describe`.**

### Recursos (registry)

| Tipo | Alias | API base |
|------|-------|----------|
| `agents` | `ag` | `/api/v1/agents` |
| `knowledge` | `kn` | `/api/v1/knowledge` |
| `documents` | `doc` | `/api/v1/knowledge/{id}/documents` |
| `llms` | `llm` | `/api/v1/llm` |
| `users` | `usr` | `/api/v1/users` |
| `datasources` | `ds` | `/api/v1/datasources` |
| `tools` | — | `/api/v1/tools` |
| `jobs` | `job` | `/api/v1/admin/background-jobs` |
| `events` | `ev` | `/api/v1/dashboard/activity` |
| `index-runs` | `ir` | `/api/v1/knowledge/{id}/index-runs` |
| `agent-runs` | `ar` | `/api/v1/agent-runs/{id}` |
| `sessions` | — | `/api/v1/chat/sessions` |
| `providers` | — | `/v1/providers` |
| `settings` | — | `/api/v1/app-settings` |

`gratiamesh api-resources` — lista tipos, aliases y verbos (como `kubectl api-resources`).

Recursos con colección: `--collection <id|name>` (`documents`, `index-runs`).

### Verbos

| Verbo | Ejemplo |
|-------|---------|
| `get` | `gratiamesh get agents` |
| `upload` | `gratiamesh upload document f.pdf -c manuals` |
| `create` | `gratiamesh create knowledge --name manuals` |
| `delete` | `gratiamesh delete agent my-bot` |
| `apply` | `gratiamesh apply -f manifest.json` |
| `patch` | `gratiamesh patch llm gpt-4o --enabled=false` |
| `run` | `gratiamesh run agent my-bot --message "hola"` |
| `probe` | `gratiamesh probe datasource pg-main` |
| `reindex` | `gratiamesh reindex knowledge manuals --wait` |
| `search` | `gratiamesh search knowledge manuals --query "auth"` |
| `retry` / `cancel` | `gratiamesh retry job abc-123` |
| `api` | `gratiamesh api GET /api/v1/agents` |

### Upload a knowledge (Fase 1)

| Caso | Endpoint | CLI |
|------|----------|-----|
| Colección nueva + fichero | `POST /api/v1/knowledge/upload` | `upload knowledge FILE --name NAME` |
| Añadir a colección | `POST …/documents/upload` | `upload document FILE -c COLLECTION` |
| Directorio | multipart × N | `upload documents ./dir/ -c COLLECTION -r --wait` |

Flags: `--collection`, `--name`, `--recursive`, `--wait`.

### Flags globales

```
-s, --server          GRATIAMESH_URL
--profile             GRATIAMESH_PROFILE
--api-key             GRATIAMESH_API_KEY
--token               GRATIAMESH_TOKEN
-o, --output          json|yaml|wide|name
-l, --selector        key=value (ver §4.1)
--timeout             30s (60s upload)
--insecure            GRATIAMESH_INSECURE
--wait                poll hasta completar (ver §4.2)
--yes                 sin confirmación (CI)
--verbose
```

### 4.1 Paginación y `-l` (selector)

Los endpoints **no** comparten un contrato uniforme de paginación. Estrategia MVP:

| Endpoint | Server-side | CLI `-l` |
|----------|-------------|----------|
| `GET /api/v1/admin/background-jobs` | `status`, `kind`, `q`, `limit`, `offset` | mapear `-l status=failed` → query `status` |
| `GET /api/v1/dashboard/activity` | `limit` (si existe) | resto: filtro client-side post-fetch |
| Listados CRUD (`agents`, `knowledge`, …) | sin cursor uniforme (P2) | filtro client-side; avisar si `--limit` trunca |

Regla: preferir query params nativos cuando existan; nunca simular paginación server-side inventada.

### 4.2 `--wait` (polling MVP)

Sin endpoint de progreso unificado. **Polling** sobre recursos existentes (SSE reservado a chat/agent-run, no a jobs):

| Recurso | Poll | Terminal |
|---------|------|----------|
| `background-jobs` | `GET /api/v1/admin/background-jobs/{id}` | `completed`, `failed`, `cancelled` |
| `index-runs` | `GET /api/v1/knowledge/{id}/index-runs` (último activo) | `completed`, `failed`, `skipped` |

Intervalo default 2s; timeout = flag `--timeout`. Implementar en `client.PollUntil`.

### 4.3 `apply -f` — manifest GratiaMesh v1

**No** compatible con manifiestos Kubernetes. DSL propio, 1:1 con bodies REST:

```json
{
  "apiVersion": "gratia/v1",
  "kind": "Agent",
  "metadata": { "name": "my-bot" },
  "spec": { "system_prompt": "...", "llm_id": "..." }
}
```

Bundle multi-recurso: JSON array o `---`-separated stream. Fase Sprint 3+ (tras CRUD estable). Validación local antes de POST/PUT.

### Exit codes

| Código | Significado |
|--------|-------------|
| `0` | Éxito |
| `1` | Error API/runtime |
| `2` | Uso/validación |

---

## 5. Salud (`health`)

Comando dedicado con **análisis operativo**. Sustituye `cluster-info`.

### Fuentes API (agregación CLI)

**MVP:** minimizar round-trips sin perder señales. Usar `GET /api/v1/footer/status` como agregador principal autenticado (version, componentes postgres/bifrost, métricas chat 5m). No sustituye probes públicos ni resumen de jobs.

| Probe | Endpoint | Auth | Notas |
|-------|----------|------|-------|
| Liveness | `GET /health` | no | conectividad TCP/HTTP |
| Readiness | `GET /api/v1/ready` | no | ping PG |
| Agregado UI | `GET /api/v1/footer/status` | sí | version + componentes + chat 5m (1 request) |
| Plataforma | `GET /api/v1/metrics/overview` | sí | contadores agents/knowledge/llms |
| Cola jobs | `GET /api/v1/admin/background-jobs/summary` | sí | pending/running/failed |

`/api/v1/version` público enriquecido (`commit`, `build_date`) es P0 backend; hasta entonces la versión del bloque autenticado sale de `footer/status` (hoy también env-only).

### Salida

**Tabla componentes:**

| COMPONENT | STATUS | LATENCY | DETAIL |
|-----------|--------|---------|--------|
| postgres | ok | 2ms | |
| bifrost | error | 1200ms | connection timeout |

**Bloque análisis (texto):**

```
OVERALL: DEGRADED
READY:   no
VERSION: v0.4.2 (commit abc123)

Signals:
  • bifrost: error — revisar BIFROST_BASE_URL
  • jobs: 3 failed, 12 pending
  • platform: 8 agents, 4 knowledge, 3 llms

Recommendations:
  → gratiamesh get jobs -l status=failed
  → gratiamesh retry job <id>
```

### Flags

```bash
gratiamesh health              # completo
gratiamesh health --ci         # exit 0/1 para CI/K8s
gratiamesh health --watch      # refresco 5s (Fase 2)
gratiamesh health --deep       # + s3, tika, failed-jobs count (API P1)
gratiamesh health -o json
```

Exit: `0` = ok+ready; `1` = degradado; `2` = sin conexión.

---

## 6. Logs (`logs`)

El CLI **no** lee stdout del contenedor (distroless). Logs = **datos vía API**.

### Fase 1 — tablas desde PG

| `--type` | Fuente | Uso |
|----------|--------|-----|
| `activity` (default) | `/api/v1/dashboard/activity` | usage_log reciente |
| `jobs` | `/api/v1/admin/background-jobs` | tareas async |
| `failed` | `GET /api/v1/admin/background-jobs?status=failed` | jobs fallidos (DLQ HTTP dedicado retirado) |
| `agent-run` | `/api/v1/agent-runs/{id}` | ejecución agente |
| `chat` | `/api/v1/chat/sessions/{id}/messages` | mensajes sesión |

```bash
gratiamesh logs
gratiamesh logs --type jobs -l status=failed --limit 20
gratiamesh logs --type chat --session SESS_ID
gratiamesh logs --since 1h
```

Columnas `activity`: TIME, KIND, USER, MODEL, TOKENS, STATUS, ACTION.  
Columnas `jobs`: TIME, KIND, STATUS, ATTEMPTS, ERROR (truncado).

### Fase 2 — logs de aplicación

| API | CLI |
|-----|-----|
| `GET /api/v1/admin/logs` | `logs --type app --level error` |
| `GET /api/v1/admin/logs/stream` (SSE) | `logs --type app --follow` |

Servidor: `internal/observability/logbuffer.go` — ring buffer slog ~10k líneas, admin-only.

**Nota:** para stdout del contenedor en prod sigue siendo K8s/Compose (`docker logs`), no el CLI.

---

## 7. Ayuda (`help`)

Complementa `--help` de Cobra con guía operativa.

| Comando | Función |
|---------|---------|
| `gratiamesh help` | Cheat sheet por escenario |
| `gratiamesh help <cmd>` | = `<cmd> --help` |
| `gratiamesh help topics` | Lista temas |
| `gratiamesh help topics <tema>` | Guía paso a paso |

Temas: `auth`, `knowledge`, `jobs`, `health`, `backup`, `upload`, `ci`.

Implementación: `//go:embed help/*.txt` en `internal/cmd/help.go`.

---

## 8. Backup y restore

Hoy: backup manual `pg_dump` en [`DEPLOY.md`](DEPLOY.md). Sin API REST.

### Decisión clave

**Dump dentro del servidor** — el CLI dispara y descarga; **nunca** `pg_dump` en la máquina del operador.

```mermaid
flowchart LR
  subgraph cli [CLI]
    create[backup create]
    restore[restore --from]
  end
  subgraph server [Servidor]
    worker[worker_backup.go]
    job[background_jobs]
  end
  subgraph data [Datos]
    PG[(PostgreSQL)]
    S3[(SeaweedFS)]
  end
  create --> job
  job --> worker
  worker --> PG
  worker --> S3
  restore --> job
```

### Niveles

| Nivel | Contenido | CLI |
|-------|-----------|-----|
| **Lógico** | agents, llms, settings, metadata knowledge | `backup export -o snap.json` |
| **Completo** | lógico + dump PG + manifiesto S3 | `backup create -o backup.tar.gz --wait` |
| **Objetos** | ficheros S3 por colección | `backup objects -c manuals` |

### Comandos

```bash
gratiamesh backup export -o ./snapshots/pre-migration.json
gratiamesh backup create -o ./backups/gratiamesh-20260605.tar.gz --wait
gratiamesh backup list
gratiamesh backup get BACKUP_ID
gratiamesh restore --from ./backup.tar.gz --dry-run
gratiamesh restore --from ./backup.tar.gz --yes
gratiamesh restore import -f snapshot.json --yes
```

### Bundle `backup.tar.gz`

```
gratiamesh-backup-20260605T143022Z/
├── manifest.json
├── logical/export.json
├── postgres/gratia-schema.sql.gz
└── objects/s3-manifest.jsonl
```

`manifest.json`:

```json
{
  "format_version": "1",
  "server_version": "v0.4.2",
  "commit": "abc123",
  "scopes": ["logical", "postgres", "objects"],
  "excludes": ["agent_run_chunks", "chat_messages"],
  "checksums": { "logical/export.json": "sha256:…" }
}
```

### Worker (`worker_backup.go`)

1. Export lógico (queries internas).
2. Dump PG schema `gratia` **en Go con pgx** (distroless no tiene binario `pg_dump`).
3. Inventario S3 (list + checksums).
4. Empaqueta `tar.gz`; descarga vía `GET …/backups/{id}/download`.

Restore simétrico en servidor; CLI sube bundle con `POST /admin/restore`.

### Seguridad

- Endpoints admin + `requireAdmin`.
- Restore destructivo: `--yes` obligatorio; `--dry-run` por defecto en interactivo.

### Fases entrega

| Fase | Entregable |
|------|------------|
| **3a** | `backup export` + `restore import` (API export/import) |
| **3b** | `backup create/list` + `restore --from` (worker + API admin) |
| **3c** | Retención, destino S3 off-site, cron |

---

## 9. Cambios en la API

### Estado backend real (2026-06-06)

Verificado contra el repo. **Bloquea CLI auth/health/version** hasta cerrar P0.

| Requisito plan | Estado backend | Impacto CLI / workaround |
|----------------|----------------|--------------------------|
| `GET/POST /api/v1/auth/api-key` | **No existe.** Keys en [`auth/apikey.go`](../gratia-backend/internal/auth/apikey.go); solo admin `POST /users/{id}/api-key/regenerate` | `auth api-key show/regenerate` bloqueado. Interim: API key visible solo en `register` response; admin regenera por user id |
| `POST /api/v1/auth/refresh` | **No existe.** `refresh_token` en login sin handler | MVP: re-login al expirar JWT (~24h). Refresh en P1 |
| `/api/v1/version` + `commit`/`build_date` | Solo env vars ([`handlers/system.go`](../gratia-backend/internal/handlers/system.go)) | Crear `internal/build` + `-ldflags` ([`go-build.mdc`](../.cursor/rules/go-build.mdc)) |
| `/api/v1/admin/dlq` *(endpoint retirado; nunca llegó a existir en el runtime)* | Jobs fallidos vía `background-jobs?status=failed` | `logs --type failed` usa jobs admin (ya soporta `status`) |
| `/api/v1/admin/logs` + SSE | **No existe.** Sin ring buffer slog | `logs --type app --follow` requiere P1 |
| OpenAPI en knowledge/dashboard | [`routes_knowledge.go`](../gratia-backend/internal/server/routes_knowledge.go) existe; muchas rutas `doc: nil` | Handlers CLI MVP sin codegen; OpenAPI P0 para docs |

### P0 — Imprescindible (Sprint 0 backend, antes del CLI MVP)

| Cambio | Endpoints / archivos |
|--------|---------------------|
| Self-service API keys | `GET/POST /api/v1/auth/api-key` |
| OpenAPI completo | `docs.Route` en routes knowledge/chat/admin/dashboard |
| Esquema API key OpenAPI | `apiKeyAuth` en `internal/docs/builder.go` |
| Version enriquecida | `internal/build` + `commit`, `build_date` en `/api/v1/version` |

### P1 — Calidad CLI

| Cambio | Para |
|--------|------|
| Health probes S3/Tika/DLQ count | `health --deep` (DLQ = count `background-jobs?status=failed`) |
| Ring buffer logs + SSE | `logs --type app --follow` |
| Rutas DLQ HTTP dedicadas | ~~retiradas~~ — los jobs fallidos se gestionan con `background-jobs?status=failed` ([`OPERATIONS.md`](OPERATIONS.md)) |
| Refresh token | `POST /api/v1/auth/refresh` |
| RBAC consistente | Auditar `GET /users` |

### P2 — Gobierno

| Cambio | Para |
|--------|------|
| Export/import | `backup export`, `restore import` |
| Admin backups | `backup create`, `restore --from` |
| API keys programáticas | múltiples keys, scopes |
| Paginación uniforme | `?limit=&cursor=` |

### Ya disponible (sin cambio)

- Upload knowledge, background jobs, dashboard activity, Bearer auth.

---

## 10. Cliente HTTP y registry

```go
// gratiamesh-cli/internal/client/client.go
type Client struct {
    BaseURL    string
    HTTPClient *http.Client
    Token      string // JWT o sl_*
}
```

Capacidades:

- `Do`, `DecodeJSON`
- `UploadMultipart` — knowledge upload
- `PollUntil` — `--wait` (index-runs / jobs)
- SSE — chat/agent run

```go
// gratiamesh-cli/internal/resources/registry.go
type Resource interface {
    Name() string
    ShortNames() []string
    List(ctx, client) ([]Row, error)
    Get(ctx, client, name string) (any, error)
}
```

### Estrategia de tipos (MVP)

Módulo CLI **separado** — no importar `gratia-backend/internal/*`.

| Enfoque | Cuándo |
|---------|--------|
| Structs locales mínimos por recurso (`AgentRow`, `JobRow`) | Sprint 1–3: tablas + campos usados en columnas |
| `map[string]any` + jsonpath ligero | `api` escape hatch, respuestas heterogéneas |
| `oapi-codegen` desde OpenAPI completo | Post P0, cuando spec estable |

Tests golden sobre salida tabla; tests JSON con fixtures copiados de respuestas API reales.

---

## 11. Instalación multi-plataforma

GoReleaser (`.goreleaser.yaml`): `project_name: gratiamesh`, `builds[].dir: gratiamesh-cli`.

| OS | Método |
|----|--------|
| Ubuntu/Debian | `curl …/install.sh \| bash` o `.deb` |
| macOS | Homebrew `brew install gratiamesh` o tar.gz |
| Windows | winget `GratiaMesh.CLI` o zip |
| Go | `go install …/gratiamesh-cli@latest` |

Arquitecturas: `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`.

Verificación:

```bash
gratiamesh version
gratiamesh auth login --server http://localhost:8080
gratiamesh health
gratiamesh get agents
```

---

## 12. Buenas prácticas

1. Verbo + recurso (`get agents`), no árboles profundos.
2. Tabla por defecto; `-o json` solo explícito.
3. `upload` first-class con `--wait`.
4. `health` con análisis y recomendaciones.
5. `logs` para actividad/jobs; `logs --type app` para slog (Fase 2).
6. `help` con cheat sheet embebido.
7. `api` como escape hatch.
8. Perfiles `--profile prod`.
9. Backup en servidor, no en laptop del operador.
10. Tests golden de salida tabla + tests JSON aparte.
11. Password por stdin; nunca loguear `GRATIAMESH_API_KEY`.

### Relación Makefile

| Hoy | Con CLI |
|-----|---------|
| `make seed` | `gratiamesh apply -f fixtures/…` (Sprint 3+, manifest §4.3) |
| `curl /health` | `gratiamesh health --ci` |
| `pg_dump` manual | `gratiamesh backup create` |
| `make psql` | Sin cambio (acceso DB directo) |
| `make dev` | Sin cambio |

---

## 13. Roadmap

### Sprint 0 — Backend P0 (1 semana, **bloqueante**)

Sin esto el CLI auth/version es inconsistente:

- `internal/build` + `-ldflags` en Makefile/Dockerfile
- `GET/POST /api/v1/auth/api-key` (self-service)
- OpenAPI pass: rutas con `doc: nil` en knowledge/dashboard/admin
- `apiKeyAuth` en OpenAPI builder

### Sprint 1 — CLI MVP (2–3 semanas)

- Scaffold `gratiamesh-cli/`
- Comandos: `version`, `config`, `auth`, `help`, `health`, `logs`, `api-resources`, `get`, `upload`, `api`
- Registry: `agents`, `jobs`, `events`
- `health`: `/health` + `/ready` + `footer/status` + jobs summary + metrics overview
- `auth`: JWT re-login si expira (refresh token en Sprint 2 backend)
- Structs locales MVP (§10); `client.PollUntil` para `--wait`
- `make build-cli`, GoReleaser draft

### Sprint 2 — API P1 + CLI hardening (1–2 semanas)

- `POST /api/v1/auth/refresh`
- Health deep (S3/Tika + failed-jobs count), log buffer

### Sprint 3 — Knowledge + tareas (2–3 semanas)

- Upload completo, `documents`, `index-runs`, `reindex`, `retry`
- E2E: upload → index-runs → jobs

### Sprint 4 — Ops (1–2 semanas)

- `watch`, metrics, chat SSE, `health --deep`, `docs/CLI.md`
- Homebrew + winget

### Sprint 5 — Backup (2–3 semanas)

- API export/import + admin backups + `worker_backup.go`
- CLI backup/restore + E2E export → restore

---

## 14. Archivos a crear/modificar

### Nuevos

| Ruta | Fase |
|------|------|
| `gratiamesh-cli/go.mod` | 1 |
| `gratiamesh-cli/main.go` | 1 |
| `gratiamesh-cli/internal/{cmd,resources,health,logs,client,config,output}/` | 1 |
| `.goreleaser.yaml` | 1 |
| `docs/CLI.md` | 4 |
| `gratia-backend/internal/observability/logbuffer.go` | 2 |
| `gratia-backend/internal/jobs/worker_backup.go` | 5 |
| `gratia-backend/internal/server/routes_admin_backup.go` | 5 |

### Modificar

| Ruta | Cambio |
|------|--------|
| `Makefile` | `CLI`, `build-cli`, `install-cli`, `test-cli` |
| `AGENTS.md` | árbol + referencia a este plan |
| `README.md` | instalación CLI |
| `gratia-backend/internal/handlers/auth.go` | API keys self-service |
| `gratia-backend/internal/server/routes_*.go` | OpenAPI |
| `gratia-backend/internal/docs/builder.go` | security schemes |

---

## 15. Checklist de implementación

- [ ] **Sprint 0 backend P0:** `internal/build`, auth api-key self-service, OpenAPI, version enriquecida
- [ ] Scaffold `gratiamesh-cli/` + Cobra/Viper + client HTTP + structs locales MVP
- [ ] MVP: `version`, `config`, `auth`, `help`, `health`, `logs`, `api-resources`, `get`, `api`
- [ ] `health` con `footer/status` + probes públicos + jobs summary
- [ ] `logs --type failed` vía `background-jobs?status=failed`
- [ ] `client.PollUntil` para `--wait` (jobs, index-runs)
- [ ] `make build-cli` → `bin/gratiamesh`
- [ ] GoReleaser + install script
- [ ] Fase 1: `upload`, registry completo, jobs/events/documents
- [ ] API P1: health deep (incl. failed-jobs count), log buffer
- [ ] Fase 2: chat SSE, `watch`, metrics
- [ ] `docs/CLI.md` + README
- [ ] API P2: export/import
- [ ] Fase 3b: `worker_backup.go` + `backup`/`restore` CLI
- [ ] E2E smoke + backup round-trip

---

*Documento generado a partir del plan de diseño acordado en sesión IDE (2026-06-05). Revisión técnica 2026-06-06: gaps backend, reordenación Sprint 0 y decisiones §4.1–4.3 integrados en el cuerpo del plan.*

---

## 16. Actualización post-implementación (2026-06-07)

### Completado en esta sesión

| Item | Estado | Notas |
|------|--------|-------|
| Sprint 0 backend P0 | ✅ | `internal/build` + ldflags, auth api-key self-service (`POST /api/v1/auth/api-key/regenerate`), version enriquecida (`commit`, `build_date`) |
| Scaffold CLI | ✅ | `gratiamesh-cli/` con Cobra + Viper + client HTTP + output (tablas/colores) |
| Comandos MVP | ✅ | `auth` (login/whoami/logout/regenerate-api-key), `health`, `get jobs`, `logs --type jobs`, `api METHOD PATH`, `version` |
| Makefile targets | ✅ | `build-cli`, `install-cli`, `test-cli`, `clean-cli` |
| Documentación | ✅ | README.md + AGENTS.md |

### Descartado / Diferido

| Item | Decisión | Razón |
|------|----------|-------|
| `backup` / `restore` CLI | ❌ Descartado del MVP | Requiere worker backend + API admin + bundle tar.gz. No bloqueante para operación diaria. Re-evaluar si se demanda export/import lógico. |
| `footer/status` en health | ❌ No existe | Endpoint no implementado. Health usa `/health` + `/ready` + `/admin/background-jobs` |
| `config` subcommand | ⏳ Diferido | Perfiles funcionan vía flags globales (`--server`, `--profile`). Edición manual de YAML suficiente para MVP. |
| `upload` knowledge | ⏳ Diferido | Requiere multipart + progreso. Posible vía `gratiamesh api POST /api/v1/knowledge/upload` como workaround. |
| GoReleaser / Homebrew | ⏳ Diferido | `make build-cli` + `make install-cli` suficiente para desarrollo interno. |

### Aprendizajes técnicos

1. **Escape de strings Go:** Python `write_file` con strings que contienen `&` o `
` en literales Go introducen `&` y `newline in string`. Solución: escribir archivos Go vía Python `open(..., 'w')` con strings normales (no raw), o usar heredoc bash (`cat > file << 'EOF'`).
2. **Sprint 0 necesario:** Sin endpoints backend (version enriquecida, api-key self-service), el CLI hubiera quedado incompleto y con funcionalidad degradada.
3. **Health simplificado:** El plan original asumía `/footer/status` y `/metrics/overview` que no existen. El MVP usa endpoints reales: `/health`, `/ready`, `/api/v1/admin/background-jobs`.
4. **Boundary auth:** `auth.go` y `health.go` necesitan `newClient()` del `root.go` padre. El patrón `init()` + `AddCommand` funciona correctamente cuando todos los archivos están en el mismo package.

### Próximos pasos recomendados

1. ~~Alta + media + baja CLI~~ — hechos (`docs/CLI.md`, skill, CRUD/apply/metrics/watch/chat + `POST /api/v1/auth/refresh`).
2. **Opcional packaging:** GoReleaser / Homebrew (fuera del binario CLI).
3. **Backend residual:** self-service `POST /api/v1/auth/api-key/regenerate` wiring si falta en routes; ring-buffer app logs SSE.
