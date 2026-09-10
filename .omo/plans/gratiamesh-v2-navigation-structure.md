# GratiaMesh — Estructura de navegación v2 (sections + left rail)

> Estado: **APROBADO** · Fecha: 2026-08-23
> Alcance: `gratia-frontend/` — shell Foundry `V2Layout.astro` (sections + rail) + command palette
> Base: `gratiamesh-v2-foundry-ux-plan.md` · `docs/menu-restructure-plan.md` (criterio operativo/config) · `Sidebar.astro` (páginas reales v1)
> Decisión clave: **RBAC aún no definido → solo vista de admin** (toda la navegación visible para el rol administrador; sin gates por rol por ahora).

---

## 0. Resumen ejecutivo

Se fija la **estructura definitiva de navegación** del admin v2 (shell Foundry: top banner con *sections* + *left rail* por sección). Los criterios heredados de planes anteriores:

- **Separar operativo de configuración** (`docs/menu-restructure-plan.md`): lo que se usa a diario como herramienta (datos, operación) vs lo que se configura puntualmente (LLM providers, settings).
- **La sección `Discover` = explotación de datos**: donde se ingesta, se controla la fuente de información y se explora el conocimiento de GratiaMesh. Engulle Knowledge / Datasources / Data Retrievers (no hay menú "Data" separado).
- **`Models` vive en `Build`** (construcción), no en Discover.
- **`LLM Providers` vive en `Manage`** (configuración), no en Build ni Discover.
- **`Sandboxes` vive en `Build`** (junto a Tools; es tooling de ejecución MCP).
- **RBAC**: sin definir → **solo vista de admin**. Cuando exista RBAC, se repartirán los ítems por rol en una pasada posterior.

---

## 1. Estructura final (sections + rail)

| Section (top banner) | Left rail (submenús) | Páginas | Estado |
|---|---|---|---|
| **Home** | *(sin rail — firma Foundry)* | `/v2/` | ✅ |
| **Discover** | Overview · Knowledge · Datasources · Data Retrievers | explotación de datos | ⏳ |
| **Build** | Models · Agents · Data Agents · Tools · Sandboxes · Playground | construcción + ejecución | ⏳ |
| **Operate** | Overview · Jobs · DLQ · Metrics | operación del sistema | ⏳ |
| **Manage** | Users · LLM Providers · Settings | administración + configuración | 🔶 Users ✅ · Settings ✅ · LLM Providers ⏳ |
| **Docs** | *(externo, enlace)* | `/docs` | ✅ |

> **Orden dentro de cada rail** (importancia operativa, no alfabético): primero lo que se usa más.
> **No existe menú "Data"** como sección top: sus páginas viven bajo `Discover`.

---

## 2. Detalle de cada sección (propósito y submenús)

### 2.1 Home
- **Propósito**: aterrizaje del admin — KPIs, estado del sistema, accesos rápidos. Sin left rail (Foundry).
- **Página**: `/v2/` (dashboard v2).

### 2.2 Discover — *explotación de datos*
- **Propósito**: *"Discovery es la parte donde explotamos los datos, ingestamos y controlamos la fuente de información"* (decisión usuario). Aquí el admin ve qué hay en el corpus de GratiaMesh, cómo entra, y de dónde viene.
- **Submenús (rail)**:
  - **Overview** — resumen del corpus: colecciones, documentos, embeddings, estado de ingestion. *(hub de Discover)*
  - **Knowledge** — repositorio documental: upload/extract/embed/reindex/search (RAG). Página v1: `/knowledge`.
  - **Datasources** — conexiones externas (Postgres, etc.): CRUD + probe. Página v1: `/datasources`.
  - **Data Retrievers** — retrievers híbridos (vector + full-text + RRF). Página v1: `/data-retrievers`.

### 2.3 Build — *construcción + ejecución*
- **Propósito**: crear y probar los componentes que se despliegan: modelos, agentes, herramientas, sandboxes, playground.
- **Submenús (rail)**:
  - **Models** — catálogo de modelos / proveedores vía Bifrost (visión). La **gestión/config** de proveedores vive en Manage → LLM Providers. *(mueve `Models` de Discover a Build; Discover queda solo datos)*
  - **Agents** — agents CRUD, system prompt, knowledge/tools binding, run. Página v1: `/agents`.
  - **Data Agents** — agentes orientados a datos. Página v1: `/data-agents`.
  - **Tools** — herramientas custom + MCP. Página v1: `/tools`.
  - **Sandboxes** — sandboxes de ejecución (MCP runner, Murcia Fase 3). Página v1: `/admin/sandboxes`. *(nuevo en Build)*
  - **Playground** — chat/probador contra agents/responses. Página v1: `/playground`.

### 2.4 Operate — *operación del sistema*
- **Propósito**: herramientas que el admin revisa de forma continuada (el "System" del plan v1).
- **Submenús (rail)**:
  - **Overview** — resumen de estado de health + jobs + recursos. *(hub de Operate)*
  - **Jobs** — background jobs (cola + estado). Página v1: `/admin/jobs`.
  - **DLQ** — dead-letter queue: fallos, reintentos, purga. Página v1: `/admin/dlq` (v1: dentro de jobs/api).
  - **Metrics** — métricas Prometheus/OTel. Página v1: `/metrics`.

### 2.5 Manage — *administración + configuración*
- **Propósito**: gestión de identidades y **configuración set-and-forget** (criterio plan v1: config infrecuente).
- **Submenús (rail)**:
  - **Users** — cuentas, roles, API keys. Página v1: `/users`. ✅ (v2 ya implementada)
  - **LLM Providers** — proveedores/config de LLM (Bifrost): almas, modelos habilitados, weight. Página v1: `/llms`. *(mueve LLM Providers de Build a Manage: es config, no build)*
  - **Settings** — app settings (branding, rate limit, concurrency, extraction, chunking, quotas). Página v1: `/settings`. ✅ (v2 ya implementada)

### 2.6 Docs
- **Propósito**: documentación de la API (Swagger/OpenAPI). Externo, `_blank`.
- **Enlace**: `/docs`.

---

## 3. Mapa v1 → v2 (completo)

| Página v1 | Sección v2 | Rail v2 |
|---|---|---|
| `/` dashboard | Home | — |
| `/knowledge` | Discover | Knowledge |
| `/datasources` | Discover | Datasources |
| `/data-retrievers` | Discover | Data Retrievers |
| `/agents` | Build | Agents |
| `/data-agents` | Build | Data Agents |
| `/tools` | Build | Tools |
| `/admin/sandboxes` | Build | Sandboxes |
| `/playground` | Build | Playground |
| `/llms` | Manage | LLM Providers |
| `/users` | Manage | Users |
| `/settings` | Manage | Settings |
| `/admin/jobs` | Operate | Jobs |
| `/metrics` | Operate | Metrics |
| `/admin/dlq` | Operate | DLQ |
| `/docs` | Docs | — (externo) |

*Diff frente al rail actual de `V2Layout.astro`*: `Models` desaparece de Discover; `LLM Providers` y `Knowledge/Datasources/Data Retrievers` cambian de sección (Build → Discover/Manage); `Sandboxes` se añade a Build.

---

## 4. Implementación en código

### 4.1 `V2Layout.astro` — estructura de datos
Refactor de `sections` + `railItems` a la estructura §1. Cada rail se define como:

```ts
const railItems: Record<string, RailItem[]> = {
  Discover: [
    { id: 'Overview', label: 'Overview', href: '/v2/discover/overview', available: false },
    { id: 'Knowledge', label: 'Knowledge', href: '/v2/discover/knowledge', available: false },
    { id: 'Datasources', label: 'Datasources', href: '/v2/discover/datasources', available: false },
    { id: 'DataRetrievers', label: 'Data Retrievers', href: '/v2/discover/data-retrievers', available: false },
  ],
  Build: [
    { id: 'Models', label: 'Models', href: '/v2/build/models', available: false },
    { id: 'Agents', label: 'Agents', href: '/v2/build/agents', available: false },
    { id: 'DataAgents', label: 'Data Agents', href: '/v2/build/data-agents', available: false },
    { id: 'Tools', label: 'Tools', href: '/v2/build/tools', available: false },
    { id: 'Sandboxes', label: 'Sandboxes', href: '/v2/build/sandboxes', available: false },
    { id: 'Playground', label: 'Playground', href: '/v2/build/playground', available: false },
  ],
  Operate: [
    { id: 'Overview', label: 'Overview', href: '/v2/operate/overview', available: false },
    { id: 'Jobs', label: 'Jobs', href: '/v2/operate/jobs', available: false },
    { id: 'DLQ', label: 'Failed jobs', href: '/v2/operate/dlq', available: false },
    { id: 'Metrics', label: 'Metrics', href: '/v2/operate/metrics', available: false },
  ],
  Manage: [
    { id: 'Users', label: 'Users', href: '/v2/manage/users', available: true },
    { id: 'LLMs', label: 'LLM Providers', href: '/v2/manage/llms', available: false },
    { id: 'Settings', label: 'Settings', href: '/v2/manage/settings', available: true },
  ],
};
```

Rutas v2 resultantes (flat, siguiendo el patrón de Users/Settings):

```
/v2/
/v2/discover/{overview,knowledge,datasources,data-retrievers}
/v2/build/{models,agents,data-agents,tools,sandboxes,playground}
/v2/operate/{overview,jobs,dlq,metrics}
/v2/manage/{users,llms,settings}
```

### 4.2 Command palette
Sincronizar las entries de `g2Shell().commands` con las rutas finales (§1). Sustituir los actuales `/v2/build/agents`, `/v2/build/models`, etc. por las nuevas, añadiendo `Models`, `Sandboxes`, `Knowledge`, `DLQ`.

### 4.3 Orden de migración (roadmap §5)
1. **Home** ✅ (fase E pendiente: dashboard real).
2. **Manage**: Users ✅ / Settings ✅ → **LLM Providers** (próximo).
3. **Discover**: Overview (hub) → Knowledge → Datasources → Data Retrievers.
4. **Build**: Models → Agents → Tools → Sandboxes → Data Agents → Playground.
5. **Operate**: Overview → Jobs → DLQ → Metrics.

---

## 5. Matriz priorización (completar al ejecutar)

| Ítem | Complejidad | LOC netas (aprox) | Riesgo | Superficie | Verificación |
|---|---|---|---|---|---|
| Refactor rail V2Layout + command palette | `S` | ~50 (config) | `bajo` | `V2Layout.astro` | build + E2E navegación |
| Manage → LLM Providers | `M` | −400…−600 (page.js) | `medio` | `llms.astro`, page.js → Alpine | E2E llms + manual |
| Discover → Knowledge | `XL` | −800…−1500 | `alto` (4.194 LOC + Cytoscape) | `knowledge.astro`, lib/knowledge | E2E knowledge |
| Discover → Datasources | `M` | −300…−500 | `medio` | `datasources.astro` | E2E datasources |
| Discover → Data Retrievers | `S-M` | −100…−250 | `bajo` | `data-retrievers.astro` | E2E + manual |
| Build → Models | `L` | −400…−600 | `medio` | `llms` modelo catálogo | E2E responses |
| Build → Agents | `M-L` | −500…−800 | `alto` (run/chat) | `agents.astro`, `playground` | E2E agents |
| Build → Tools/Sandboxes | `M` | −250…−450 | `medio` | `tools.astro`, `admin/sandboxes.astro` | E2E tools + sandboxes |
| Operate → Jobs/DLQ/Metrics | `M` | −250…−400 | `bajo-medio` | `admin/jobs.astro`, `metrics.astro` | E2E admin-jobs |

---

## 6. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| RBAC futuro cambie la visibilidad | Estructura data-driven (`railItems`) + flags `available` → añadir `roles[]` sin romper. Solo vista admin ahora. |
| Renaming de rutas rompa E2E v1 | Mantener páginas v1 intactas (`/llms`, `/knowledge`…); v2 = rutas nuevas. E2E v1 sigue apuntando a v1. |
| Command palette apunte a 404 | Añadir test E2E: cada entry de la palette navega a página existente (o `soon`). |
| Rotura por reasignación de sección (Knowledge/LLMs) | Es solo metadata de nav; contenido se migra al crear cada página v2. |

---

## 7. Decisiones abiertas

- **Overview hubs**: Discover/Operate tienen un ítem "Overview" de hub. ¿Se construye como página real (resumen del corpus / resumen de estado) o se omite hasta tener contenido? *(default: page real ligera al rodar el rail)*.
- **RBAC**: pospuesto; la vista es solo-admin. Cuando se defina, repartir ítems por rol (como propone `docs/menu-restructure-plan.md`).
- **Models en Build**: página de catálogo de modelos *read-only* (desde Bifrost `/v1/models`) vs reusar la lista de LLM providers. *(decisión al construir)*.

---

## 8. Evidencias

- `Sidebar.astro` (v1): 15 ítems en 4 secciones — fuente de "páginas reales".
- `V2Layout.astro:19-56`: rail actual con `Models` en Discover y `LLM Providers` en Build — objetivo del refactor.
- `docs/menu-restructure-plan.md`: criterio operativo/config aprobado (Users directo, System vs Settings).
- `gratiamesh-v2-foundry-ux-plan.md` §5: mapa v1→v2 previo — corregido en este plan (Discover=datos, no modelos).
- Backend `routes_*.go`: endpoints reales por página (`/api/v1/knowledge`, `/datasources`, `/tools`, `/llm`, `/users`, `/app-settings`, `/admin/background-jobs`).
- E2E: `e2e/v2.spec.ts` (18 tests) cubre navegación Home/Users/Settings → extender a cada rail nuevo.