# Plan — `gratiamesh.com`: landing en `/` + CTA Demo → Console admin

> **Estado:** en curso — Console en **`/admin/`** (sin prefijo `/v2` en UI); landing en `/` vía Caddy en Compose público.  
> **Objetivo:** que **`https://gratiamesh.com/`** (y `www`) muestre la **landing de marketing** (`landing/`), con un botón **Demo** que lleve a la **Gratia Console** (`/admin/`), sin romper `/app`, API ni TLS en el VPS de prueba/producción.  
> **Relacionado:** [`PLAN_LANDING_PAGE.md`](PLAN_LANDING_PAGE.md) (contenido y diseño) · [`TEST_VPS_OVH.md`](TEST_VPS_OVH.md) (Compose público) · [`GTM_POSITIONING.md`](GTM_POSITIONING.md).

---

## 1. Situación actual

| Pieza | Hoy |
|-------|-----|
| DNS | `gratiamesh.com` y `www` → VPS OVH (mismo bloque TLS que `vps-*.ovh.net`) |
| Proxy | Caddy (`deploy/compose`, profile `public`): **todo** el tráfico HTTP(S) → `api:8080` salvo `/grafana/*` |
| Raíz `/` | Astro embebido en Go: [`gratia-frontend/src/pages/index.astro`](../gratia-frontend/src/pages/index.astro) → **redirect a `/admin/`** |
| Landing | Carpeta [`landing/`](../landing/) desplegada en **GitHub Pages** (`guestbyte.github.io/gratiamesh/`), canonical/OG apuntan a Pages |
| CTAs landing | Hero: quickstart + GitHub — **no hay “Live demo”** hacia la instancia pública |
| Console admin | `https://gratiamesh.com/admin/login` (misma cookie host que el resto del producto) |

**Brecha:** el visitante que escribe `gratiamesh.com` entra directo al redirect de la Console, no al mensaje de producto ni al funnel marketing → prueba.

---

## 2. Objetivo (definición de éxito)

1. **`GET /`** devuelve `landing/index.html` (200, cacheable) en `gratiamesh.com` y `www`.
2. **Botón Demo** visible en hero y barra superior (misma jerarquía que en §3.6 de `PLAN_LANDING_PAGE.md`): destino **`/admin/login`** (misma origen; sin `target=_blank` por defecto para conservar sesión).
3. Rutas de producto **sin cambio de URL** para usuarios existentes: `/admin/*`, `/app/*`, `/api/*`, `/v1/*`, `/health`, `/docs`, `/openapi.json`, `/metrics`, branding público, etc.
4. **GitHub Pages** sigue como preview de PRs/contenido; tras el cutover, **canonical y Open Graph** de la landing apuntan a `https://gratiamesh.com/`.
5. **Verificación:** curl/browser en VPS — `/` HTML de landing; clic Demo → login Console; Lighthouse de la landing en el dominio real ≥ objetivos del plan de landing.

---

## 3. Decisiones de arquitectura

### 3.1 Opciones evaluadas

| Opción | Descripción | Pros | Contras |
|--------|-------------|------|---------|
| **A — Mismo host, Caddy sirve `landing/`** | Reglas de path en Caddy; estático en `/` y assets de landing; proxy al API para producto | Un certificado, un dominio, Demo en `/admin` relativo, cookies ya alineadas | Hay que mantener lista de prefijos de producto y montar `landing/` en el contenedor Caddy |
| **B — Apex → GitHub Pages, producto en subdominio** | `gratiamesh.com` = Pages; `console.gratiamesh.com` = VPS | Landing desacoplada del deploy del producto | Dos orígenes, cookies distintas, Demo = URL absoluta cross-subdomain, más DNS/SSL |
| **C — Solo cambiar redirect en Go** | Servir landing desde el binario (`go:embed` landing) en `/` | Un solo servicio | Mezcla artefactos marketing + app, `make frontend-embed` más pesado, peor caché/CDN |

**Recomendación:** **Opción A** — coherente con el despliegue actual (`GRATIA_PUBLIC_HOST=gratiamesh.com,www.gratiamesh.com,...`) y con el CTA Demo en la misma origen.

### 3.2 Reglas de enrutado (Caddy, mismo bloque `{$GRATIA_PUBLIC_HOST}`)

Orden de `handle` (más específico primero):

1. **`/grafana`, `/grafana/*`** → Grafana (sin cambio).
2. **Producto (proxy `api:8080`)** — matcher `@product` con prefijos/rutas exactas:
   - `/api`, `/api/*`
   - `/v1`, `/v1/*`
   - `/admin`, `/admin/*`
   - `/app`, `/app/*`
   - `/health`, `/livez`, `/metrics`
   - `/docs`, `/docs/*`
   - `/openapi.json`
   - `/.well-known/*` (p. ej. `security.txt` del API)
   - Rutas legacy admin si siguen existiendo en el router (`/login`, `/dashboard`, … — validar contra `legacyAdminUIRedirect` en Go al implementar)
3. **Assets de landing** — rutas estáticas conocidas del repo `landing/`:
   - `/assets/*`, `/styles.css`, `/landing.js`
4. **Raíz y resto marketing** — `file_server` con `root` `/srv/landing`:
   - `/` → `index.html`
   - No usar catch-all `try_files` hacia `index.html` salvo para `/` explícito (evitar enmascarar 404 de rutas inventadas que deberían ir al producto).

**Conflictos de path:** la landing usa `assets/`; el embed Astro usa principalmente `/_astro/` y rutas bajo `/admin/`. Riesgo bajo en `/styles.css` y `/landing.js` (nombres propios de la landing). Si en el futuro el producto publicara un fichero homónimo en la raíz, priorizar el matcher `@product` o renombrar assets de landing (`/site/...`) — solo si aparece conflicto real.

### 3.3 Entrega del directorio `landing/` en Compose

| Enfoque | Uso |
|---------|-----|
| **Bind mount** `../../landing:/srv/landing:ro` en el servicio `caddy` | Dev/VPS con repo o rsync; actualización = `git pull` / `make vps-sync` + `compose up` |
| **Imagen Caddy custom** (multi-stage copy `landing/`) | Releases Hub sin montar repo en el host |
| **Sincronización en `install-compose.sh`** | Descargar tarball o `curl` artefacto `landing.zip` del release — útil para hosts sin clon |

**Recomendación v1:** bind mount en VPS de prueba; documentar en `deploy/compose/README.md`; para instalación “solo curl compose.yml”, añadir paso que baje `landing/` del tag de release o clone shallow.

### 3.4 Paridad `deploy/bare`

Replicar las mismas reglas en `deploy/bare/Caddyfile.public` (y `Caddyfile.docker` si aplica) para despliegues host + Caddy fuera de Compose.

### 3.5 GitHub Pages

- **Mantener** workflow [`.github/workflows/landing-pages.yml`](../.github/workflows/landing-pages.yml) como staging y para forks.
- Tras cutover en producción: en `landing/index.html`, `canonical`, `og:url` y JSON-LD `url` → `https://gratiamesh.com/`.
- Opcional: en Pages, banner “You are viewing the GitHub mirror; production: gratiamesh.com” (solo si aporta claridad).

---

## 4. CTA Demo (producto y copy)

### 4.1 URL destino

| Entorno | URL Demo |
|---------|----------|
| Producción / VPS (`gratiamesh.com`) | **`/admin/login`** (relativo) |
| GitHub Pages (`/gratiamesh/`) | **`https://gratiamesh.com/admin/login`** absoluto (subruta Pages no tiene API) |
| Local agente (k3s / port-forward) | Ocultar Demo o apuntar a `GRATIA_DEMO_URL` si se define |

**Implementación sugerida:** atributo `data-demo-href` en `<html>` o `<body>`:

- Por defecto en build/deploy de producción: `/admin/login`.
- En Pages: inyectar en workflow o segundo `index` snippet — o lógica en `landing.js`: si `location.hostname === 'guestbyte.github.io'` → URL absoluta producción.

Variable de entorno **no** necesaria en el API para v1 si el destino es siempre `/admin/login` en el mismo host. Opcional documentar `LANDING_DEMO_URL` en compose solo para instancias demo con otro hostname.

### 4.2 Jerarquía de CTAs (actualizar §3.6 de `PLAN_LANDING_PAGE.md`)

| Posición | Primario | Secundario |
|----------|----------|------------|
| Hero | **Live demo** → `/admin/login` | `Get started in 30 minutes` → `#quickstart` |
| Nav (desktop) | Botón **Demo** (`btn-primary` o `btn-secondary` según diseño) | `Get started` → `#quickstart` |
| Tras workflow | Mantener quickstart | Añadir enlace texto “Open the Console” → Demo |
| CTA final | Sin sustituir “Start weaving” (GitHub); opcional tercera línea “Try the live demo” |

**i18n (fuente EN):**

- `nav.demo` → “Live demo”
- `hero.cta_demo` → “Try the live demo”
- ES: “Probar la demo en vivo” / “Demo en vivo”

**Política de pestaña:** misma pestaña (`rel` no `noopener` innecesario). No abrir admin en `_blank` salvo petición explícita.

### 4.3 Autenticación y expectativas

- El Demo **no** es login anónimo: lleva a la pantalla de login de la Console.
- Instancia pública de prueba: credenciales seed documentadas en [`UI_MANUAL_TEST.md`](UI_MANUAL_TEST.md) — **rotar** en cualquier entorno no-dev; el plan no introduce usuario demo read-only (futuro: cuenta `demo@` + rate limit + `noindex` en `/admin` para crawlers).
- **Cookies:** `SameSite=Strict` y host único — sin cambios si landing y Console comparten `gratiamesh.com`.
- **Rate limit / abuso:** sin cambio en v1; revisar si la instancia pública recibe tráfico masivo tras anunciar Demo.

---

## 5. SEO y analítica

- **`/`:** `title`, description, OG/Twitter, canonical `https://gratiamesh.com/`.
- **Console `/admin`:** opcional `noindex` en layout V2 (fase posterior; no bloqueante).
- **Sitemap:** incluir solo `https://gratiamesh.com/` (landing); no listar `/admin`.
- **Analytics:** alineado con `PLAN_LANDING_PAGE.md` §10 (Plausible/GoatCounter opt-in); evento `demo_click` en el botón si se instrumenta.

---

## 6. Plan de implementación (fases)

### Fase 0 — Decisión (este documento)

- [x] Elegir opción A (Caddy mismo host).
- [ ] Confirmar con producto: hero primario = Demo vs quickstart (recomendación: **Demo primario** en instancia pública ya desplegada).

### Fase 1 — Infra (`deploy/compose` + bare)

- [ ] Extender `configs.caddyfile` en [`docker-compose.yml`](../deploy/compose/docker-compose.yml) con matchers §3.2.
- [ ] Volumen `landing` → `/srv/landing:ro` en servicio `caddy`.
- [ ] Actualizar [`deploy/compose/README.md`](../deploy/compose/README.md) y ejemplo `.env` si hace falta.
- [ ] Espejo en `deploy/bare/Caddyfile.public`.
- [ ] Smoke: `curl -sS https://gratiamesh.com/ | head` contiene `<title>` de landing; `curl -sS -o /dev/null -w '%{http_code}' https://gratiamesh.com/admin/login` → 200.

### Fase 2 — Landing (`landing/`)

- [ ] Botones Demo (nav + hero + opcional workflow/CTA).
- [ ] Claves i18n EN/ES en [`landing.js`](../landing/landing.js).
- [ ] Lógica `demoHref` (relativo vs absoluto para GitHub Pages).
- [ ] Actualizar canonical/OG/JSON-LD a `gratiamesh.com`.
- [ ] Revisar contraste y foco del nuevo CTA (accesibilidad).

### Fase 3 — Despliegue VPS

- [ ] `rsync` / release incluye `landing/`.
- [ ] `docker compose --profile public ... up -d` en OVH.
- [ ] Comprobar `www` y apex.
- [ ] Actualizar [`TEST_VPS_OVH.md`](TEST_VPS_OVH.md): “Home = landing; Demo → Console”.

### Fase 4 — Documentación y checklist

- [ ] Enlazar este plan desde `PLAN_LANDING_PAGE.md` §12 (dominio custom).
- [ ] Marcar ítem checklist §13 si aplica (“CTA demo hacia instancia pública”).
- [ ] Opcional: captura UI en landing con URL `gratiamesh.com` en texto alternativo.

**No tocar** `gratia-frontend/` ni `make frontend-embed` salvo que se decida servir landing desde Go (descartado en §3.1).

---

## 7. Matriz de estimación (regla repo §14)

| Ítem | Complejidad / ~LOC / riesgo / superficie / verificación |
|------|--------------------------------------------------------|
| Caddy routing + volumen landing | `M` / ~80 LOC yaml+Caddy / **medio** (olvidar un prefijo API rompe cliente) / `deploy/compose`, `deploy/bare` / smoke curl + login manual |
| Copy + CTAs + i18n Demo | `S` / ~40 LOC / bajo / `landing/*` / revisión visual + toggle ES |
| canonical/OG + demo URL en Pages | `S` / ~15 LOC / bajo / `landing/index.html`, `landing.js` / view-source en Pages y producción |
| VPS cutover | `S` / ops / **medio** (downtime mínimo en reload Caddy) / OVH / checklist §8 |
| Usuario demo read-only (opcional) | `L` / ~200+ / alto / auth+seed+docs / fuera de v1 |

---

## 8. Checklist de aceptación

- [ ] `https://gratiamesh.com/` muestra la landing (no redirect inmediato a `/admin/`).
- [ ] “Live demo” / “Demo en vivo” lleva a `https://gratiamesh.com/admin/login` y el login carga.
- [ ] `https://gratiamesh.com/app/` y `https://gratiamesh.com/api/v1/ready` siguen respondiendo vía API.
- [ ] `https://guestbyte.github.io/gratiamesh/` sigue funcionando; Demo apunta a producción.
- [ ] `www` y apex equivalentes para `/`.
- [ ] Documentación OVH/Compose actualizada.

---

## 9. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| Lista incompleta de rutas en Caddy | Generar lista desde smoke E2E existente; añadir test de integración “path producto no cae en file_server” |
| Instalación compose sin carpeta `landing/` | Fallo visible (404 en `/`); script de install descarga artefacto |
| Tráfico no deseado a login público | Rotar seed; monitorizar; futuro cuenta demo limitada |
| Desincronización Pages vs producción | Un solo PR cambia `landing/`; dos deploys (Actions + VPS) — documentar orden: merge → Pages → VPS rsync |

---

*Plan creado 2026-10-25 · Próximo paso: Fase 1–2 en rama `cursor/gratiamesh-com-landing-5786` (o similar) y validación en VPS.*
