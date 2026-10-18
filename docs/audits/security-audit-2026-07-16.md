# Security Audit — GratiaMesh

| Campo | Valor |
|-------|--------|
| **Date** | 2026-07-16 |
| **Repo** | `/home/fortiz/Projects/SofIA/sofia/gratiamesh` |
| **Scope** | `gratia-backend/` (API, auth, RAG, jobs), `gratia-frontend/` (Astro UI), `deploy/k3s-dev/helm/` (defaults), `.env.example` |
| **Out of scope** | Upstream Bifrost/Tika/PostgreSQL CVEs (salvo misconfiguración por defaults GratiaMesh); árbol `legacy/python-v1/` |
| **Method** | Revisión estática de código + rutas Chi + handlers + middleware + Helm; verificación de hallazgos críticos en fuente |
| **Mode** | Comprehensive (OWASP + authz + SSRF + secretos + superficie API) |
| **Assumptions** | Despliegue expuesto vía Ingress TLS (`gratiamesh.local` / prod); modelo multi-usuario con registro abierto |

---

## Executive summary

GratiaMesh tiene **controles sólidos en capas concretas** (Argon2id, JWT HS256 pinneado, cookies HttpOnly+SameSite=Strict, API keys `sl_*` hasheadas, sqlc parametrizado, SSRF en webcrawl, binario distroless nonroot). En cambio, la **autorización es inconsistente**: varias rutas sensibles quedan solo con “cualquier usuario autenticado” o **sin auth**, y hay un camino de escalada a admin trivial.

**Veredicto (2026-07-16):** no apto para exposición multi-usuario en Internet sin remediación P0/P1. Como consola single-tenant en red privada con admin único y secretos rotados, el riesgo baja, pero varios hallazgos P0 siguen siendo explotables sin login.

**Actualización remediación (2026-07-21):** cerrados **C1–C4**, **H1–H3**, **M1** y TTL corto JWT (**M3 parcial**). Pendientes relevantes: **H4–H9**, resto de M*. Detalle en §Remediación.

| Severidad | Cantidad (audit) | Cerrados (2026-07-21) |
|-----------|------------------|------------------------|
| Critical | 4 | 4 (C1–C4) |
| High | 9 | 3 (H1–H3) |
| Medium | 12 | 1 + parcial (M1; M3 TTL) |
| Low / Info | 8 | — |

---

## Remediación (progreso)

| Ref | Estado | Notas / commits |
|-----|--------|-----------------|
| C1 | ✅ | `/v1/providers*`, `/v1/models*` → `withAdmin` (`57049a49`) |
| C2 | ✅ | List/Get/Update/Delete users + usage → `requireAdmin` (`57049a49`) |
| C3 | ✅ | Login strip `passwordHash` (`57049a49`) |
| C4 | ✅ | `NewTokenService` fail-closed (secret vacío / `gratia-dev-secret` / shorter than 32 chars); boot fatal (`57049a49`). Placeholders Helm → H7 |
| H1 | ✅ | `requireSessionOwner` en chat session/messages/attachments/run + agent session (`788f875c`) |
| H2 | ✅ | `/api/v1/admin/background-jobs*` → `withAdmin` (`788f875c`) |
| H3 | ✅ | `llmResponse` nunca expone `apiKey`; campo `has_api_key` (`788f875c`) |
| H4 | 📋 diferido | Menor; rotar `root`/`root` en ops. Ver `TODO_DEFERRED` §6 |
| H5 | ✅ | Mutaciones de catálogo + `POST /auth/register` → admin; lecturas/chat/run con auth. Sin env nueva |
| H6 | ✅ | `internal/ssrf`: AssertSafeHTTPURL/Host + SafeHTTPClient (CGNAT + dial pin); cableado RSS/Git/S3/PG/images/webcrawl |
| H7 | 📋 diferido | Helm secrets / Ingress. Ver `TODO_DEFERRED` §6 |
| H8–H9 | ✅ | Metrics admin-gated; health/ready without raw errors; Secure cookie + no token in browser JSON by default |
| M1 | ✅ | Rate limit valida JWT/API key; sin bypass por Bearer inválido (`57049a49`) |
| M3 | 🟨 | Access token TTL = 15m; aún sin refresh real ni denylist `jti` en logout |

Backlog operativo: [`TODO.md`](../../PUBLIC_ROADMAP.md) §P0 Seguridad.

---

## Cadena de ataque destacada (P0)

```text
# HISTÓRICO (cerrado 2026-07-21): sin autenticación en /v1/providers* → C1
# HISTÓRICO (cerrado): PUT /api/v1/users/{id} role=admin → C2

# AÚN RELEVANTE con registro abierto (H5) + seed débil (H4):
POST /api/v1/auth/register          → cuenta en sistema single-tenant
# + abuso de URLs usuario (H6 SSRF) / defaults Helm (H7)
```

---

## Findings

### Critical

#### C1 — Gestión Bifrost de providers/keys sin autenticación

| | |
|---|---|
| **Location** | `gratia-backend/internal/server/routes_providers.go` (rutas `/v1/providers*`, `/v1/models*`); `handlers/keys.go`, `handlers/providers.go` |
| **Evidence** | Handlers registrados con `http.HandlerFunc(...)` **sin** `deps.withAuth`. Solo `POST /v1/chat/completions` usa `withChatAuth`. |
| **Impact** | Cualquier cliente en la red puede listar/crear/actualizar/borrar keys de proveedores LLM vía passthrough Bifrost → robo de claves, abuso de coste, takeover del gateway. |
| **Remediation** | Envolver **todas** las rutas `/v1/providers*` (y preferiblemente `/v1/models` mutables) con auth + `requireAdmin`. No exponer admin Bifrost en Ingress público. |
| **Confidence** | 10 |

#### C2 — Escalada de privilegios: `UpdateUser` / `DeleteUser` sin admin

| | |
|---|---|
| **Location** | `handlers/users.go` `UpdateUser`, `DeleteUser`, `ListUsers`, `GetUser`; `routes_users.go` |
| **Evidence** | `CreateUser` y `RegenerateUserAPIKey` llaman `requireAdmin`. `UpdateUser` acepta `role` / `enabled` del JSON y los persiste sin comprobar admin. |
| **Impact** | Cualquier usuario autenticado se promociona a `admin`, deshabilita o borra cuentas. |
| **Remediation** | `requireAdmin` en list/get/update/delete; usuarios normales solo self-update de `name`/`password`; nunca aceptar `role` de no-admin. |
| **Confidence** | 10 |

#### C3 — Login devuelve `passwordHash` Argon2id en JSON

| | |
|---|---|
| **Location** | `handlers/auth.go` `LoginHandler` (~233–237); `db.GratiaUser` con `json:"passwordHash"` |
| **Evidence** | Register hace `user.PasswordHash = ""` antes de serializar; **login no**. El hash PHC completo sale en la respuesta. |
| **Impact** | Filtración del hash de contraseña en cada login (logs de proxy, XSS, extensiones, historial). Facilita cracking offline. |
| **Remediation** | Siempre `user.PasswordHash = ""` (o DTO sin el campo) antes de cualquier encode; añadir test de regresión. |
| **Confidence** | 10 |

#### C4 — JWT secret por defecto hardcoded si `JWT_SECRET` vacío

| | |
|---|---|
| **Location** | `auth/jwt.go` `defaultJWTSecret = "gratia-dev-secret"`; Helm `api-secret.yaml` default `change-me-in-production`; `values-prod.yaml` / `values-lite.yaml` secrets débiles |
| **Evidence** | `NewTokenService("")` cae al secreto de desarrollo. Charts y `.env.example` usan placeholders predecibles. |
| **Impact** | Forja de JWT de cualquier usuario/admin sin credenciales. |
| **Remediation** | Fail-closed si secret vacío/corto/conocido; generar secreto al install; nunca default en código de release. |
| **Confidence** | 10 |

---

### High

#### H1 — IDOR en chat sessions / mensajes

| | |
|---|---|
| **Location** | `chat.go` `GetChatSession`; `chat_sessions.go` `DeleteChatSession` / `PatchChatSession`; `chat_messages.go` `ListChatMessages` / `PostChatMessage` |
| **Evidence** | Operan por UUID de sesión. Attachments y `RunChatSession` sí comprueban `session.UserID`; get/list/delete/patch/post a menudo **no**. SQL: `DeleteChatSession` / `GetChatSessionByID` sin filtro `user_id`. |
| **Impact** | Leer, modificar o borrar conversaciones de otros usuarios si se conoce/adivina el UUID. |
| **Remediation** | Helper `requireSessionOwner` en todos los handlers scoped a sesión. |
| **Confidence** | 10 |

#### H2 — Endpoints `/api/v1/admin/background-jobs*` sin `requireAdmin`

| | |
|---|---|
| **Location** | `routes_admin.go`; `handlers/background_jobs_admin.go` |
| **Evidence** | Solo `deps.withAuth`. Ningún handler llama `requireAdmin`. |
| **Impact** | Cualquier usuario pausa kinds, reencola, cancela o borra jobs (DoS a ingest/reconcile; posible leak de payloads/errores). |
| **Remediation** | Middleware o `requireAdmin` en todo `/api/v1/admin/*`. |
| **Confidence** | 10 |

#### H3 — `GetLLM` devuelve `apiKey` en claro

| | |
|---|---|
| **Location** | `handlers/llm.go` `GetLLM`; `llm_response.go` |
| **Evidence** | `ListLLMs` llama `redactLLMAPIKeys`; `GetLLM` serializa el row completo con key. |
| **Impact** | Cualquier autenticado exfiltra claves de proveedores LLM desde la DB. |
| **Remediation** | Redactar en Get; devolver `has_api_key`; cifrar at-rest si es posible. |
| **Confidence** | 10 |

#### H4 — Seed admin `root` / `root` fijo en migración

| | |
|---|---|
| **Location** | `migrations/00001_init.sql:270–273`; banner `server/banner.go` |
| **Impact** | Admin instantáneo en cualquier despliegue no endurecido. |
| **Remediation** | Password aleatorio desde secreto; forzar cambio en primer login; refuse start en prod si hash default presente. |
| **Confidence** | 10 |

#### H5 — Registro abierto + tenancy plana

| | |
|---|---|
| **Location** | `POST /api/v1/auth/register`; CRUD agents/knowledge/tools/datasources/LLMs con solo `withAuth` |
| **Impact** | Entrada trivial al sistema; cualquier registrado muta datos compartidos y, con C2, se hace admin. Datasources exponen `config` (credenciales DB/S3) a todos los autenticados. |
| **Remediation** | Desactivar register en prod / invite-only; RBAC explícito; redactar secretos en list/get. |
| **Confidence** | 9 |

#### H6 — SSRF: RSS / Git / S3 endpoint / Postgres probe / imágenes generadas

| | |
|---|---|
| **Location** | `knowledgesvc/rsssync.go`; `datasources/git_probe.go` + `knowledgesvc/gitclient.go`; `storage/s3_from_config.go`; `datasources/probe.go`; `chatmedia/generated_images.go` |
| **Evidence** | Webcrawl tiene `assertSafeFetchTarget` + redirect re-check. El resto diala URLs/hosts controlados por el usuario **sin** ese guard. |
| **Impact** | Acceso a metadata cloud (`169.254.169.254`), servicios internos del cluster, port-scan vía probe Postgres. |
| **Remediation** | Unificar política SSRF (+ dialer que pinnea IP); aplicar a todos los fetchers/probes. |
| **Confidence** | 8–9 |

#### H7 — Defaults Helm/prod inseguros y exposición de infra

| | |
|---|---|
| **Location** | `deploy/k3s-dev/helm/gratiamesh/` (`values-prod.yaml`, `api-secret.yaml`, `api-configmap.yaml`, Ingress) |
| **Evidence** | JWT/encryption placeholders; `DATABASE_URL` con password en ConfigMap; Ingress puede exponer Bifrost/SeaweedFS/Tika. |
| **Impact** | Copy-paste “prod” = secretos forjables + superficie interna pública. |
| **Remediation** | Secrets externos; password solo en Secret; no Ingress de Bifrost/S3/Tika; NetworkPolicy siempre on en perfiles públicos. |
| **Confidence** | 9 |

#### H8 — `/metrics` y errores verbose públicos

| | |
|---|---|
| **Location** | `routes_system.go` `GET /metrics`; `handlers/health.go` / ready |
| **Impact** | Reconocimiento de capacidad; strings de error pueden filtrar detalles de DB/Bifrost. |
| **Remediation** | Metrics solo red interna / auth; health genérico hacia fuera. |
| **Confidence** | 9 |

#### H9 — Cookie `Secure: false` + token en body JSON

| | |
|---|---|
| **Location** | `auth/middleware.go` `SetAuthCookie`; `handlers/auth.go` login/register |
| **Impact** | Cookie enviable por HTTP; `access_token` en JSON elude HttpOnly (XSS/logs). Refresh token es UUID no validado (falsa sensación de control). |
| **Remediation** | `Secure: true` detrás de TLS; cookie-only para browser; Bearer-only para API; implementar o quitar refresh. |
| **Confidence** | 8–9 |

---

### Medium

#### M1 — Bypass de rate limit con `Authorization: Bearer …` inválido

`dynamic_ratelimit.go`: presencia de prefijo Bearer salta el límite **sin validar** el token. Cookie check busca `gratia_session` pero la cookie real es `gratia_access_token`. Facilita brute-force de login/register.

#### M2 — Login no comprueba `user.Enabled`

Middleware sí rechaza disabled; login emite JWT igualmente.

#### M3 — Logout no invalida JWT

Solo borra cookie; token Bearer válido hasta `exp` (24h). Sin `jti`/denylist.

#### M4 — XSS en UI admin (`innerHTML` sin escape)

p.ej. `agents/page.js`, `datasources/page.js` interpolan nombres crudos. Chat usa `escapeHtml` en muchos sitios, pero hay contextos `onclick` con riesgo de breakout por comillas.

#### M5 — Sin middleware de security headers

No CSP / `X-Frame-Options` / HSTS globales. Solo `nosniff` en helpers JSON.

#### M6 — Credenciales datasource en plaintext en JSON API

`ListDatasources` / `GetDatasource` devuelven `config` completo (password incluido).

#### M7 — Argon2id `t=1` bajo

Memoria 64 MiB OK; time cost bajo frente a guías OWASP actuales.

#### M8 — Webcrawl SSRF: DNS rebinding / CGNAT

`LookupIP` luego dial sin pin; `100.64.0.0/10` no bloqueado por `IP.IsPrivate`.

#### M9 — DuckDB (si build tag): path local + `enable_external_access`

Riesgo de lectura de filesystem / fetch remoto cuando el backend DuckDB está activo.

#### M10 — Prompt injection → `mutate_graph` cuando write enabled

Sin shell tools (bien); integridad del grafo sí en riesgo.

#### M11 — `X-Forwarded-For` confiable para rate-limit key

Spoofable sin proxy de confianza configurado.

#### M12 — OpenAPI `/docs` + `/openapi.json` públicos

Facilita enumeración de superficie (aceptable en OSS; restringir en prod cerrado).

---

### Low / Info

| ID | Hallazgo |
|----|----------|
| L1 | Avatar agent: redirect latente a URL externa si se envenena DB |
| L2 | MCP URLs persistidas sin validación (cliente aún no diala) |
| L3 | Content-Disposition con filename poco sanitizado |
| L4 | Sin política de longitud mínima de password |
| L5 | Uploads con límites (25–50 MiB) pero sin middleware global de body size |
| L6 | gRPC worker con transport insecure (asumido red privada) |
| I1 | Buen hashing Argon2id + compare constante |
| I2 | sqlc / vectorrepo parametrizados; sin command injection productivo |

---

## Controles positivos (mantener)

- Argon2id PHC + `subtle.ConstantTimeCompare`
- JWT solo HS256; rechazo de otros algs
- Cookie HttpOnly + SameSite=Strict
- API keys `sl_*` almacenadas como SHA-256; plaintext una sola vez
- Middleware JWT revalida usuario `enabled` desde DB
- `requireAdmin` lee rol desde DB (no confía solo en claim JWT)
- Chat completions exige JWT o `sl_*`
- SSRF en **webcrawl** con redirect re-validation + límite de body
- Object keys con sanitización anti-path-traversal
- Sin tools de shell/filesystem en el runtime de agentes
- Imagen distroless `:nonroot`; multi-stage sin `.env` en layers
- `SECURITY.md` y targets `make trivy-*`
- Validación SQL read-only en dataagent (AST + blocklist + LIMIT)

---

## Prioridad de remediación

| Orden | Ítems | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|-------|--------|-------------|------|--------|------------|--------------|
| 1 | C1 auth en `/v1/providers*` | S | ~50 | alto | `routes_providers.go` | test negativo unauth 401 |
| 2 | C2 `requireAdmin` users + C3 strip hash login | S | ~80 | alto | `handlers/users.go`, `auth.go` | test escalate 403; login sin `passwordHash` |
| 3 | C4 fail-closed JWT secret | S | ~40 | alto | `jwt.go`, Helm | arranque sin secret falla |
| 4 | H1 session owner + H2 admin jobs + H3 redact GetLLM | M | ~200 | alto | chat/*, admin, llm | IDOR tests; admin 403 |
| 5 | H5 disable register / RBAC documentado | S–M | ~100 | medio | auth + settings | E2E register off |
| 6 | H6 unificar SSRF | M | ~250 | alto | knowledgesvc, datasources, chatmedia | tests 169.254 / 10.0.0.0 |
| 7 | H7/H8/H9 Helm + metrics + cookie Secure | M | ~150 | medio | helm, middleware | checklist deploy |
| 8 | M1–M5 rate limit, headers, XSS | M | ~200 | medio | middleware, frontend | Playwright + curl |

**No estimar duración** (política del repo): usar solo la matriz anterior.

---

## Checklist de despliegue seguro (operador)

- [ ] Rotar inmediatamente `root`/`root`
- [ ] `JWT_SECRET` ≥ 32 bytes aleatorios; sin defaults de chart
- [ ] Rotar `BIFROST_ENCRYPTION_KEY`, passwords DB/S3
- [ ] Deshabilitar o proteger `POST /api/v1/auth/register`
- [ ] No publicar Bifrost / Postgres / SeaweedFS / Tika / `/metrics` en Internet
- [ ] TLS extremo a extremo; cookie `Secure`
- [ ] NetworkPolicy on; `securityContext` non-root en todos los pods
- [ ] `make trivy-security` limpio antes de release
- [ ] Tras fixes P0: tests negativos de authz + E2E login

---

## Limitaciones de esta auditoría

- Revisión **estática**; no pentest dinámico contra un cluster live ni fuzzing.
- No se ejecutó `govulncheck` / Trivy en esta sesión (targets Makefile disponibles).
- Dependencias Go/npm: no se enumeraron CVEs por versión; conviene `make trivy-fs` + `govulncheck ./...` en CI.
- Modelo de amenaza asume multi-usuario; si el producto es **single-tenant admin-only**, documentarlo en `SECURITY.md` y cerrar register/RBAC en consecuencia.

---

## Referencias internas

- Política: [`SECURITY.md`](../../SECURITY.md)
- Deploy: [`docs/DEPLOY.md`](../DEPLOY.md), [`docs/OPERATIONS.md`](../OPERATIONS.md)
- Reglas: `.cursor/rules/go-security.mdc`
- Audit previo (no seguridad): [`docs/audits/ponytail-audit-2026-07-15.md`](./ponytail-audit-2026-07-15.md)
