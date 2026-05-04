# Buenas prácticas aplicadas (SofIA Light)

Este documento resume las **buenas prácticas ya implementadas** en `gratiamesh` (en el estado actual del repositorio).

## 1) Auth y sesiones (server-side)

- **Sesión persistida en servidor** (tabla `sessions`) y **cookie `HttpOnly`** para autenticar la UI/Admin.
- **Validación en cada request** a la API bajo `/api/v1/*` mediante middleware.
- **Autorización (RBAC) básica**: la mayoría de `/api/v1/*` requiere **admin**; se exceptúan health/version y endpoints de auth públicos.

Archivos relacionados:
- `backend/services/auth.py`: creación/borrado/verificación de sesión.
- `backend/middlewares/auth_middleware.py`: enforcement de sesión/admin en `/api/v1/*`.
- `backend/api/__init__.py`: endpoints `/api/v1/auth/login`, `/api/v1/auth/me`, `/api/v1/auth/logout`.

## 2) Rate limiting por actor y por ruta (SlowAPI)

Objetivo: reducir abuso/bruteforce y repartir carga de forma más justa.

- **Clave por actor**:
  - Si hay usuario autenticado: `user:<id>`.
  - Si no hay sesión: fallback a **IP**.
- **Límites por ruta** (además del límite global):
  - `POST /api/v1/auth/login`: `10/minute`
  - `POST /api/v1/auth/logout`: `30/minute`
  - `GET /api/v1/auth/me`: `120/minute`

Archivos relacionados:
- `backend/middlewares/rate_limit.py`
- `backend/api/__init__.py` (decoradores `@limiter.limit(...)`)

Tests:
- `backend/tests/test_rate_limit_auth_login.py`

## 3) Auditoría: HTTP audit + eventos críticos de auth

Objetivo: trazabilidad de acciones relevantes y soporte para troubleshooting/seguridad.

### 3.1 Auditoría HTTP (existente)

- Registro automático tras respuesta para mutaciones (`POST/PUT/PATCH/DELETE`) y algunas rutas `GET` relevantes.
- El middleware evita ruido en endpoints públicos y listados masivos.

Archivos:
- `backend/middlewares/audit_middleware.py`
- `backend/services/audit_service.py` (`append_audit_event`, `should_log_http_request`, etc.)

### 3.2 Eventos críticos de auth (añadidos)

Se registran eventos explícitos con `event_kind="auth"`:
- `login_success`
- `login_failed`
- `login_denied_disabled`
- `logout`

Notas:
- No se registran passwords.
- Se almacenan `ip` y `user-agent` cuando están disponibles.

Archivos:
- `backend/api/__init__.py` (calls a `append_audit_event(...)` alrededor del login/logout)

Tests:
- `backend/tests/test_audit_auth_events.py`

## 4) Security headers + CSP

Objetivo: reducir superficie ante XSS/Clickjacking y reforzar políticas del navegador.

- Se añaden headers OWASP comunes a todas las respuestas.
- Se añadió `Content-Security-Policy` **compatible con el frontend actual** (que usa `script/style inline`).

Nota importante:
- La CSP actual permite `'unsafe-inline'` en `script-src`/`style-src` por compatibilidad. Para endurecerla, el siguiente paso es migrar a **hashes** o **nonces** y reducir inline scripts.

Archivo:
- `backend/middlewares/security_middleware.py`

## 5) Validación de build/imagen Docker

- El build de la imagen (`make docker-build`) se validó para asegurar que:
  - el frontend Astro se compila (modo `static` para la arquitectura actual de imagen única),
  - el backend sirve `./static`,
  - los headers (incl. CSP) aparecen en la respuesta HTTP.

Archivos:
- `Dockerfile`
- `Makefile`

