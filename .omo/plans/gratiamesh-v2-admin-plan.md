# GratiaMesh — V2 Admin en /v2/ (login primero)

> Estado: **línea base v2 desplegada y verificada** · Fecha: 2026-08-22
> Alcance: `gratia-frontend/` (Astro 6 + Tailwind v4 + Alpine.js) + `gratia-backend/` (Go embed, 0 cambios de router)
> Rutas: `/v2/` (landing) · `/v2/login` (login Alpine) · `/v2/manage/users` · `/v2/manage/settings` · assets `/v2/_astro` → servidos por el FileServer existente
> **Verificado en producción:** `https://gratiamesh.local/v2/` → 200 con HTML completo; assets CSS/JS → 200; login anónimo → 200; con sesión root → `/v2/`, `/v2/manage/users`, `/v2/manage/settings` → 200.

---

## 0. Contexto

El admin v1 es Astro static + JS vanilla imperativo (~2.024 usos de `getElementById`/`innerHTML`). Se adopta **Alpine.js v3** (paso 0 del plan `gratiamesh-alpine-frontend-plan.md`) y se construye un **admin v2** servido bajo `/v2/…`, empezando por la página de **login**.

**Decisión de arquitectura (tomada por el usuario):**
- **Páginas dentro del proyecto Astro existente** (`gratia-frontend/src/pages/v2/`), no un proyecto nuevo. Comparten tooling/tailwind pero con shell v2 propio (`V2Layout.astro`, sin sidebar v1).
- Tras login correcto → redirigir a **`/v2/`** (landing del nuevo admin).

## 1. Viabilidad (verificada el 2026-08-22)

- El backend monta `http.FileServer(http.FS(staticFS))` en `"/*"` (`internal/server/routes_system.go:61-73`), con exclusiones solo para `/api`, `/v1`, `/health`, `/docs`, `/metrics`, `/.well-known`.
- **`/v2/*` no está excluido** → `GET /v2/login` ya sirve `dist/v2/login/index.html` y `GET /v2` -> `dist/v2/index.html`. **Cero cambios en el router Go.**
- Cookie de sesión `SameSite=Strict` compartida: `/v2` y `/` son mismo site → `POST /api/v1/auth/login` y `GET /api/v1/auth/me` funcionan sin cambios.
- `go:embed all:web/dist` embebe recursivamente → `dist/v2/` queda dentro del mismo binario.

## 2. Implementado

### 2.1 Alpine.js (Paso 0 — bundle)
- **Paquete real:** `@astrojs/alpinejs` (⚠️ `@astrojs/alpine` NO existe en npm — el `npx astro add alpine` cuelga por interacción; instalado a mano y configurado en `astro.config.mjs`).
- `astro.config.mjs` → `integrations: [alpinejs()]`.
- `package.json` +: `@astrojs/alpinejs ^1.0.0`, `alpinejs ^3.16.2`.
- Build: Alpine queda en el chunk compartido `dist/_astro/page.lQInjubX.js` (53 KB min /~15 KB gz) referenciado desde **todas** las páginas (14 v1 + 2 v2).

### 2.2 Ficheros nuevos
| Fichero | Contenido |
|---|---|
| `src/layouts/V2Layout.astro` | Shell v2 → **refactorizado a layout Foundry**: banner (branding, project selector, search ⌘K, top sections Home/Discover/Build/Operate/Manage/Docs, theme toggle, perfil+logout), left rail por sección con la **estructura real de GratiaMesh** (Build/Operate/Manage + badges `soon`), breadcrumb, command palette Ctrl+K. Valida sesión (`fetch /api/v1/auth/me` → `/v2/login` si 401). |
| `src/pages/v2/login.astro` | Login Alpine: `x-data="g2Login()"`, `x-model` email/password, `@submit.prevent="doLogin"`, estado `loading/error`, health dots. Componente registrado con `alpine:init`. Redirige a **`/v2/`** tras éxito. |
| `src/pages/v2/index.astro` | Landing v2: `x-data="v2Dashboard()"`, carga `/api/v1/users` (cookie compartida) y muestra 10 usuarios con `x-for`. Placeholder del dashboard. |
| `src/pages/v2/manage/users.astro` | **CRUD de usuarios** Alpine sobre `/api/v1/users`: tabla densa (avatar, email mono, badge rol, estado, API key), búsqueda + filtros, modal create/edit (password en alta, rol radio, toggle enabled, 409 handle), confirm dialog de borrado, regenerar API key con "copy now". `data-testid` para E2E. |
| `src/pages/v2/manage/settings.astro` | **Settings Alpine** sobre `GET/PATCH /api/v1/app-settings`: layout Foundry con nav lateral sticky + scroll-spy, secciones (General+branding avatar, Rate limit, Concurrency, Extraction, Chunking, Knowledge sync, Token quotas read-only), filas label+desc/control, switches, header con "Unsaved changes" + Save sticky, upload/remove avatar. |

### 2.3 Infraestructura / fixes
- `.gitignore`: el rule global `v2/` (docker legacy) tambiń capturaba `gratia-frontend/src/pages/v2/` **y** `gratia-backend/internal/static/web/dist/v2/` → añadidas negaciones `!gratia-frontend/src/pages/v2/` y `!gratia-backend/internal/static/web/dist/v2/`. Sin esto, un clone fresco perdía las páginas v2 embebidas (`go:embed`).
- `.g2-main { overflow-x: auto }` creaba un scroll-container que **rompía `position: sticky`** del nav de Settings y el scroll-spy → cambiado a `overflow-x: clip`.

### 2.3bis Verificación ejecutada
- `npm run build` → 19 páginas (incl. `/v2`, `/v2/login`, `/v2/manage/{users,settings}`). ✅
- `npm run preview` → `200` en `/v2/`, `/v2/login/`, `/v2/manage/users/`, `/v2/manage/settings/`. ✅
- **QA visual** (Playwright + Chrome channel): screenshots dark/light de Settings valorados como "clean, Foundry-like"; verificado sticky nav + scroll-spy (top 64, activo "Extraction" tras scroll). ✅
- **Producción** (`https://gratiamesh.local`): `/v2/` 200 + assets 200; rutas v2 200 con sesión root. ✅ (Nota: requiere el rebuild del pod — ver §Riesgos.)

## 3. Decisiones abiertas / pendientes

| # | Tema | Estado |
|---|---|---|
| 1 | **Bundle en páginas v1**: `@astrojs/alpinejs` inyecta el chunk compartido en TAMBIÉN las 14 páginas v1 (~15 KB gz extra en v1 que no usa Alpine). Decisión: ¿aceptar (simple) o mover a `<script>` solo-páginas-v2? | **abierto** |
| 2 | **E2E v2**: crear `e2e/v2.spec.ts` (login → /v2 → users/settings → logout) | pendiente |
| 3 | CSS scoped con `@astrojs/alpinejs` + `is:inline` | ✅ ok (scoped en cada página) |
| 4 | `astro dev` con Node≥22.12 (local v20) | usar `~/.nvm/versions/node/v22.12.0/bin` |
| 5 | Redirección `/v2/login` si ya hay sesión → `/v2/` (evitar que el login se vea autenticado) | pendiente |
| 6 | Resto de secciones del rail (`/v2/build/*`, `/v2/operate/*`) — marcadas `soon` | pendiente (siguiente PR) |
| 7 | Home v2 real (dashboard con KPIs/entitlements) | pendiente |

## 4. Roadmap v2

1. ✅ Login + landing v2 (PR `f2179627`).
2. ✅ Users (PR `6fabc684`) + Settings (PR `97bc8902`) + rediseño Settings Foundry (PR `7a63eab7`).
3. ⏳ E2E v2 + redirección login-autenticado.
4. ⏳ Migrar secciones admin: `operate/jobs` → `build/*` (llms, agents, playground, knowledge) → dashboard real.
5. ⏳ Home v2 real (stats, jobs, health).

## 5. Riesgos

| Riesgo | Mitigación |
|---|---|
| Bundle Alpine en todo el sitio (incluso v1) | decidir (v2) scope-only con `<script>` por página o aceptar +15KB gz |
| `alpine:init` no dispara con build minificado | patrón canónico usado; testear manualmente en browser antes de merge |
| Login heredado (v1) y login v2 rompen cookies | mismo endpoint/same-site: no afecta |
| `x-cloak` mientras carga | incluido CSS `[x-cloak]{display:none!important}` en login |
| Embebido binario sin v2 hasta rebuild (make build) | `make frontend-embed` cada cambio (NO solo `frontend-sync`); **si el pod no reconstruye, `/v2` da 404/HTML viejo hasta que el pod de API se reinicia/rebuild** — verificado 2026-08-22: tras sync + reinicio del pod, `/v2/` quedó disponible |

## 6. Comandos

```bash
cd gratia-frontend
npx astro add alpinejs          # interactivo: NO usar; instalar manual
npm install @astrojs/alpinejs  # nombre correcto (con js)
npm run build                  # verifica dist/v2
npm run preview -- --port 4322 # smoke test local
cd .. && make frontend-embed    # sync + trigger rebuild air del pod (recomendado)
make build                     # binario con v2 embebido (release)
```

> **Nota operativa (2026-08-22):** `https://gratiamesh.local/v2/` reportado "no disponible". Causa: el pod de API servía un binario anterior al sync del v2. Tras `frontend-embed` (rebuild del pod) todas las rutas `/v2/*` responden 200. Si `/v2` vuelve a fallar: `make logs-api` para ver si air reconstruyó, o forzar rebuild del pod.