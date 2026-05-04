# SofIA Light Feature: Login/Auth con cookies + Gestión de usuarios (Admin-only)

## Resumen
Añadir autenticación de usuarios a `gratiamesh` mediante **cookies de sesión**, con protección por rol:
- Solo **`/login`** es pública (sin sesión).
- **Todas las demás rutas** (incl. **`/`** Home) requieren sesión y usuario **Admin**; si no, redirección a `/login`.

Incluye:
1. UI con menú para funcionalidades de administración.
2. Página `/login` con formulario simple `user`/`password`.
3. CRUD simplificado de usuarios con campo `enabled` e indicador `isAdmin`.
4. Almacenamiento de contraseñas **cifradas/hasheadas** en DB (no guardar password en claro).
5. **Seed con BD vacía** (configurable por entorno):
   - Por defecto: un admin **`root` / `root`** (`SOFIA_LIGHT_SEED_ADMIN_*`).
   - Opcional: `SOFIA_LIGHT_SEED_LEGACY_DEMO_USERS=true` añade también `admin/admin` y `user/user` (desarrollo).

## Objetivos
1. Conseguir un flujo completo de login/logout y guardas de UI.
2. Proteger endpoints y páginas de administración para que solo **admin** acceda.
3. Implementar CRUD de usuarios (habilitado/deshabilitado) con password segura.
4. Mantener el sistema extensible para futuras entidades admin-only.

## No objetivos (por ahora)
1. Gestión avanzada de permisos por recurso (solo `isAdmin`).
2. Reset de contraseña / recuperación.
3. Multi-tenant.
4. OAuth/SSO.

## UI (Astro): estructura de Menú + páginas
### Menú superior (top nav)
- `Home` (`/`)
- `Subscriptions`, `LLMs`, `Settings`
- **Users** vive en **Settings** (primer acordeón). La ruta antigua `/admin/users` redirige a `/settings?panel=users`.

### Gestión de navegación / guardas
- En cada página admin-only se mostrará un guard:
  - Llamar a `GET /api/v1/auth/me` (con `credentials: include`)
  - Si no hay sesión o `isAdmin=false`, redirigir a `/login`

### Página de Login
Ruta: `/login` (pública)
UI:
 - Campos: `user` (username) y `password`
 - Botón “Entrar”
 - Mensaje de error si `401` o `403`

Flujo:
1. `POST /api/v1/auth/login` con `username,password`
2. Back devuelve `200` y seta cookie de sesión
3. Redirige a `/` (Home)

## Backend (FastAPI): modelo de datos y endpoints
### Modelo de datos
Tabla `users` (SQLite):
- `id` (int, PK)
- `username` (string, unique, not null)
- `full_name` (string, not null o nullable según preferencia)
- `password_hash` (string, not null)  // hash PBKDF2/bcrypt
- `password_salt` (string, not null)  // si se separa de la cadena
- `is_admin` (bool, not null)
- `enabled` (bool, not null)
- `created_at`, `updated_at` (opcional, pero útil)

Tabla `sessions`:
- `session_id` (string/uuid, PK)
- `user_id` (FK a users)
- `created_at` (datetime)
- `expires_at` (datetime) (opcional, recomendado)

### Cifrado/hasheo de password
Recomendación sin dependencias extra:
- Usar `hashlib.pbkdf2_hmac("sha256", password, salt, iterations)`
- Guardar `salt` y `hash` en DB (o concatenar ambos)
- Iteraciones configurables por env (ej. 210000)

### Cookies de sesión
- Cookie: `sofialight_session`
- Propiedades:
  - `HttpOnly=true`
  - `SameSite=Lax` (o `Strict` si no hay cross-site)
  - `Secure=true` si corre con HTTPS (configurable)

### Endpoints propuestos
Públicos:
- `POST /api/v1/auth/login`
  - request: `{ "username": "...", "password": "..." }`
  - respuestas:
    - `200` OK + cookie de sesión
    - `401` credenciales incorrectas
    - `403` si usuario existe pero `enabled=false` (opcional)
- `POST /api/v1/auth/logout`
  - `200` + borrar sesión + clear cookie
- `GET /api/v1/auth/me`
  - `200` `{ user: { id, username, full_name, isAdmin, enabled } }` si sesión activa
  - `401` si no hay sesión

Admin-only:
- `GET /api/v1/users` (list con paginación opcional)
- `POST /api/v1/users` (crear usuario)
  - request: `{ username, full_name, password, isAdmin, enabled }`
  - valida password no vacía
- `GET /api/v1/users/{id}`
- `PUT /api/v1/users/{id}`
  - permite actualizar `full_name`, `isAdmin`, `enabled`
  - password opcional: si viene, re-hashear; si no viene, no cambiar
- `DELETE /api/v1/users/{id}`

Protección de endpoints existentes:
- Recomendación: proteger todos los endpoints `/api/v1/*` excepto:
  - `/health`, `/ready`, `/version`
  - endpoints `auth/*`
  - y static assets
- Así se garantiza que aunque un usuario intente consumir APIs, no podrá.

## Seed de usuarios por defecto
En startup (después de init_db):
1. Si no existe ningún usuario, crear:
   - `admin` / `admin` con `is_admin=true`, `enabled=true`
   - `user` / `user` con `is_admin=false`, `enabled=true`
2. Log/observabilidad:
   - no imprimir password en claro en logs
   - registrar solo que se creó seed (opcional)

## UX / Errores
- Si `enabled=false`:
  - login: `403` con `detail` “User disabled”
- Si no admin:
  - endpoints admin-only: `403`
  - UI: redirect a `/login?reason=not_admin`

## Criterios de aceptación (Done)
1. Solo `/login` es accesible sin sesión; **`/` y el resto** requieren admin (guard en `BaseLayout`).
2. Cualquier ruta distinta de `/login` (incluye `/`, `/settings`, etc.) requiere sesión **y** `isAdmin`; si no hay sesión → `/login`; si hay sesión pero no admin → `/login?reason=not_admin`. La ruta `/api-explorer` redirige a `/settings` tras comprobar admin.
3. Login con `admin/admin` entra a `/` (Home).
4. Login con `user/user` no tiene acceso admin (redirección o 403).
5. CRUD usuarios funciona:
   - crear/editar/enable/disable
   - password en DB no se almacena en claro
6. Se crean seeds por defecto para pruebas.

## Tests (plan)
- Backend (pytest):
  - login correcto (admin)
  - login incorrecto (401)
  - usuario no admin (entra pero no puede acceder endpoints admin-only: 403)
  - `enabled=false` (403)
  - CRUD usuarios: crear + update + enable/disable + hash cambia si se actualiza password
- UI (Vitest):
  - test de guard de UI: si `GET /auth/me` devuelve 401/403, redirige a `/login`

