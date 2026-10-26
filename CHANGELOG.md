# Changelog

Todos los cambios notables de este proyecto se documentan aquí.

El formato está basado en [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/),
y este proyecto adhiere a [Versionado Semántico](https://semver.org/lang/es/).

## [0.3.0] - 2026-10-22

### Features

- feat(compose): publish Grafana at /grafana/ on the public host
- feat(compose): optional Prometheus and Grafana profile
- feat: add Caddy and public settings to the try compose file
- feat: add a single compose file for try installs

### Fixes

- fix(compose): add healthchecks, resource limits, and split networks
- fix(setup): leave wizard provider fields empty by default
- fix(compose): escape Caddy env placeholders for Compose interpolation

## [0.3.1] - 2026-10-24

### Fixes

- fix(ui): responsive v2 shell and /app chat on mobile viewports

## [0.3.2] - 2026-10-24

### Fixes

- fix(frontend): responsive end-user /app chat, login and settings
- fix(ui): responsive admin tables, forms, and dialogs on narrow viewports

## [0.4.0] - 2026-10-24

### Features

- feat(sandbox): Docker operator for MCP runners in Compose

## [0.4.1] - 2026-10-25

### Fixes

- fix(sandbox): use host bundle dir for Docker MCP runners via socket

## [0.4.2] - 2026-10-25

### Fixes

- fix(mcp): allow Docker sandbox runner hosts in SSRF private allowlist

## [0.5.0] - 2026-10-25

### Features

- feat(compose): publish mcp-go image and seed Go/Node sandbox deploy defaults

## [0.6.0] - 2026-10-25

### Features

- feat(app): complete P2/P2.5 end-user chat shell and branding

## [0.6.1] - 2026-10-25

### Changed

- **Console admin UI** moved from `/v2/*` to **`/admin/*`** (pages, embed, OIDC allowlist, alert links). Legacy `/v2/*` and flat paths redirect to `/admin/*`.
- **Public site:** `gratiamesh.com/` serves marketing `landing/` via Caddy; **Live demo** → `/admin/login` (Compose and bare `Caddyfile.public`).
- Docs and Playwright console E2E updated for `/admin` URLs.

## [0.7.0] - 2026-10-25

### Features

- feat(ui): move Console from /v2 to /admin and wire landing at root

### Fixes

- fix(frontend): merge Alpine mixins without breaking getters

## [0.7.1] - 2026-10-26

### Fixes

- fix(deploy): set GOMEMLIMIT and keep HPA off Go memory
- fix(errors): replace stringly error checks with errors.Is
- fix(scripts): use sshpass for scp in vps-compose-deploy

## [Unreleased]

### Security
- **Rehash Argon2id al iniciar sesión:** un login correcto actualiza hashes con parámetros inferiores a la política vigente (`t=2`) mediante compare-and-swap, sin sobrescribir un cambio concurrente de contraseña; los intentos fallidos no rehashean.
- **Validación de tool calls y respuestas LLM:** los argumentos se validan contra el JSON Schema registrado sin perder precisión/keywords; exponentes extremos se rechazan antes del validador. Se acotan argumentos, schemas y respuestas upstream (streaming y no streaming), y se propagan fallos de lectura SSE. Tests focalizados y revisión independiente aprobados; sin despliegue productivo.
- **Auditoría de fiabilidad inspirada en NASA/JPL:** primera revisión parcial de SSRF, extracción y leases de jobs; documenta un riesgo de límite de imágenes OCR sin techo y riesgo de efectos duplicados tras reclaim de un job. Sin cambios de runtime; alcance, evidencia y pruebas ejecutadas/pendientes en `docs/PLAN_NASA_POWER_OF_TEN_GRATIAMESH.md`.
- **Seguridad olas 1–2 / W4 tranche 2 (2026-10-07; sin despliegue productivo):** autorización de tools/chat, JWT y XSS; DSN PostgreSQL con read-only/statement timeout y dial SSRF-safe; credenciales ligadas al destino; límites Tika/configbundle/multipart y S3-key imports; allowlist y DNS pinning para MCP/S3; DuckDB fail-closed con path jail y validación en el backend. Tranche 2 implementada y revisada; residuos y límites de verificación en `docs/PLAN_SECURITY_REMEDIATION.md` §§10–12.
- **W4 tranche 2 — follow-up de límites (2026-10-07):** `storage.Store` exige `GetLimited`; imports por S3 devuelven 413 con lectura acotada; DuckDB separa el bootstrap CSV/Parquet con external access del runtime de consultas, que vuelve a abrir con external access apagado. Revisión independiente aprobada; suite Go pasa excluyendo dos pruebas sensibles a estado/contención de la BD compartida (paquete `jobs` revalidado completo) y el E2E import/export dirigido pasa (2 pruebas). Sin rollout productivo; queda riesgo limitado durante la lectura bootstrap de fuentes allowlisted.
- **MEM-0 (2026-10-07): el cliente MCP ya no filtra `X-Gratia-MCP-Key` a servidores
  externos.** Antes el api adjuntaba el secreto de plataforma (`GRATIA_MCP_PUBLISH_KEY`)
  a cualquier servidor MCP registrado y a los sandboxes remotos por URL; un servidor
  de terceros podía reutilizarlo contra los runners de sandbox y el endpoint de
  snapshot. Ahora solo se envía a runners del operator (forma exacta
  `http://<name>.<GRATIA_K8S_NAMESPACE>.svc[.cluster.local]:8080`), a hosts en
  `GRATIA_MCP_PLATFORM_KEY_HOSTS` o con `mcp_servers.config.auth_type = "gratia_key"`;
  `none`/`bearer`/desconocido lo bloquean (fail-closed). El cliente MCP **ya no sigue
  redirecciones** (Go reenviaba la cabecera al destino de un 3xx, incluso a otro host):
  un 3xx es error y hay que registrar la URL final. Logs saneados (`scheme://host`).
  El handshake `initialize` se cachea por modo de auth, y los servidores externos
  funcionan sin `GRATIA_MCP_PUBLISH_KEY`. **Acción si usas runners de GratiaMesh fuera del clúster**
  (bare metal F2): añade su host a `GRATIA_MCP_PLATFORM_KEY_HOSTS` (el log
  `event=platform_key_withheld` lo señala). Doc: `docs/SANDBOX_ADMIN.md`.

### Docs
- **Piloto NASA/JPL:** se documentan el hallazgo acotado de autenticación, la corrección y sus pruebas; queda explícito que datasource/SSRF, extracción y jobs/reintentos siguen sin auditar y que GratiaMesh no está certificado por NASA.
- **NASA/JPL Power of Ten — investigación y plan para GratiaMesh:** distingue las 10 reglas JPL, la adaptación de 12 reglas de `LordMoMa/Ai_skills` y las obligaciones NASA reales; propone aplicación Go basada en riesgo, sin declarar compliance ni abrir implementación.
- **PLAN_AI_MEMORY (2026-10-07):** marcado MEM-0 como completado en `c049315e`, corregidos los riesgos ya mitigados y aclarado que F1 sigue pendiente de aprobación; no se inicia la integración.
- **PLAN_SECURITY_REMEDIATION (2026-10-07):** reconciliado el estado de W4 con el follow-up publicado en `74c4d4f6` y sus residuales operativos.
- **PLAN_SECURITY_REMEDIATION (2026-10-07):** documento técnico de implementación y seguimiento de las olas de seguridad: RBAC, secretos, SSRF/datasources, XSS, webhooks, Kubernetes, dependencias, pruebas, rollout y rollback.
- **PLAN_AI_MEMORY v2 (2026-10-07):** plan de memoria persistente de agentes con
  `akitaonrails/ai-memory` reescrito y validado con un spike real contra 2.6.0
  (protocolo MCP, ACL por proyecto, aislamiento A/B, grants de equipo, mensajería
  claim-once, sanitizador, latencia). Corrige la v1 (versión 2.6.0 en vez de 1.30,
  ACL por proyecto ya existente, 23 tools, solape con graph memory). Detalla la
  infraestructura (compose con perfil `memory`, Helm `aiMemory.enabled` con
  `Recreate`/securityContext/NetworkPolicy/backup), el código (`internal/agentmemory`,
  migs 00097–00098), el modelo de amenazas y las fases MEM-0…MEM-7 (solo propuestas).
  Hallazgo de seguridad documentado: el cliente MCP envía `X-Gratia-MCP-Key` a cualquier
  servidor MCP registrado y no soporta Streamable HTTP autenticado (401/406).

### Verified
- **Smoke reasoning effort (2026-10-05):** verificación manual end-to-end contra OpenRouter
  (`openai/gpt-oss-20b` vía Bifrost): `reasoning_effort` low vs high produce 289 vs 718
  completion tokens en prompt idéntico (el effort llega upstream); el override del agente
  (`none` sobre LLM `high`) provoca el 400 upstream esperado ("Reasoning is mandatory"),
  confirmando la precedencia agente > LLM. Hallazgo conocido documentado: el bloque
  `reasoning` del body del cliente no se reenvía en el path `agent:` (§3.3 del plan) —
  item `S` en backlog.

### Added
- **Estimador orientativo de costo por ejecución:** editor de agentes consulta precios exactos mantenidos por administradores (USD por millón de tokens) y muestra una proyección solo cuando hay un tope `max_tokens_per_run`; no inventa precios ni sincroniza tarifas en vivo. Mig. 00099.
- **Agent run-detail nativo (R4/R9, 2026-10-11):** listado `/admin/operate/runs` y traza por run (steps/tools, knowledge hits, latencia y error class) con acceso del propietario, redacción de secretos y límites de almacenamiento · migration 00098 · run traces persistidos por defecto; export OTel de spans con payloads sigue opt-in para no volcar prompts/tool data a logs.
- **Búsqueda híbrida full-text:** tercera rama PostgreSQL `tsvector` + `ts_rank_cd` en RRF (pgvector + pg_trgm + FTS), con columna `search_vector` generada e índice GIN (mig. 00097). Tests de ID exacto y ramas léxicas vacías.
- **Fuzzing F1–F2 (2026-10-04):** propiedades deterministas (`testing/quick`) + campañas Go fuzz acotadas para sanitización del protocolo de chat, ruteo MIME, extracción UTF-8/Tika y prioridades de jobs. `make fuzz` es independiente de Postgres; `test-all` lo incluye. Sin dependencias nuevas ni cambios de runtime.
- **R3 follow-ups (2026-10-04):** códigos de error diferenciados en el gate de
  ejecución (503 `agent execution is disabled` vs `runtime configuration
  unavailable` en chat completions sync/stream, agent proxy y /v1/responses) ·
  fix de panic preexistente: `*BifrostChatModel` nil devuelve `ErrNoChatModel`
  en vez de paniquear cuando no hay LLM registrado (`chatmodel_nil_test.go`) ·
  eventos de auditoría para `runtime_config.update` y PATCH del breaker ·
  cancelación de contexto ya no cuenta como fallo del breaker · binarios
  regenerados (`make build-binaries`).
- **R3 — Gobernanza de ejecución (2026-10-04):** kill-switch global de agentes
  (toggle plataforma, fail-closed) + circuit breaker en el gateway Bifrost
  (open/half-open/closed con probe, métricas y config en caliente desde
  Settings). Migración 00096.
- **Bare-metal F2 ✅ (2026-10-04):** sandboxes MCP remotos por URL + probe
  (`POST /api/v1/sandboxes/probe-url`, probe persistido por sandbox, UI
  `/admin/build/sandboxes` con badge Reachable/Unreachable); operator k8s degrada
  501 limpio en bare; sin migración (reusa `internal_base_url`).
- **Bare-metal F0/F1 (P0):** despliegue self-host sin k8s.
  - F0 (composición de deps + dev compose) ya disponible: `deploy/bare/` —
    `make bare-compose-up` (Air + bind-mount), `bare-compose-prod` (imágenes estáticas),
    `bare-dev` (host) y `bare-restore` (migración desde `.bare-migrate/`).
  - F1 ✅ (2026-10-04): release de binarios Linux amd64/arm64 estáticos
    (`CGO=0`, `Go 1.26.8`) — `make build-binaries` genera
    `bin/gratia-{api,worker}-linux-{amd64,arm64}` con versión/commit/fecha
    inyectados; docs de instalación en `docs/RELEASE_BINARIES.md`
    (deps compose + systemd). Smoke `/health` 200 verificado.
  - F2 ✅ (2026-10-04): sandboxes MCP remotos por URL + probe — campo
    `internal_base_url` editable en admin, `POST /api/v1/sandboxes/probe-url`
    (handshake MCP initialize, sin persistir) y `POST /api/v1/sandboxes/{id}/probe`
    (persiste reachable/unreachable + latencia + fecha en `config.probe`);
    UI `/admin/build/sandboxes` con campo URL, botón Probe y badge por sandbox;
    probe anónimo sin transmitir el secreto MCP compartido (URLs que exijan auth
    no son probeables); operator K8s degrada a noop sin k8s. Docs:
    [`SANDBOX_ADMIN.md`](docs/SANDBOX_ADMIN.md) §Remote sandboxes.

### Fixed
- **Reasoning body passthrough en agentes:** el `reasoning` explícito del cliente prevalece sobre los valores configurados de agente/LLM; si falta, se mantiene la precedencia agente > LLM. Aplicado a ejecución streaming y no-streaming; pruebas focalizadas Go verificadas.
- `deploy/k3s-dev/install.sh`: export correcto de `INSTALL_K3S_EXEC`/`INSTALL_K3S_VERSION`
  (rompía con `set -u`) y sustitución del flag `--no-deploy` (eliminado en k3s ≥ 1.33)
  por `--disable`.
- `deploy/bare/postgres/init/`: permisos de directorios corregidos (755/644) para que
  el contenedor de PostgreSQL pueda leer los scripts de inicialización en bind-mount.

### Changed
- `.gitignore`: ignora `.bare-migrate/` (bundle de config export local).

## [0.2.0] - 2026-09

Estado detallado: ver [STATUS.md](STATUS.md) y [docs/TODO_DONE.md](docs/TODO_DONE.md).
Versiones históricas anteriores no se documentan en este archivo (histórico en git).

### Changed (F1 QA fixes — 2026-10-04)
- `make build-binaries`: inyecta también `Commit` y `BuildDate` en ldflags
  (el endpoint `/api/v1/version` ya no los reporta como "unknown").
- `docs/RELEASE_BINARIES.md`: documenta `JWT_SECRET` (requerido) y `PORT`
  (entero sin dos puntos) en las env mínimas y el ejemplo systemd.
