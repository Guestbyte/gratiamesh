# GratiaMesh v2 — Plan de UI Administrativa

> **Versión**: 1.1  
> **Actualizado**: 2026-08-25  
> **Estado**: **v2 en implementación activa** (coexiste con v1). Shell Alpine.js + tokens CSS `--g2-*` (corporate dense). Framework: Astro 5 static + vanilla/Alpine + Tailwind CSS v4 (sin React en cliente).

---

## 0. Estado de implementación (2026-08-25)

### Información arquitectura v2

| Eje | Decisión |
|-----|----------|
| URL base | `/v2/…` (login `/v2/login`) |
| IA navegación | **Build** · **Discover** · **Operate** · **Manage** (+ overview por área) |
| Interactividad | Alpine.js (`x-data`) en páginas; sin SPA framework |
| Tokens | Prefijo `--g2-*` / clases `g2-*` (design system corporate) |
| Confirmaciones | `window.sofiaConfirm` vía `AppConfirmDialog` / `ConfirmDialog` |
| v1 | Sigue en `/admin/…`, `/agents`, etc. Migración gradual; E2E históricos en v1 |

### Páginas v2 presentes (`gratia-frontend/src/pages/v2/`)

| Área | Rutas |
|------|--------|
| Shell | `index`, `login` |
| Build | `overview`, `agents`, `models`, `tools`, `sandboxes`, `playground`, `data-agents` |
| Discover | `overview`, `knowledge`, `datasources`, `data-retrievers` |
| Operate | `overview`, `jobs`, `metrics`, `dlq` |
| Manage | `overview`, `users`, `settings` |

**Sandboxes v2** (`/v2/build/sandboxes`): CRUD, commands, publish/deploy/stop/restart, test, logs, runtime %, bulk delete, `sofiaConfirm`. Paridad funcional cercana a `/admin/sandboxes`. Lógica Alpine en `public/lib/v2/sandboxes.js`.

**Playground v2**: sesiones agent/model, tools panel, delete conversation, deep-link edit agent/model.

### Tamaño v1 vs v2 (2026-08-25)

| Superficie | LOC aprox. | Notas |
|------------|------------|--------|
| Páginas v2 (`src/pages/v2/**`) | ~10.2k (tras extract) | Antes ~13.5k con Alpine inline en `.astro` |
| Páginas v1 (`src/pages` excl. v2) | ~4.7k | Markup fino |
| Lógica v1 (`public/lib/**/page.js`) | ~12.5k | Imperativo DOM |
| Lógica v2 (`public/lib/v2/*.js`) | ~3.5k (+ resto aún en `.astro`) | Alpine `Alpine.data` |
| E2E v2 | `e2e/v2/*.spec.ts` (~20 ficheros) | Antes monolito `e2e/v2.spec.ts` ~1257 |

**Conclusión:** v2 no es intrínsecamente “más código” que v1+lib; el efecto Alpine es **colocar markup + estado en el mismo `.astro`**, lo que infla la página vista sola. Separar a `public/lib/v2/` (mismo patrón que v1 `page.js`) reduce el `.astro` sin cambiar comportamiento. Alpine añade algo de verbosidad (`x-show`/`x-text`) vs DOM manual, pero el diferencial grande era la **colocation**, no Alpine per se.

### Refactor estructura (2026-08-25)

| Antes | Después |
|-------|---------|
| `e2e/v2.spec.ts` monolito | `e2e/v2/{login,shell,build-*,discover-*,operate-*,manage-*}.spec.ts` + `_helpers.ts` |
| `sandboxes.astro` ~2350 | ~920 + `public/lib/v2/sandboxes.js` |
| `knowledge.astro` ~1980 | ~693 + `public/lib/v2/knowledge.js` |
| `models.astro` ~1218 | ~578 + `public/lib/v2/models.js` |
| `V2Layout.astro` ~967 | ~523 + `public/lib/v2/shell.js` + `src/styles/gratia-v2-shell.css` |

### i18n EN/ES (avance 2026-08-25)

Runtime: `src/lib/i18n-v2.js` + `i18n-en.json` / `i18n-es.json` (**991** claves, parity EN↔ES). Toggle EN/ES en shell (`gm-locale` + reload). Commits previos: `f3aa49f5`, `a09bce3f`, `597a665b` (E2E breadth).

| Capa | Estado |
|------|--------|
| Shell (nav / rail / footer / Failed jobs map) | ✅ |
| Home + overviews Build/Discover/Operate/Manage (KPIs, cards) | ✅ |
| List chrome (títulos, CTAs Nuevo…, KPIs, filtros, bulk delete) | ✅ |
| Sandboxes + Playground (copy + `sofiaConfirm`) | ✅ |
| Formularios create/edit (knowledge S3/Drive/Git/graph, agents, models, tools, datasources, data-retrievers, settings) | ✅ |
| E2E v2 sandboxes/playground + locale toggle + `#app-confirm-*` | ✅ (`e2e/v2.spec.ts`) |
| E2E v2 breadth A/B/D/E/G (home locale, agents alertdialog, tools/knowledge sofiaConfirm, retrievers locale) | ✅ |
| E2E v2 resto (models providers, datasources CRUD, jobs kinds/bulk, DLQ confirm, data-agents, graph tabs, playground attach, settings quotas) | ✅ 2026-08-25 |
| E2E v2 split → `e2e/v2/*.spec.ts` | ✅ |
| Extract Alpine → `public/lib/v2/{sandboxes,knowledge,models,shell}.js` | ✅ |
| `<html lang>` + `document.title` por locale (`meta[name=gm-i18n-title]`) | ✅ |
| Race `load()` sandboxes (generation token) | ✅ |
| **Admin Assistant Widget** (FAB + chat rico con `gratia-assistant`; adjuntos imagen; render Markdown) | ✅ 2026-08-26 · E2E 4 passed · [`docs/ASSISTANT_WIDGET_PLAN.md`](../../docs/ASSISTANT_WIDGET_PLAN.md) |
| Mobile rail polish | ⬜ |

### Pendiente UI v2 (prioridad sugerida)

1. **Retirada gradual v1** — gaps P0/P1 cerrados (knowledge mutations/add/extraction-config, users usage). Login v1 se mantiene por ahora.
2. **UX polish residual** — mobile rail.
3. ~~Users usage detail~~ ✅

### Paridad funcional v1 → v2 (actualizado 2026-08-25)

| Área | Estado |
|------|--------|
| DLQ `sofiaConfirm` + rail Operate → Failed jobs | ✅ |
| Jobs pause/resume kinds | ✅ |
| Data Agents página `/v2/build/data-agents` + rail | ✅ |
| Playground attachments | ✅ |
| Models → Providers (Bifrost) tab | ✅ |
| Knowledge graph tabs + findings/DI | ✅ (nodes/edges CRUD, mutations, graphview, extraction-config) |
| Settings FinOps defaults editables | ✅ |
| Sandboxes invocations panel | ✅ |
| Users usage detail | ✅ |

**Criterio de retirada v1:** P0/P1 de paridad cerrado. Congelar features en v1; deprecar rutas legacy cuando E2E críticos vivan solo en `e2e/v2/`. Login puede seguir en `/login` hasta redirect explícito.

Plan de tokens/corporate histórico: `.omo/plans/ui-corporate-design-system.md` (CSS v1). El shell v2 es la evolución operativa.

---
## 1. Principios de Diseño

| Principio | Aplicación |
|-----------|------------|
| **Densidad corporativa** | Tablas compactas, padding reducido, datos visibles de un vistazo |
| **Squared flat** | Border-radius 2px, sin sombras, sin gradients innecesarios |
| **Two-pane layout** | Sidebar fijo izquierdo (240px) + área de trabajo fluida |
| **Dark default** | `data-theme="dark"` por defecto; toggle en header |
| **Mobile responsive** | Sidebar colapsa a hamburger en <768px; tablas scroll horizontal |
| **API-first** | Todas las páginas cargan datos via `fetch` al `DOMContentLoaded` |
| **No React** | Vanilla JS + Astro components. Cero dependencias JS nuevas. |

---

## 2. Paleta de Colores (Tokens CSS)

```css
:root {
  /* Primarios */
  --gm-ocean:   #0A2E44;  /* sidebar fondo, headings */
  --gm-teal:    #1F90A5;  /* botones primarios, activos */
  --gm-amber:   #F9A825;  /* warnings, badges emphasis */

  /* Interface */
  --gm-fondo:   #F4F7F9;  /* workspace (light) / #0f172a (dark) */
  --gm-border:  #E0E6ED;  /* divisores, bordes */
  --gm-steel:   #475569;  /* texto secundario */
  --gm-ghost:   #F8FAFC;  /* texto sobre oscuro */

  /* Semánticos */
  --gm-success: #10B981;  /* ok, activo, desplegado */
  --gm-error:   #EF4444;  /* fallo, crítico */
  --gm-info:    #3B82F6;  /* en progreso, loading */

  /* Tablas */
  --gm-row-hover: rgba(31, 144, 165, 0.08);  /* teal 8% */
}
```

---

## 3. Estructura de Navegación (Sidebar)

```
┌─────────────────────────────────────────────────────────┐
│  [≡] GratiaMesh                              [🌙] 👤 ▼ │  ← Header móvil
├──────────────┬──────────────────────────────────────────┤
│              │                                          │
│  🏠 Dashboard│  [Breadcrumbs]          [Action Primary]│
│              │                                          │
│  ──CHAT────  │  ┌─────────────────────────────────────┐ │
│  💬 Chat     │  │                                     │ │
│              │  │     ÁREA DE TRABAJO                 │ │
│  ──GESTIÓN── │  │                                     │ │
│  🤖 Agents   │  │     (tabla, form, grid, etc)       │ │
│  📚 Knowledge│  │                                     │ │
│  🗃️ Sources  │  └─────────────────────────────────────┘ │
│              │                                          │
│  ──ADMIN──── │                                          │
│  ⚡ LLMs     │                                          │
│  👥 Users    │                                          │
│  🔧 Settings │                                          │
│  🛡️ DLQ      │                                          │
│              │                                          │
│  ──SYSTEM─── │                                          │
│  📊 Metrics  │                                          │
│  📖 API Docs │                                          │
│              │                                          │
│  [Logout]    │                                          │
│              │                                          │
└──────────────┴──────────────────────────────────────────┘
```

### Jerarquía del Sidebar (10 items)

| # | Icono | Label | Ruta | Rol | Badge |
|---|-------|-------|------|-----|-------|
| 1 | 🏠 | Dashboard | `/` | all | — |
| 2 | 💬 | Chat | `/chat` | all | live dot |
| 3 | — | **Gestión** | — | — | divider |
| 4 | 🤖 | Agents | `/agents` | all | count |
| 5 | 📚 | Knowledge | `/knowledge` | admin | — |
| 6 | 🗃️ | Datasources | `/datasources` | admin | — |
| 7 | — | **Configuración** | — | — | divider |
| 8 | ⚡ | LLM Providers | `/llms` | admin | status |
| 9 | 👥 | Users | `/users` | admin | count |
| 10 | 🔧 | Settings | `/settings` | admin | — |
| 11 | 🛡️ | DLQ | `/admin/dlq` | admin | `failed_jobs` count |
| 12 | — | **Sistema** | — | — | divider |
| 13 | 📊 | Metrics | `/metrics` | admin | — |
| 14 | 📖 | API Docs | `/docs` | all | — |

**Comportamiento**:
- Rol `user`: ve items 1-4 + 14
- Rol `admin`: ve todos
- Badge de count: se actualiza cada 30s via `fetch`
- DLQ badge: rojo si `failed_jobs > 0`
- Sección colapsable: cada divider puede colapsar/expandir (estado en `localStorage`)

---

## 4. Mapa de Páginas (14 páginas)

### 4.1 Dashboard (`/`)
**Layout**: Sidebar + KPI grid + tabla de estado

**Secciones**:
1. **KPI Cards** (4 cols × 2 rows):
   - Users | Agents | LLMs | Knowledge | Datasources | Sessions | Messages | Failed Jobs
   - Cada card: icono + número grande + delta vs ayer (si aplica)
   - Color: teal para activos, amber para warnings, crimson para errors

2. **System Health Strip**:
   - PostgreSQL ● | Bifrost ● | Tika ● | River Queue ●
   - Verde=ok, Rojo=down, Azul=pulsing=checking
   - Auto-check cada 10s via `/health`, `/api/v1/ready`, Tika `/version`

3. **Recent Activity** (tabla últimos 10 eventos):
   - Timestamp | User | Action | Entity | Status
   - Acción: login, create_agent, upload_knowledge, run_agent
   - Status badge: success / error / info

**APIs**: `GET /api/v1/dashboard/stats`, `GET /health`, `GET /api/v1/ready`

---

### 4.2 Chat (`/chat`) ⭐ NUEVO
**Layout**: Sidebar + split-pane (lista sesiones | área chat)

**Left Pane (280px) — Lista de Sesiones**:
- Search input filtra por título/agente
- Lista de sesiones: avatar agente + título + último mensaje preview + timestamp
- Cada item clickeable → carga sesión en right pane
- Botón "Nueva sesión" → modal selector de agente

**Right Pane — Área de Conversación**:
- **Header**: nombre agente + badge status + botón "📎 Attach knowledge"
- **Messages area**: scrollable, burbujas estilo chat:
  - User: alineado derecha, fondo teal 20%, texto blanco
  - Assistant: alineado izquierda, fondo borde-gray, texto steel
  - System: centrado, italics, texto steel 60%
  - Tool call: bloque especial con badge "🔧 tool" + nombre + args colapsable
- **Input area**: textarea auto-expandible + botón enviar + botón "📎"
- **Streaming SSE**: cuando `stream=true`, chunks aparecen progresivamente con cursor pulsante `▌`

**Modales**:
- **New Session**: dropdown de agentes habilitados + input título opcional
- **Attach Knowledge**: checkboxes de knowledge items disponibles

**APIs**: 
- `GET /api/v1/agents` (listar habilitados)
- `POST /api/v1/chat/sessions` (crear)
- `GET /api/v1/chat/sessions` (listar)
- `GET /api/v1/chat/sessions/{id}/messages` (historial)
- `POST /api/v1/chat/sessions/{id}/messages` (enviar mensaje)
- `POST /api/v1/agents/{id}/run` (ejecutar agente)

---

### 4.3 Agents (`/agents`) — EXISTE, MEJORAR
**Layout**: Sidebar + toolbar + tabla + modal create/edit

**Toolbar**:
- Search por nombre/indicator
- Filtro: Todos | Activos | Inactivos | Con knowledge
- Botón "Nuevo Agente" (primary)

**Tabla** (DataTable style, dense, monospace 12px):
| Indicator | Name | Type | LLM | Knowledge | Status | Actions |
|-----------|------|------|-----|-----------|--------|---------|
| `support` | Soporte | chat | gpt-4 | 3 items | ✅ | [Run] [Edit] [Delete] |
| `rag-bot` | RAG Bot | rag | claude | 12 items | ✅ | [Run] [Edit] [Delete] |

- Status: toggle switch inline (PATCH `/agents/{id}/enabled`)
- Actions: iconos (▶️ run, ✏️ edit, 🗑️ delete)
- Hover row: fondo teal 8%

**Modal Create/Edit**:
- Tabs: General | Knowledge | Tools | Advanced
- **General**: indicator, name, type (dropdown), LLM provider (dropdown), system prompt (textarea), enabled toggle
- **Knowledge**: dual-list (disponibles vs asignados), drag-and-drop o checkboxes
- **Tools**: checkboxes de tools disponibles (search_knowledge, call_agent_X, etc.)
- **Advanced**: chat_memory_limit (slider 5-100), max_tokens, temperature

**APIs**: `GET/POST/PUT/DELETE /api/v1/agents`, `GET /v1/models`, `GET /api/v1/knowledge`

---

### 4.4 Knowledge (`/knowledge`) ⭐ NUEVO
**Layout**: Sidebar + toolbar + grid cards + modal upload/detail

**Toolbar**:
- Search por nombre
- Filtro: Todos | Listo | Extracting | Error | Sin indexar
- Botón "Subir Documento" (primary)

**Grid Cards** (3 cols desktop, 1 col mobile):
```
┌─────────────────────────┐
│ [📄] Contrato.pdf       │
│ 1.2 MB · 12 chunks      │
│ badge: ready            │
│ [Reindexar] [Eliminar]  │
└─────────────────────────┘
```

- Icono según content_type: 📄 PDF, 📃 DOCX, 📝 TXT, 🌐 HTML
- Badge status: `ready` (verde), `extracting` (azul pulsante), `error` (rojo), `pending` (gris)
- Hover: sombra sutil, botones aparecen

**Modal Upload**:
- Dropzone (drag & drop area punteada)
- O input file tradicional
- Campos: nombre (auto desde filename), descripción opcional
- Preview de extracción tras subir (progreso bar)
- Post-upload: muestra chunks generados y embeddings status

**Modal Detail** (click en card):
- Tabs: Info | Texto | Chunks | Settings
- **Info**: metadata (size, type, created, updated, status)
- **Texto**: extracted_text con scroll, botón "Copiar"
- **Chunks**: tabla de chunks (ord, char_count, preview), paginada
- **Settings**: botón "Reindexar" (POST `/knowledge/{id}/reindex`), botón "Eliminar"

**APIs**: `GET/POST/PUT/DELETE /api/v1/knowledge`, `POST /api/v1/knowledge/upload`, `POST /api/v1/knowledge/{id}/reindex`

---

### 4.5 Datasources (`/datasources`) ⭐ NUEVO
**Layout**: Sidebar + toolbar + tabla + modal create/probe

**Tabla**:
| Name | Type | Config | Status | Last Probe | Actions |
|------|------|--------|--------|------------|---------|
| Prod DB | PostgreSQL | host:5432/db | ✅ | 2h ago | [Probe] [Edit] [Delete] |
| Analytics | MySQL | host:3306/db | ⚠️ | 1d ago | [Probe] [Edit] [Delete] |

**Modal Create**:
- Type selector: PostgreSQL | MySQL
- Fields dinámicos según tipo: host, port, database, username, password, ssl_mode
- Botón "Test Connection" (probe) antes de guardar
- Resultado probe: badge verde/rojo con mensaje de error detallado

**APIs**: `GET/POST/PUT/DELETE /api/v1/datasources`, `POST /api/v1/datasources/{id}/probe`

---

### 4.6 LLM Providers (`/llms`) ⭐ NUEVO
**Layout**: Sidebar + toolbar + tabla + modal config

**Tabla**:
| Provider | Kind | Models | Status | Last Sync | Actions |
|----------|------|--------|--------|-----------|---------|
| openai | openai | 5 models | ✅ | 5m ago | [Sync] [Config] [Delete] |
| azure | azure | 2 models | ✅ | 1h ago | [Sync] [Config] [Delete] |

- Botón "Reconciliar" (acción global): fuerza sync con Bifrost
- Badge "Synced" / "Pending" según `last_synced_at`

**Modal Config**:
- Read-only info de Bifrost + campos editables de GratiaMesh
- Alias, modelos habilitados, weight
- No muestra API keys (van directo a Bifrost)

**APIs**: `GET /v1/providers`, `GET /v1/models`, LLM gateway reconcile

---

### 4.7 Users (`/users`) ⭐ NUEVO
**Layout**: Sidebar + toolbar + tabla + modal create/edit

**Tabla**:
| Email | Name | Role | Enabled | Created | Actions |
|-------|------|------|---------|---------|---------|
| admin@... | Admin | admin | ✅ | 2026-01-... | [Edit] [Delete] |
| user@... | User | user | ✅ | 2026-05-... | [Edit] [Delete] |

- Role: badge azul (admin) vs gris (user)
- Enabled: toggle inline
- No muestra password hash (obvio)

**Modal Create**:
- Email, Name, Password, Role (radio: admin/user), Enabled toggle

**APIs**: `GET/POST/PUT/DELETE /api/v1/users`

---

### 4.8 Settings (`/settings`) — EXISTE, MEJORAR
**Layout**: Sidebar + tabs

**Tabs**:
1. **General**: application name, version display, theme toggle
2. **LLM Defaults**: default provider, default model, max_concurrent_upstream (slider)
3. **Knowledge**: default chunk size, overlap, embedding model selector
4. **Security**: password policy, session timeout, rate limit settings
5. **Branding**: logo upload, primary color picker
6. **System**: log level (INFO/DEBUG), audit retention days, prune now button

**APIs**: `GET/PATCH /api/v1/app-settings`

---

### 4.9 DLQ Admin (`/admin/dlq`) ⭐ NUEVO
**Layout**: Sidebar + filters + tabla + detail panel

**Filters**:
- Kind selector: IngestKnowledgeJob | AgentRunJob | ReconcileBifrostJob | All
- Date range picker
- Status: failed | retried | all

**Tabla**:
| ID | Kind | Args | Attempts | Error | Error Kind | Created | Actions |
|----|------|------|----------|-------|------------|---------|---------|
| uuid | Ingest... | {knowledge_id} | 3/3 | tika timeout | transient_timeout | 2h ago | [Retry] [Delete] |

- Error kind badge: `transient_*` (azul), `permanent_*` (rojo), `unknown` (gris)
- Retry: POST `/api/v1/admin/dlq/{id}/retry` → badge cambia a "Retried"
- Detail panel (slide-in derecha): muestra stack trace completo, args JSON formateado

**APIs**: `GET /api/v1/admin/dlq`, `GET/POST/DELETE /api/v1/admin/dlq/{id}`

---

### 4.10 Metrics (`/metrics`) ⭐ NUEVO (embed external)
**Layout**: Sidebar + iframe o fetch & render

- Fetches `/metrics` (Prometheus text format)
- Parsea y renderiza cards: uptime, memory, goroutines, request rate
- Opcional: gráfica de request rate (sparkline SVG, sin librerías)

---

### 4.11 API Docs (`/docs`)
**Layout**: Sidebar + iframe swagger-ui
- Ya existe en backend (`/docs` sirve swagger-ui desde `embed.FS`)
- Solo link en sidebar

---

## 5. Componentes Compartidos (Astro)

### 5.1 `BaseLayout.astro`
```
Props: title, activeNav
- HTML5 boilerplate con data-theme="dark"
- Carga gratia-theme.css
- Incluye sidebar (con active item resaltado)
- Incluye header móvil (hamburger)
- Slot para main content
- Script: auth check + theme toggle logic
```

### 5.2 `DataTable.astro`
```
Props: columns[], rows[], actions[]
- Tabla HTML semántica (<table>)
- Hover rows con bg teal 8%
- Sortable headers (click toggles asc/desc)
- Pagination: prev/next + page size selector
- Empty state: icono + mensaje centrado
```

### 5.3 `Modal.astro`
```
Props: id, title, size (sm/md/lg), onClose
- Overlay fixed inset-0 bg-black/50
- Card centrada con max-w
- Botón X en header
- Escape key cierra
- Click en overlay cierra
- Slot para body + footer
```

### 5.4 `ConfirmDialog.astro`
```
Props: message, danger (bool), onConfirm, onCancel
- Usa Modal base
- Botón Cancelar (ghost) + Confirmar (primary o danger)
- Expuesto como window.sofiaConfirm() global
```

### 5.5 `StatusBadge.astro`
```
Props: status (ready|error|extracting|pending|active|inactive)
- Mapea a clases CSS: badge-success, badge-error, badge-info, badge-warning
- Opcional: pulsing dot para estados in-progress
```

### 5.6 `Toast.astro`
```
Props: message, type (success|error|info), duration
- Fixed top-right stack
- Auto-dismiss con barra de progreso
- Máximo 5 toasts simultáneos
```

### 5.7 `LoadingSpinner.astro`
```
- SVG spinner teal, 24px
- Overlay opcional para bloquear UI durante carga
```

---

## 6. Flujos de Usuario Principales

### Flujo 1: Primer Login → Dashboard
```
1. Usuario accede a `/` → redirect a `/login`
2. Login exitoso → cookie seteada → redirect `/`
3. Dashboard carga KPIs en paralelo:
   - /api/v1/dashboard/stats
   - /health
   - /api/v1/auth/me (para mostrar nombre en header)
```

### Flujo 2: Crear Agente → Chat
```
1. Navega a `/agents` → lista cargada
2. Click "Nuevo Agente" → modal abierto
3. Rellena form + submit → POST /api/v1/agents
4. Modal cierra, tabla refresca, toast "Agente creado"
5. Click ▶️ Run → abre `/chat` con nuevo agente seleccionado
6. Envía mensaje → POST /api/v1/agents/{id}/run
7. Respuesta aparece en burbuja assistant
```

### Flujo 3: Subir Knowledge → Reindexar
```
1. Navega a `/knowledge` → grid cargado
2. Click "Subir Documento" → modal upload
3. Drag & drop PDF → submit → POST /api/v1/knowledge/upload
4. Progreso bar en modal (polling cada 2s status)
5. Status cambia a "ready" → modal cierra → grid refresca
6. Click en card → detail modal → tab "Chunks"
7. Verifica chunks generados
```

### Flujo 4: Admin DLQ → Retry
```
1. Admin ve badge rojo en "DLQ" sidebar (failed_jobs > 0)
2. Navega a `/admin/dlq` → tabla filtrada por default
3. Revisa error detail → slide-in panel
4. Click "Reintentar" → POST retry → row se marca "Retried"
5. Toast confirmación, badge sidebar decrementa
```

---

## 7. Especificaciones Responsive

| Breakpoint | Sidebar | Layout | Tablas |
|------------|---------|--------|--------|
| Desktop ≥1024px | Fijo 240px visible | 2-pane | Full grid |
| Tablet 768-1023px | Colapsa a icon-only 64px | Single | Horizontal scroll |
| Mobile <768px | Hidden, hamburger toggle | Single | Cards stack |

**Mobile adaptations**:
- Chat: sesiones en drawer bottom-sheet
- Agents: cards en vez de tabla
- Knowledge: lista vertical en vez de grid
- Modales: full-screen con botón cerrar fijo top

---

## 8. Plan de Implementación (Fases)

### Fase 1: Foundation (1 semana)
- [ ] `BaseLayout.astro` con sidebar completo (14 items)
- [ ] `Modal.astro`, `ConfirmDialog.astro`, `Toast.astro`
- [ ] `StatusBadge.astro`, `LoadingSpinner.astro`
- [ ] Refactor existing pages: `/`, `/agents`, `/settings` → usar BaseLayout

### Fase 2: Core CRUD Pages (1 semana)
- [ ] `/knowledge` — grid + upload modal + detail modal
- [ ] `/datasources` — tabla + create modal + probe
- [ ] `/users` — tabla + create/edit modal

### Fase 3: Chat Interface (1 semana)
- [ ] `/chat` — split-pane, session list, message area
- [ ] SSE streaming integration (EventSource)
- [ ] New session modal (agent selector)
- [ ] Attach knowledge (checkboxes en chat)

### Fase 4: Admin & System (3 días)
- [ ] `/llms` — providers tabla + reconcile
- [ ] `/admin/dlq` — filters + retry + detail panel
- [ ] `/metrics` — prometheus parse + cards

### Fase 5: Polish & Responsive (3 días)
- [ ] Mobile sidebar collapse
- [ ] Responsive tablas → cards
- [ ] Empty states y loading skeletons
- [ ] Keyboard shortcuts (Ctrl+K global search, Esc cerrar modal)
- [ ] Dark/light theme toggle persistente

**Total estimado**: ~3 semanas (1 dev frontend full-time)

---

## 9. API Endpoints → Pages Matrix

| Endpoint | Page | Component |
|----------|------|-----------|
| `GET /api/v1/dashboard/stats` | `/` | KPI cards |
| `GET /health` | `/` | Health strip |
| `GET /api/v1/agents` | `/agents` | DataTable |
| `POST /api/v1/agents` | `/agents` | Modal create |
| `POST /api/v1/agents/{id}/run` | `/chat` | Message send |
| `GET /api/v1/chat/sessions` | `/chat` | Session list |
| `GET /api/v1/chat/sessions/{id}/messages` | `/chat` | Messages area |
| `GET /api/v1/knowledge` | `/knowledge` | Grid cards |
| `POST /api/v1/knowledge/upload` | `/knowledge` | Upload modal |
| `GET /api/v1/datasources` | `/datasources` | DataTable |
| `GET /api/v1/users` | `/users` | DataTable |
| `GET /v1/providers` | `/llms` | DataTable |
| `GET /api/v1/admin/dlq` | `/admin/dlq` | DataTable |
| `GET /metrics` | `/metrics` | Cards |

---

## 10. Notas de Implementación

### Astro Patterns
- **Cada página es un `.astro` file** que prerenderea HTML estático
- **El HTML incluye `<script>` inline** con vanilla JS que hace `fetch` al cargar
- **Zero hydration**: no hay islands de React/Svelte/Vue
- **Estado UI en `localStorage`**: theme, sidebar collapsed sections, last visited page
- **CSS**: todas las clases son utility-first o component classes de `gratia-theme.css`

### JS Patterns
```javascript
// Cada página sigue este patrón:
document.addEventListener('DOMContentLoaded', () => {
  checkAuth();           // Redirect a /login si 401
  loadData();            // Fetch + render
  setupEventListeners(); // Forms, clicks, modales
});

// API helper global
window.api = {
  get: (path) => fetch(path, { credentials: 'include' }),
  post: (path, body) => fetch(path, { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify(body), credentials: 'include' }),
  // ... etc
};

// Confirm global
window.sofiaConfirm = ({ message, danger }) => {
  return new Promise((resolve) => {
    // Render ConfirmDialog y resolver true/false
  });
};
```

### Seguridad UI
- **Sanitización**: `textContent` en vez de `innerHTML` para datos de API
- **XSS prevention**: no renderizar HTML desde user input
- **Auth guards**: script de redirección en `<head>` de cada página protegida
- **Logout**: botón sidebar → `POST /api/v1/auth/logout` → redirect `/login`

---

## 11. Archivos a Crear

```
gratia-frontend/src/
├── layouts/
│   └── BaseLayout.astro          ← NUEVO (sidebar + header)
├── components/
│   ├── ui/
│   │   ├── DataTable.astro        ← NUEVO
│   │   ├── Modal.astro            ← NUEVO
│   │   ├── ConfirmDialog.astro    ← NUEVO
│   │   ├── StatusBadge.astro      ← NUEVO
│   │   ├── Toast.astro            ← NUEVO
│   │   └── LoadingSpinner.astro   ← NUEVO
│   └── shared/
│       └── Sidebar.astro          ← NUEVO (extract de layout)
├── pages/
│   ├── index.astro                ← REFACTOR (usar BaseLayout)
│   ├── login.astro                ← OK (standalone)
│   ├── chat.astro                 ← NUEVO ⭐
│   ├── agents.astro               ← REFACTOR (tabla, modal, run button)
│   ├── knowledge.astro            ← NUEVO ⭐
│   ├── datasources.astro          ← NUEVO ⭐
│   ├── llms.astro                 ← NUEVO ⭐
│   ├── users.astro                ← NUEVO ⭐
│   ├── settings.astro             ← REFACTOR (tabs)
│   ├── admin/
│   │   └── dlq.astro              ← NUEVO ⭐
│   └── metrics.astro              ← NUEVO
└── lib/
    └── gratia-theme.css           ← YA EXISTE (extend si necesario)
```

---

## 12. Métricas de Éxito

| Métrica | Target |
|---------|--------|
| Lighthouse Performance | ≥ 90 (static HTML, no JS framework) |
| First Contentful Paint | < 1.0s |
| Time to Interactive | < 2.0s |
| Bundle JS total | < 50KB (vanilla JS inlined) |
| CSS total | < 30KB (gratia-theme.css minificado) |
| Páginas funcionales | 14/14 |
| API coverage UI | 100% de endpoints implementados en backend |
| Responsive | Funcional en 320px - 1920px |

---

## Anexos

### A. Wireframe rápido del Chat (ASCII)

```
┌─────────────────────────────────────────────────────────────────┐
│ [≡] Chat · GratiaMesh                              [🌙] 👤 ▼  │
├──────────┬────────────────────────────────────────────────────┤
│ 🔍       │ 🤖 Agente: Soporte RAG              [📎] [⚙️]     │
│          ├────────────────────────────────────────────────────┤
│ ➕ New   │                                                   │
│          │  ┌────────────────────────┐                       │
│ Sesión 1 │  │ Hola, ¿qué necesitas?  │  ← User (derecha)   │
│ 2m ago   │  └────────────────────────┘    bg-teal/20         │
│          │                                                   │
│ ──────── │  ┌──────────────────────────────┐               │
│          │  │ Puedo ayudarte con...        │  ← Assistant │
│ Sesión 2 │  │ Según el documento XYZ...    │    bg-border  │
│ 1h ago   │  └──────────────────────────────┘               │
│          │                                                   │
│ Sesión 3 │  ┌──────────────────┐                           │
│ 2h ago   │  │ 🔧 search_knowledge│  ← Tool call              │
│          │  │ query: "precios"   │    badge info             │
│          │  └──────────────────┘                           │
│          │                                                   │
│          ├────────────────────────────────────────────────────┤
│          │ [📎]  Escribe tu mensaje...           [➤ Send]  │
│          └────────────────────────────────────────────────────┘
└──────────┴────────────────────────────────────────────────────┘
```

### B. Endpoints SSE para Chat Streaming

```
POST /api/v1/agents/{id}/run?stream=true
→ EventSource response:
  data: {"chunk": "Hola"}
  data: {"chunk": ", puedo"}
  data: {"chunk": " ayudarte."}
  data: {"done": true, "tool_calls": [...]}
```

### C. CSS Clases Reutilizables (referencia)

```css
/* Layout */
.sidebar { width: 240px; background: var(--gm-ocean); }
.main { flex: 1; padding: 2rem; background: var(--gm-fondo); }

/* Cards */
.card { border: 1px solid var(--gm-border); border-radius: 2px; }
.card-body { padding: 1rem; }

/* Badges */
.badge-success { background: var(--gm-success); color: white; }
.badge-error   { background: var(--gm-error);   color: white; }
.badge-info    { background: var(--gm-info);    color: white; }
.badge-warning { background: var(--gm-amber);   color: black; }

/* Buttons */
.btn-primary { background: var(--gm-teal); color: white; border-radius: 2px; }
.btn-ghost   { background: transparent; border: 1px solid var(--gm-border); }
.btn-danger  { background: var(--gm-error); color: white; }

/* Forms */
.input-field { border: 1px solid var(--gm-border); border-radius: 2px; padding: 0.5rem; }
.input-field:focus { outline: 2px solid var(--gm-teal); }

/* Tables */
.table-row-hover:hover { background: var(--gm-row-hover); }
```
