# GratiaMesh — Plan UX v2: admin estilo Microsoft Foundry (dark + light)

> Estado: **APROBADO — Fase A COMPLETA · Fase B/C en curso** · Fecha: 2026-08-22
> Alcance: `gratia-frontend/` — nueva UX bajo `/v2/*` con Alpine.js
> Dirección: **Microsoft Foundry / Fluent 2** — admin industrial, de alta señal, denso, con command palette y dark/light.
> Fase A (tokens + shell Foundry) **implementada y desplegada** (PReiden: f2179627, 6fabc684, 97bc8902, 7a63eab7). Fase B (command palette) base hecha; Fase C (patrón de página) validada con Users y Settings.

---

## 0. Objetivo

Construir la base visual/UX del admin v2 imitando el look & feel del portal **Microsoft Foundry** (antes Azure AI Foundry):
- Diseño **dirigido por proyecto** con secciones funcionales.
- **Banner superior** con navegación de sección + **left pane** específico por sección (+ tabs como tercer nivel).
- **Command palette** (Ctrl+K), búsqueda global, toggle dark/light.
- Estética de **superficies grises + acento azul (brand)**, densa y precisa (Fluent 2).

Se ejecuta sobre el shell ya creado `V2Layout.astro` + Alpine (`@astrojs/alpinejs`).

---

## 1. Dirección estética (según skill frontend-design)

| Eje | Decisión |
|---|---|
| Tone | **Industrial/utilitarian premium** (precisión de software de ingeniería, no marketing) |
| Typography | **Segoe UI Variable** (lo que usa MS) con fallback `system-ui`; labels en **uppercase micro** (Fluent lo hace); **mono** (Cascadia / Menlo) para IDs, rutas, JSON, endpoints |
| Color | **Paleta neutra gris** (no white->grey) + **acento azul brand**; dark mode no es invertir hex, es **re-apuntar aliases a otro slot de rampa** (método Fluent) |
| Motion | CSS-first: 150-200ms easings `cubic-bezier(0.33,0,0.67,1)`; estaggers en listas; no animaciones distractivas |
| Densidad | **Componentes compactos** (heights 28-32px), padding 8-12px en cards, tablas con row-height 36px |
| Diferenciador | **Command palette Ctrl+K** + project selector + breadcrumb contextual — la firma Foundry |

> Evitar el "AI slop": no gradients purple-white, no Inter por defecto, sin sombras exageradas — Foundry es un canvas de work, no una landing.

---

## 2. Evidencia recogida — cómo es Foundry real

### 2.1 Landmarks (fuente: docs de accesibilidad de Microsoft Foundry)
1. **Banner superior**: título de la app, **project selector**, **search**, **Ask AI toggle**, main nav (**Home, Discover, Build, Operate, Manage, Docs**), settings, perfil.
2. **Left pane** solo de la sección activa. Home **sin** left pane.
3. **Tabs** como tercer nivel en la página.

### 2.2 Top-level sections del portal (mapeo a nuestras páginas)
| Foundry section | Contenido en Foundry | En nuestro v2 |
|---|---|---|
| **Home** | Overview del proyecto: endpoints, API key, quick actions, "new arrivals" de modelos | `/v2/` → dashboard con entitlements de API + accesos rápidos |
| **Discover** | Model catalog, líderes, compare | *(futura)* catálogo de proveedores/modelos |
| **Build** | Agents, deployments, playgrounds, evals, fine-tuning | Agents (CRUD), LLMs (providers), Playground, Evaluations |
| **Manage** | Quota, AI Gateway, project details | Configuración, usuarios, token-quota |
| **Operate** | Overview fleet, Assets, Compliance, Quota, Admin (jobs) | Jobs/background, compliance, dashboard admin |
| **Docs** | Documentación | Enlace Swagger/OpenAPI |

### 2.3 Command palette (documentado implícito)
- Ctrl+K abre palette: **Ver todos los proyectos**, **crear proyecto**, navegar; combina con búsqueda global. → implementaremos con Alpine `x-data` + teleport/listbox.

---

## 3. Tokens de diseño Fluent 2 (hex verificados, source: fluent2.microsoft.design + research kit)

### 3.1 Rampas de la rama NEUTRAL (grey)
| Slot | Hex | Uso |
|---|---|---|
| grey[98]/[94] | `#fafafa` / `#f0f0f0` | surfaces light hover |
| grey[14] | `#242424` | texto principal light / fondo dark |
| grey[16] | `#292929` | surface card dark |
| grey[20] | `#333333` | raised dark / accent hover |
| grey[8] | `#141414` | fondo dark profundo |
| grey[68] | `#adadad` | texto secundario dark |
| grey[38] | `#616161` | texto secundario light |
| grey[82] | `#d1d1d1` | stroke (border) light |
| grey[32] | `#525252` | stroke (border) dark |

### 3.2 Rampa BRAND (azul oficial `#115ea3` / `#0f6cbd`)
| Slot | Light | Dark | Uso |
|---|---|---|---|
| brand[70] | — | `#115ea3` | fondo primario dark |
| brand[80] | `#0f6cbd` | — | fondo primario light / link |
| brand[100] | `#479ef5` | `#479ef5` | foreground on brand / ring |
| brand[160] | `#082338` | `#0e305a` | hover de brand light (muy oscuro) |

### 3.3 Alias semanticos QA (light → dark; nota el método de re-apuntar)

| Alias | Light | Dark |
|---|---|---|
| `--g2-bg` (canvas) | `#ffffff` | `#141414` (grey[8]) |
| `--g2-surface` (elevada) | `#ffffff` | `#1f1f1f` (grey[12]) |
| `--g2-surface-2` (hover) | `#f5f5f5` (grey96) | `#292929` (grey16) |
| `--g2-border` | `#d1d1d1` | `#3c3c3c` (grey[32]-ish) |
| `--g2-text-1` | `#242424` | `#ffffff` |
| `--g2-text-2` | `#616161` | `#adadad` |
| `--g2-text-disabled` | `#8a8a8a` | `#5c5c5c` |
| `--g2-brand` (bg prim) | `#0f6cbd` | `#115ea3` |
| `--g2-brand-hover` | `#0b58a0` | `#2a7fcd` |
| `--g2-brand-fg` | `#ffffff` | `#ffffff` |
| `--g2-success` | `#107c10` | `#54b054` |
| `--g2-warning` | `#8a5a00` | `#ff8f6b` |
| `--g2-danger` | `#d13438` | `#f1707b` (danger fg en dark) |
| `--g2-info` | `#0078d4` | `#479ef5` |
| `--g2-ring` (focus) | `#0f6cbd` | `#479ef5` |

> **Método**: los dark no son el negativo de los light; son otro slot de rampa (mismo ratio contextual). La elevación dark viene de surface MAS CLARA que el canvas (`surface > bg`, al revés que light). Esto es la firma Fluent.

### 3.4 Radii, stroke, spacing, elevación
| Token | Value |
|---|---|
| `--g2-radius-sm` | `4px` (inputs, chips) |
| `--g2-radius-md` | `6px` (buttons) |
| `--g2-radius-lg` | `8px` (cards, tables) |
| `--g2-radius-xl` | `10px` (dialog) |
| `--g2-stroke-1` | `1px` (borders) |
| `--g2-stroke-2` | `2px` (focus ring, toggles) |
| `--g2-space-1` | `4px` · `--g2-space-2`: `8px` · `--g2-space-3`: `12px` · `--g2-space-4`: `16px` · `--g2-space-5`: `24px` |
| `--g2-shadow-2` | `0 2px 4px rgba(0,0,0,.02)` |
| `--g2-shadow-8` | `0 8px 16px rgba(0,0,0,.06)` (dark multiplicar .14) |

---

## 4. Arquitectura del shell v2 (refactor de `V2Layout.astro`)

**Layout objetivo (altamente Foundry):**

```
┌─────────────────────────────────────────────────────────────────────┐
│ Top banner: [Logo GratiaMesh] [Project ▾] [ search️ ⌘K ] [Ask] [🌙] [⚙ Perfil] │
├──────────────┬──────────────────────────────────────────────────────┤
│  LEFT RAIL   │  MAIN                                                  │
│  (secciones) │  breadcrumb: Home / Project / …               │
│              │  + acciones de la página                              │
│  Home        │  ┌──────────────────────────────────────────┐         │
│  Discover    │  │  Cards / Table / Panel (contenido)        │         │
│  Build       │  │  (x-data Alpine scope de la page)          │         │
│  Manage      │  └──────────────────────────────────────────┘         │
│  Operate     │  [Right pane / inspector opcional]                     │
│  Docs        │                                                       │
├──────────────┴──────────────────────────────────────────────────────┤
│  Status bar: [connected] [version] [usage] - Footer minimal            │
└─────────────────────────────────────────────────────────────────────┘
```

### Componentes (build con Alpine, lista para FCC)
| Componente | Notas |
|---|---|
| `V2Layout.astro` | Refactor: **banner** + left rail + main (slot), sticky top, breadcrumb, theme toggle, cmd-k |
| `CommandPalette.astro` | Ctrl+K — Alpine `x-data="{ open:false, q:'' }"`, listbox filtrado (proyectos+acciones) |
| `ProjectSelector.astro` | Dropdown "current project" (icone home-ish) — placeholder hasta multi-tenant |
| `ThemeToggle.astro` | Alpines `@click` set `data-theme` + localStorage; icono sun/moon |
| `Breadcrumbs.astro` | ruta actual (feature: "/v2/users") |
| `DataTable.astro` (v2) | tabla densa con `x-for`, sort/filter headers, row action kebab |
| `Badge.astro` / `StatusDot` | estados (OK/Warning/Error/Pending) |
| `Cards.astro` (grid de recursos) | portafolio Foundry-style: título, badge, footer quick actions |
| `ModalDialog.astro` (v2) | `<dialog>` + escape + focus trap + backdrop blur, driven by Alpine state |
| `Toast.astro` (v2) | event-driven (reutiliza patrón v1) |

---

## 4. Dark y Light — implementación

- **Fuente de verdad:** `src/lib/gratia-v2-theme.css` (nuevo, NO tocar v1 `gratia-theme.css`).
- **Tema activo:** atributo global `data-theme="dark|light"` en `<html>` (persist en localStorage `gratia-mesh-theme` ya existe).
- En `:root` → definimos `--g2-*` light; `html[data-theme="dark"] { --g2-* }` re-points (no reescrito).
- Bundling: `@tailwindcss/vite` con `@theme inline` para que Tailwind genere utilitarios `g2-bg`/`g2-text` etc. (o usamos CSS var directo en clases).
- Colocar `el prerender` en páginas; los tokens cargan por separado en `V2Layout`.

---

## 5. Mapa de migración de páginas v1 → secciones v2

| v1 page | v2 section | Nivel |
|---|---|---|
| `/login` | `/v2/login` (hecho) | *Auth* |
| `/` dashboard | `/v2/` (Home) | *Home* |
| `/playground` | `/v2/build/playground` | Build |
| `/agents` | `/v2/build/agents` | Build |
| `/llms` | `/v2/build/models` (providers) | Build |
| `/knowledge` | `/v2/build/knowledge` | Build |
| `/datasources` | `/v2/build/datasources` | Build |
| `/data-agents` | `/v2/build/data-agents` | Build |
| `/tools` | `/v2/build/tools` | Build |
| `/metrics` | `/v2/operate` | Operate |
| `/admin/jobs` | `/v2/operate/jobs` | Operate |
| `/users` | `/v2/manage/users` ✅ | Manage |
| `/settings` | `/v2/manage/settings` ✅ | Manage |
| `/docs` | `/v2/docs` | Docs |

Cada una migra su `page.js` vanilla → componente Alpine (patrón establecido en `v2/index.astro` + `v2/login.astro`).

---

## 6. Hoja de ruta de implementación (fases)

**Fase A — Fundación UX ✅ COMPLETA (PRs f2179627 + 7a63eab7):**
1. ✅ `gratia-v2-theme.css` (tokens completos dark/light Fluent 2, hex verificados — grey/brand ramps, radii/spacing/typography).
2. ✅ Refactor `V2Layout` → **shell Foundry**: banner (brand, project selector, search ⌘K con command palette, top sections, theme toggle, perfil), left rail por sección (estructura real), breadcrumb, Ctrl+K palette base.
3. ✅ `login` y `home` usando tokens g2.

**Fase B — Comandos + navegación 🔶 parcialmente**
4. ✅ Command palette con filtro live (Alpine `filteredCommands`) + `@click.outside`/Escape — **sin** search global sobre datos aún.
5. ✅ Project selector stub (un proyecto "GratiaMesh dev", popover funcional).

**Fase C — Patrón de página ✅ validado con Users + Settings**
6. ⏳ **Build/Agents** (pendiente) — pero el patrón CRUD completo quedó demostrado con **Users** (tabla densa, badges, modal create/edit Alpine, delete confirm, API key) y **Settings** (nav lateral + scroll-spy + filas label/control + switches + save sticky con dirty tracking).

**Fase D — Rodar el patrón 🔶 en curso**
7. ✅ **Users** (`/v2/manage/users`), ✅ **Settings** (`/v2/manage/settings`). ⏳ Resto: LLMs, Knowledge, Datasources, Jobs, Agents, Playground.

**Fase E — Home real** ⏳ pendiente (dashboard con KPIs/entitlements otimizado para v2).

---

## 7. Riesgos y decisiones

| Riesgo | Mitigación |
|---|---|
| Bundle Alpine en páginas v1 (add en todos los pages) | Decisión pendiente: restringir a sola `/v2` con `<script>` por página (eliminar `integrations:[alpinejs()]` global) |
| Cambiar tokens `g2-*` tarde rompe v1 | Los tokens v2 se definen en `gratia-v2-theme.css` **sin tocar** `gratia-theme.css` de v1 → cero impacto v1 |
| Command palette + foco/teclado (a11y) | Implementar con listbox ARIA (`role="listbox"`, `aria-selected`), focus trap, Escape para cerrar |
| Dark/light contraste WCAG | verificar contrast ratio de `--g2-*` en ambas themas (mentora: white/grey[84] y grey[14] ratios altos) |
| Perf en tablas grandes | paginación backend + `x-for` con `key`; no `innerHTML` manual |

---

## 8. Estado por componente del shell (Fase A)

1. ✅ **ThemeToggle** (en V2Layout, `data-testid="v2-theme-toggle"`).
2. ✅ **CommandPalette** (en V2Layout, Ctrl+K + filtro — a11y listbox pendiente de pulido).
3. ✅ **Breadcrumbs** (en V2Layout, ruta actual).
4. ✅ **ProjectSelector** (popover con "GratiaMesh dev").

> Nota operativa: el deploy del v2 requiere `make frontend-embed` (rebuild del pod). Solo `frontend-sync` deja el binario servido viejo — incidente verificado 2026-08-22 (`/v2` no disponible hasta reinicio del pod). Ver `gratiamesh-v2-admin-plan.md` §Riesgos.

---

## 9. Evidencia fuente

- Handoff skill `frontend-design`.
- Microsoft Learn: "Navigate the portal", "Landmark structure" (screen-reader) — banner: title+project+search+sup core+settings; sections Home/Discover/Build/Operate/Manage; left pane per-section; tabs level 3.
- TechCommunity (Marcos Krylev) + blogs PKS: Operate = Overview/Assets/Compliance/Quota/Admin; Discover = Overview/Models/Agents/Tools/Solution templates.
- Fluent 2 web alias color tokens (fluent2.microsoft.design/color-tokens): tablas reales light/dark (grey ramp, brand ramp).
- fl`fluent2-react-kit` (GitHub): mapping shadcn→Fluent confirmando hex dark (bg `#242424`, card `#292929`, primary `#115ea3`, border `#525252`).