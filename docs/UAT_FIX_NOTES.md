# UAT fix notes (living)

Apuntes de pruebas manuales en GratiaMesh (p. ej. [https://gratiamesh.com](https://gratiamesh.com)).  
Inventario + investigación; al cerrar un punto se marca `done` (no se borra el apunte).

Estados: `discuss` · `deferred` · `done`  
Arranque: 2026-11-23 (Europe/Madrid).  
**P0/P1 en `main`:** commit `a56d0bd2` · producto `v0.17.3` (2026-11-27).

Relacionado: [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md), [`PLAN_AGENT_EDITOR_UX.md`](PLAN_AGENT_EDITOR_UX.md), [`PLAN_AGENT_CHANNELS.md`](PLAN_AGENT_CHANNELS.md), [`PLAN_DIRECT_LLM_UPSTREAM.md`](PLAN_DIRECT_LLM_UPSTREAM.md), [`FLOWS.md`](FLOWS.md), [`PRODUCT_MAP.md`](PRODUCT_MAP.md), [`MODEL_CATALOG.md`](MODEL_CATALOG.md).

---

## Resumen (sin jerga)

### Ya hecho (UAT-001, 003, 004, 005, 006, 007, 008)

| # | En una frase |
|---|--------------|
| **001** | Knowledge: página `/edit` estilo Agents WordPress (`g2-aedit` 2 cols, Settings/Docs abiertos, DI/Catalog pliegues, acciones en side); tamaño + preview; Knowledge / collection; sin DI en graph. |
| **004** | Providers: Test con feedback claro (+ modelo fallback); URL editable en *direct*; pestaña Catalog (no “buscar en internet”). |
| **003** | Probar un modelo: se ve que espera respuesta, Esc cierra, se recuerda el chat al reabrir, embeddings sin botón Probar, icono de adjunto mejor. |
| **005** | Lista de agentes: clic en nombre + Probar. En el editor: un solo Guardar arriba, Channels cerrado por defecto (API/Embed dentro), panel Probar más ancho (S/M/L), tiempos en segundos. |
| **006** | En el detalle del run, el tiempo de cada herramienta ya no sale siempre a 0; secciones plegables; en Probar se ve la actividad y las citas; enlace a abrir una knowledge. |
| **007** | Si el agente para por límite, el mensaje dice si fue “rondas de herramientas” o “llamadas al modelo”, no un “pasos” genérico. Hint bajo el campo. |
| **008** | Webhooks salientes: el menú Acciones se abre bien; Test / activar / borrar / rotar avisan con toast si van bien o mal. |

Pendiente de **probar en prod** tras desplegar `v0.18.1` (Compose VPS).

### Qué queda (discutir / decidir / construir)

| # | Prioridad sugerida | En una frase | Tipo |
|---|--------------------|--------------|------|
| **002** | Media | Datasources / Retrievers: investigación de modelo mental; propuesta Connections + Knowledge; Retrievers fuera o solo SQL→RAG real. | Investigación (producto) |
| **009** | Necesidad nueva | Par Blue/Red listo para usar — definir alcance. | Feature nueva |
| **010** | Necesidad nueva | Router de modelos / agentes — ver qué hay ya. | Investigación → feature |
| **011** | Necesidad nueva | Agente proactivo (cron + prompt, sin solape). | Investigación → feature |

Orden razonable si se sigue: implementación de **002** (Connections / ocultar Retrievers) → **009 / 010 / 011** según prioridad.

---

## Cómo usar este doc

1. Cada bloque = un apunte de UAT + hallazgos de código.
2. Al aplicar un fix: marcar `done`, link al commit, y no borrar el apunte (historial de decisión).
3. Nuevos apuntes: añadir al final con `## UAT-NNN` incremental.

---

## UAT-001 — Knowledge: unificar edit + ficha (estilo Agents)

| | |
|--|--|
| **Estado** | `done` — WordPress `g2-aedit` shell (`v0.18.5`); TOC/docs-first; docs size+preview; naming A; DI hidden on graph |
| **Superficie** | Discover → Knowledge · `/admin/discover/knowledge/` |
| **Prod** | [Knowledge](https://gratiamesh.com/admin/discover/knowledge/) |

### Apunte (usuario)

> Hay dos telas, uno de editar y otro de ficha (con listado de documentos). Unificar en una página estilo página de agentes. Ojo con la vista de Data Intelligence y la view de nodos del grafo: hay que ser amigable y no se puede mostrar duplicados. Falta preview de los documentos y ver tamaño en KB. Hay btn de New collection: hay que definir si llamamos knowledges o collection.

### Qué hay hoy (código)

| Pieza | Dónde | Forma |
|-------|--------|--------|
| Listado | `gratia-frontend/src/pages/admin/discover/knowledge.astro` | Tabla + KPIs + filtros |
| Edit / create | mismo fichero | **Modal** `openEdit` / `openCreate` (`g2-dialog--lg`) |
| Ficha / detail | mismo fichero | **Modal** `openDetail` (`g2-dialog--xl`) con docs, graph, findings, catalog, snapshots |
| Botones fila | nombre / 📄 → detail; ✏️ → edit; desde detail también “Edit” | Dos entradas mentales |

**Contraste Agents (patrón deseado):**

- Listado: `/admin/build/agents/`
- Editor de página completa: `/admin/build/agents/edit?id=<uuid|new>` (`agents/edit.astro`)
- No hay “ficha” separada: la edición *es* la ficha.

Knowledge está todo en **un** `.astro` (~1.4k LOC) + JS en `public/lib/admin/knowledge/` (`knowledge-main.js`, `knowledge-graph.js`, `knowledge-discovery.js`).

### Paneles dentro de la ficha (riesgo de “duplicados”)

En el modal detail, según `source_type`, conviven:

1. **Graph** (`source_type=graph`): tabs Nodes / Edges / Graph view / Mutations / Settings (+ entity extraction).
2. **Data Intelligence** (`discoveryProfile !== 'off'`): findings (`pii`, `glossary_term`, `data_product_candidate`) + scan.
3. **Certified catalog**: data products, schema, records, lineage, glossary publish.
4. **Snapshots**
5. **Documents** (oculto si `graph`)
6. **Alert rules**

Riesgo UX citado: Data Intelligence (glossary / entidades sugeridas) vs nodos del grafo / extracción de entidades — mismos conceptos de dominio en dos sitios, fácil de percibir como duplicado si se unifica sin tabs/TOC claros.

### Documentos: preview y tamaño

| Campo | Backend | UI listado docs |
|-------|---------|-----------------|
| `file_size` | Sí — `knowledge_documents` / `queries/knowledge_documents.sql` | **No se muestra** (tabla solo Name + Status + retry/delete) |
| Preview / extract | `extracted_text` existe en modelo | **No hay** botón/vista preview en Console |
| Content type | `content_type` | No en tabla |

Pedido UAT: columna tamaño (KB) + preview (texto/PDF ligero; definir alcance).

### Naming: Knowledge vs Collection

Inconsistencia actual en UI/i18n:

| Lugar | Texto |
|-------|--------|
| Título página / rail | **Knowledge** (`common.knowledge`) |
| CTA primario | **New collection** (`common.newKnowledge`) |
| Subtítulo | “Collections for RAG…” |
| Diálogos | Edit/New **collection** |
| API / DB | recurso `knowledge`, tabla `gratia.knowledge`, `source_type`, … |

**Decisión pendiente (discutir):**

| Opción | Pros | Contras |
|--------|------|---------|
| A. Producto = **Knowledge**, UI item = **collection** | Alineado con docs internas / vector partition language | CTA y título pelean |
| B. Todo **Knowledge** / “New knowledge” | Coherente con Agents (“New agent”) y API | Pierde matiz “collection” en RAG literature |
| C. Renombrar producto a **Collections** | CTA honesto | Rompe rail, docs, i18n, API mental model |

Recomendación provisional para el debate: **A** con copy unificado (“Knowledge collections” en subtítulo; CTA “New collection”; nunca “knowledges” en UI).

### Dirección de fix (propuesta, no aplicada)

```
/admin/discover/knowledge/          → listado (como Agents)
/admin/discover/knowledge/edit?id=  → página única: settings + docs + graph|DI + …
```

- Un solo destino al clicar nombre / editar (como Agents).
- Create = `?id=new` (y source_type solo en create, como hoy `disabled` en edit).
- Dentro de la página: TOC / tabs por perfil (`files` vs `graph` vs remote search) — **no** apilar graph nodes + findings + catalog sin jerarquía.
- Docs table: `file_size` formateado KB + acción Preview (mínimo: texto extraído / mime).

### Complejidad estimada (matriz repo)

`L` / ~800–1.5k LOC UI (+ posible split de `knowledge.astro`) / risk medium (E2E `discover-knowledge`, graph Cytoscape, DI) / surface `gratia-frontend` knowledge + i18n + redirects / verify E2E + manual graph + DI.

---

## UAT-002 — ¿Para qué sirven Datasources y Data Retrievers? ¿Se puede simplificar?

| | |
|--|--|
| **Estado** | `discuss` — **investigación** (no bug). Dirección acordada 2026-11-27: Connections + Knowledge; Retrievers fuera del menú o solo SQL→RAG real (A+B; C después). |
| **Superficie** | Discover → Datasources · Data Retrievers |
| **Pregunta extra** | ¿Ya no hay `source_type` en knowledges? → sí existe; al edit está disabled. |

### Apunte (usuario)

> No entiendo por qué las páginas de datasources y data retrievers, qué función práctica tienen? qué aportan? no se pueden simplificar de alguna manera? ya no hay el source type en los knowledges?

### Respuesta corta (investigación)

**`source_type` sigue existiendo** y es central. No se eliminó.  
Constraint actual (migraciones hasta Azure/SFTP):  
`files | s3 | drive | git | web | rss | graph | microsoft365 | azure_blob | azure_ai_search | sftp`  
(UI de create en Knowledge lo muestra; filtro “All sources” en listado también.)

Hay **tres capas** que se solapan en Discover:

```
┌─────────────────────┐
│  Datasources        │  Credenciales / conexión (postgres, s3, git, drive, …)
│  probe connectivity │  Usado por: Knowledge create (picker), Data Agents, Retrievers
└──────────┬──────────┘
           │ datasource_id (opcional)
┌──────────▼──────────┐
│  Knowledge          │  Colección RAG / graph / remote search
│  source_type + sync │  Sync nativo por tipo (s3/git/drive/…) + upload files
└──────────┬──────────┘
           │ knowledge_id
┌──────────▼──────────┐
│  Data Retrievers    │  Puente programado: datasource → knowledge
│  type sql | file    │  SQL query / folder pattern + cron
└─────────────────────┘
```

### Qué aporta cada uno hoy

| Superficie | Función práctica | Quién la usa |
|------------|------------------|--------------|
| **Datasources** | Inventario de conexiones + **Probe** + secretos reutilizables | Knowledge form (`form.datasource_id` en s3/drive/git/m365/azure_*), Data Agents (SQL ask), Data Retrievers, assistant `datasources.*` |
| **Knowledge `source_type`** | Define *cómo* se ingesta esa colección (files upload, sync S3, graph memory, Azure Search remoto, …) | RAG / agentes con `knowledge_ids` |
| **Data Retrievers** | Config “SQL/file → mete docs en una knowledge” con cron | UI Discover; API CRUD; **Sync = POC** que solo encola `reindex embeddings` del `knowledge_id` (`SyncDataRetriever` en `handlers/data_retrievers.go`) |

Comentario de rutas (`routes_datasources.go`): se registran juntos porque la UI los trata como sección “data sources”, pero en rail son **dos páginas**.

### Por qué confunde

1. Knowledge **ya** puede elegir un datasource al crear sync sources → el retriever parece un segundo sitio para lo mismo (sobre todo `type=file`).
2. Retriever sync **no ejecuta** el SQL/folder ingest real en el handler de sync: es reindex de la knowledge enlazada (comentario `POC` en código). Valor operativo actual bajo frente a Knowledge Sync / reindex.
3. Datasources SQL aportan valor claro vía **Data Agents** (`/admin/build/data-agents/`) y probe; el solape con Knowledge es sobre tipos file/object (s3/git/drive), no sobre postgres query→RAG.
4. `source_type` **sí está**; lo que puede parecer “desaparecido” es que en **edit** el select está `disabled` (solo se elige al create) y en graph/remote no hay docs.

### Opciones de simplificación (para discutir)

| Opción | Idea | Riesgo |
|--------|------|--------|
| **S1 Keep + clarify** | Copy en UI: Datasources = “Connections”; Retrievers = “Ingest pipelines”; Knowledge = “Collections”. Sin borrar. | Bajo; no reduce superficie |
| **S2 Fold retrievers into Knowledge** | Schedule/SQL ingest como sección de la ficha knowledge; deprecar página Retrievers | Medio; migration UX + API |
| **S3 Fold file sync into Knowledge only** | Retrievers solo para `type=sql` (valor único); file sync solo vía `source_type` | Bajo–medio |
| **S4 Kill Retrievers (si POC)** | Si product no quiere SQL→RAG pipeline, quitar UI + marcar API deprecated | Alto si alguien ya depende; hoy sync es débil |
| **S5 Datasources as picker-only** | No página top-level; crear connection inline desde Knowledge / Data Agent | Medio; rail Discover se acorta |

Ponytail lean default para el debate: **S3** (retrievers = SQL→knowledge o fuera) + copy S1; no tocar `source_type`.

### Complejidad

Depende de opción: S1 `S`/~50 copy · S3 `M`/~300 · S2/S4 `L`/~500+ (handlers, RBAC, CLI, assistant, E2E).

---

## UAT-003 — Models Try drawer (loading, attach, Esc, persist, embeddings)

| | |
|--|--|
| **Estado** | `done` — Models Try: waiting row, Esc, persist session, embed hide Try, SVG attach |
| **Superficie** | Build → Models · `/admin/build/models/` · drawer Try |
| **Prod** | [Models](https://gratiamesh.com/admin/build/models/) |

### Apunte (usuario)

> El try de un modelo, después que envío un mensaje no aparece nada que esté pensando, el reasoning, como un loading. El icon de adjuntar un fichero al Try está feo. Si tengo foco en el Try y doy a Esc debe cerrar el Try. Si cierro el Try y lo abro con el mismo modelo ¿se puede preservar la conversación anterior? Modelos de embed no pueden tener Try disponible.

### Hallazgos

| Pedido | Hoy | Causa |
|--------|-----|--------|
| Loading / “thinking” tras Send | Solo el botón pasa a **Sending…**. No hay burbuja pending en el hilo | `trySend` es request/response (no SSE). Tras push del mensaje user, `tryBusy=true` pero el thread no muestra fila assistant. Agents Try sí tiene `tryBusy && tryStreaming` → “Waiting for response” (`agents/edit.astro`); Models **no** |
| Reasoning visible | No | Playground run no expone reasoning stream en este drawer; strip post-hoc (`tryStrip`) solo tras `reloadTryMessages` |
| Icon attach feo | Emoji `📎` en `g2-icon-btn` | Mismo patrón que Agents Try; sin SVG del design system |
| Esc cierra Try | **No** | En `models.astro`, Esc solo cierra help (`helpSec && closeHelp()`). `closeTry()` solo vía × |
| Preservar conversación al reabrir mismo modelo | **No** | `openTry` siempre resetea `trySessionId` / `tryMessages` y crea sesión nueva (`POST /api/v1/playground/sessions`) |
| Embed sin Try | **Bug: Try aparece en embeddings** | `canTryModel` mira `m.type`/`m.Type` (casi siempre vacío en API). El badge Embedding sale de `extra.gm.type` vía `type(m)` en `models-main.js`. Con `type===''` el guard no dispara → Try en embeddings |

Código clave:

```js
// models-try.js — bug
canTryModel(m) {
  const type = String(m.type || m.Type || '').toLowerCase();
  if (type && type !== 'llm' && type !== 'chat') return false; // '' → allow
  return m.enabled !== false;
}
// models-main.js — source of truth for badge
type(m) { return parseExtra(m)?.gm?.type === 'embeddings' ? 'embeddings' : 'llm'; }
```

### Dirección de fix (propuesta)

1. `canTryModel` → usar `this.type(m) === 'llm'` (o `llmutil.IsEmbedding` equivalente).
2. Pending row en thread mientras `tryBusy` (copiar Agents: “Waiting for response” + spinner CSS, no emoji). Opcional: SSE más adelante.
3. Esc: `@keydown.escape.window="tryOpen && closeTry()"` (prioridad vs help si ambos abiertos).
4. Persist: cache en memoria `Map<llmId, { sessionId, messages }>` al `closeTry` sin destruir; al reabrir mismo id restaurar. “New chat” ya resetea. ¿Persistir también en `sessionStorage`? Discutir.
5. Attach: sustituir 📎 por icono SVG coherente con Console (mismo fix útil en Agents Try).

### Complejidad

`S–M` / ~150–300 LOC UI (+ opcional stream) / risk low–medium (playground sessions) / `models-try.js` + `models.astro` (+ Agents Try icon) / verify manual Try + E2E models si existe.

---

## UAT-004 — Providers Test, Discovery tab, Direct URL

| | |
|--|--|
| **Estado** | `done` — Test toast+inline + fallback model; Direct `base_url` editable; Catalog copy (not web search); `v0.18.1` |
| **Superficie** | Models → tabs **Providers** · **Catalog** (antes Discover) |
| **Prod** | mismo `/admin/build/models/` |

### Apunte (usuario)

> En Providers, el Test no me da feedback. En Discovery, no me acuerdo el propósito de esa página, analizar, a ver si la quitamos si no aporta; creo que era para buscar en internet nuevos modelos que no están registrados internamente; si es eso no funciona. Tengo en provider direct, pero no veo la URL configurada ni cómo editarla; si no está pasando por Bifrost tengo que poder configurar el provider.

### Providers — Test sin feedback

Código UI (`testGratiaProvider`): spinner en el botón + `gmToast` success/warn/error. Toast **sí** está montado en `AdminLayout`.

Por qué puede “no verse” feedback útil:

1. Respuesta `200` con `success: false` → toast **warn** (fácil de no notar / corto).
2. Casos frecuentes del handler `TestLLMProviderConnection`:
   - sin key → “provider has no shared credential…”
   - **sin LLM chat registrado** para ese provider → “no registered chat model…; create a model or pass model_name”
   - falla probe → FriendlyProbeError
3. **Bug de ruta:** el handler construye siempre `NewBifrostClient(BifrostHTTPBase())` y llama `ProbeLLM` con ese client. En providers `upstream=direct` el test **no usa** el gateway direct de `ResolveLLMUpstreamRoute` → feedback engañoso o fallo aunque el chat directo funcione.
4. No hay resultado inline en la fila (solo toast). Si toast falla/z-index, cero UX.

Dirección: (a) toast más visible + mensaje en fila; (b) probe vía `ResolveLLMUpstreamRoute` / mismo path que chat; (c) si no hay modelo, ofrecer probe con `model_name` o mensaje accionable en UI.

### Discovery — propósito real

**No es “buscar en internet” modelos desconocidos.** Es:

> Listar modelos **upstream del provider ya configurado** (vía Bifrost `ListUpstreamModels` / catalog API) + enrichment del JSON embebido `model_catalog.json`, marcar Registered vs Available, y **Register model** prefill del create.

| Expectativa UAT | Realidad |
|-----------------|----------|
| Buscar modelos nuevos en la web | No |
| Ver catálogo del proveedor con keys (OpenRouter etc.) vía gateway | Sí — `GET /api/v1/llm/catalog` → `llmcatalog.Service.List` → Bifrost client |
| Funciona en install **solo direct** (sin Bifrost) | Débil / vacío / error: el listado upstream pasa por cliente Bifrost |

Opciones:

| Opción | Idea |
|--------|------|
| **D1** | Mejorar copy: “Register from provider catalog” + empty state si no hay Bifrost/keys |
| **D2** | En `upstream=direct`, listar vía `GET {base}/v1/models` del transport direct (OpenRouter ya tiene) |
| **D3** | Quitar tab si product prefiere solo create manual + docs MODEL_CATALOG | UX más simple; pierde register asistido |

Lean debate: **D2** si direct es first-class; si no aporta en prod actual → **D3** o hide tab cuando no hay providers con catalog API.

### Direct — URL no visible / no editable

| Hecho | Detalle |
|-------|---------|
| Default OpenRouter | Hardcoded `https://openrouter.ai/api/v1` en `openRouterDirectBase` |
| Override existe en backend | `config.base_url` en `llm_providers.config` **sí** se lee |
| UI | Campo endpoint **solo** si `kind === 'azure'` (`azureEndpoint`). Para `direct` + openrouter **no hay** campo URL en el form |
| Modelo | `form.baseUrl` en create LLM es otro nivel (Bifrost network), no sustituye provider direct base |

Pedido UAT alineado con código: en form Providers, si `upstream=direct`, mostrar URL efectiva (default + editable → `config.base_url`) y hint “calls bypass Bifrost”. Extender más kinds direct = trabajo aparte (plan ya documenta gap openai/anthropic).

### Complejidad

Test path fix `M` / ~100–200 · Discovery D2 `M` / ~200 · Direct URL field `S` / ~50 UI+save · D3 remove tab `S` copy+nav.

---

## UAT-005 — Agents list + editor Try / Channels / channel curl

| | |
|--|--|
| **Estado** | `done` — Agents list Try+name; editor Save top-only; Channels closed+nested; Try waiting/resize/latency s |
| **Superficie** | Build → Agents · `/admin/build/agents/` · edit `/admin/build/agents/edit` |
| **Prod** | [Agents](https://gratiamesh.com/admin/build/agents/) |

### Apunte (usuario)

> Falta el btn de Try como en Models, no solamente dentro de un agente. El nombre del agente al clicar entre en la edición. Dentro de un agente, el Try también falta el reasoning/loading, como Models. ¿Se puede ajustar la anchura del bloque Try? En Try, hablé con un agente que llamó una tool y no aparece en Details Trace. Hay dos btn de Save — dejar el de arriba. En los bloques de Try, info sale como `45725 ms` → poner en segs. No me gusta la UI de API y web Embed: acordeón interno a Channels, como Tools. Dejar acordeón Channels cerrada por defecto. Cuando creo un token para el agente no me funciona el curl… (curl con `ch_*` + `model: sommelier-do`).

### Listado Agents

| Pedido | Hoy | Fix lean |
|--------|-----|----------|
| Try en listado | Solo ⧉ / ✏️ / 🗑 — **no** Try | Botón Try → `gotoEdit(a)` con `?try=1` (ya soportado en `agent-edit-main.js`) o drawer list-level |
| Clic en nombre → edit | Nombre es `<span class="g2-cell-name">`, no link | `button/link` `@click="gotoEdit(a)"` como Models/Knowledge |

### Editor: dos Save

Header (`g2-aedit__actions`) + footer del form (~L711) ambos submit. Pedido: **dejar solo el de arriba**.

### Try drawer — loading / reasoning

Hay `x-show="tryBusy && tryStreaming"` → “Waiting for response”, **pero**:

```go
// agent_run.go
tokenStream := req.Stream && agent.StreamResponses
stepStream := req.Stream && agent.ShowExecutionSteps && !req.Async
sse := tokenStream || stepStream
```

Si el agente tiene `stream_responses=false` **y** `show_execution_steps=false`, el client manda `stream=1` y el server responde **JSON**: `tryBusy=true` y `tryStreaming` nunca true → **cero** indicador en el hilo (solo “Sending…” en el botón). Mismo hueco que Models.

Reasoning en vivo: no hay UI de thinking tokens en el drawer; solo strip post-hoc + panel Details.

### Try — ancho redimensionable

Ancho fijo CSS: `width: min(420px, 100vw)` + `padding-right` igual. **No** hay drag handle / CSS variable. Pedido: resize (drag edge o presets 420 / 560 / 720) persistido en `localStorage`.

### Try — tool en Details Trace

**Update (UAT-006):** el usuario confirma que la tool call **sí aparece** en Trace. Hipótesis “tools vacíos” de H1 queda bajada de prioridad (puede ser intermitente). Queda el bug **`0 ms`** documentado en UAT-006.

Flujo de referencia: SSE steps live → `reloadTryMessages` → Details desde `m.tools` (`tools_executed`). Empty copy si no hay tools: “No tool calls recorded.”

### Strip latency `45725 ms` → segundos

`run-trace.js` `compactStrip`: `parts.push(ms + ' ms')`. Pedido: formatear human (`45.7 s` si ≥1000 ms; ms si corto). Afecta Agents Try, Models Try (si usa strip), Operate Runs.

### Channels UI

Hoy:

- `<details ... open>` en Channels → **abierta por defecto**.
- Dentro: grid de **cards** API + Web embed (no nested accordion).
- Tools section: fold cerrado + grupos colapsables.

Pedido: Channels **cerrada** por defecto; API y Embed como sub-acordeones internos (mismo patrón Tools). Callout IM bridge puede vivir dentro o arriba del fold.

### Channel curl — validación (2026-11-23 Europe/Madrid)

Curl aportado (key `ch_-Tns…`, model `sommelier-do`) ejecutado contra prod:

| Check | Resultado |
|-------|-----------|
| `POST https://gratiamesh.com/v1/responses` | **HTTP 200** |
| Body | `status: completed`, `model: agent:sommelier-do`, respuesta del sommelier DO |
| Latencia observada | ~15 s |

**El token + curl del snippet funcionan ahora.** Posibles causas del fallo UAT previo (a confirmar si se reproduce):

- Key copiada mal / truncada (solo se revela una vez al crear).
- Agente deshabilitado o sin LLM en ese momento.
- Expectativa de formato distinto (Responses API vs chat/completions).
- Timeout client-side si la respuesta tarda mucho.

Snippet UI (`agent-edit-channels.js`): `Authorization: Bearer ch_*` + `model: <indicator>` + `POST /v1/responses` — alineado con lo que funciona.

Acción doc: no tratar como bug auth confirmado; añadir smoke “create key → copy curl → 200” al aplicar Channels UX. Si vuelve a fallar: capturar status + body exacto.

### Dirección de fix (propuesta)

1. List: name → edit; Try → `edit?id=&try=1`.
2. Quitar Save inferior.
3. Pending: `tryBusy && !tryStreaming` también muestra waiting; opcional forzar step stream en Try admin.
4. Resize drawer + CSS var.
5. Trace: no clobber live tools on reload; format latency in s.
6. Channels fold closed; API/Embed nested `<details>`.
7. Curl: checklist smoke; mejorar copy “key shown once”.

### Complejidad

`M` / ~400–700 LOC UI (+ posible race fix backend telemetry) / risk medium (Try SSE + channels E2E) / `agents.astro`, `agents/edit.astro`, `agent-edit-try.js`, `run-trace.js`, channels markup / verify manual Try+tool + curl smoke.

---

## Backlog de discusión (acumulado)

- [x] UAT-001 naming Knowledge vs Collection (A/B/C)
- [x] UAT-001 layout: ¿página `edit` Agents-like + TOC, o tabs por `source_type`?
- [x] UAT-001 preview docs: ¿solo `extracted_text`, o también PDF/imagen?
- [x] UAT-001 Data Intelligence vs Graph nodes: hide DI on `source_type=graph`; TOC separates Graph vs Intelligence (`v0.18.3`)
- [ ] UAT-002 simplificación Datasources/Retrievers (S1–S5)
- [ ] UAT-002 ¿Data Agents siguen siendo el “porqué” de datasources SQL?
- [x] UAT-003 pending indicator vs SSE reasoning en Try
- [x] UAT-003 persist conversación: memoria vs sessionStorage vs siempre new
- [x] UAT-003 Esc + icon attach (¿también Agents Try?)
- [x] UAT-004 Test provider: feedback inline + toast error + fallback model (ProbeLLM already route-aware)
- [x] UAT-004 Discovery: D1 copy → tab “Catalog” (D2/D3 deferred)
- [x] UAT-004 Direct: campo `base_url` visible/editable en Providers
- [x] UAT-005 Try listado vs deep-link `?try=1`
- [x] UAT-005 resize drawer: drag vs presets
- [x] UAT-005 / UAT-006 trace tools + latency_ms (tools OK; latency persistido en `v0.17.3`)
- [x] UAT-005 Channels nested accordion + closed default
- [ ] UAT-005 curl: ¿reproducir fallo o solo smoke on create? (curl `ch_*` ya validó 200 en prod; smoke on create opcional)
- [x] UAT-006 Trace accordion Tool/Graph/Knowledge + nested items
- [x] UAT-006 tool `latency_ms` persist + API field
- [x] UAT-006 Try activity steps (EN labels) like `/app`
- [x] UAT-006 Try citations chips
- [x] UAT-006 Knowledge chip → open ficha (`?id=` deep link)
- [x] UAT-007 copy/UX: round ≠ tool call; error names which cap; optional `max_tool_calls`
- [ ] UAT-007 verify live `run_budget` JSON on agent that hit the stop (saved vs form)
- [x] UAT-008 outbound Actions menu: confirm open/clip/@click.outside on prod
- [x] UAT-008 toast + `res.ok` on Test / toggle / delete outbound
- [x] UAT-008 optional: chevron + `data-testid` parity with inbound Actions
- [ ] UAT-009 Blue Agent + Red Agent: scope, tools, knowledge, guardrails, seed vs template
- [ ] UAT-009 Red: ethics/scope (own infra only) + run_budget / tool_policy hardening
- [ ] UAT-010 investigate model-router (fallback, smart routing) vs Bifrost vs Gratia UI
- [ ] UAT-010 investigate agent-router (supervisor / multi-agent) surface & UX
- [ ] UAT-011 investigate agent scheduled loop (cron + prompt) inside agent editor
- [ ] UAT-011 reuse vs new: jobs ticker / eval suite schedule / knowledge sync_schedule
- [ ] UAT-011 flow control: no overlap between scheduled loops (skip / queue / cancel policy)
- [ ] UAT-011 product framing: “El verdadero agente es proactivo”

---

## UAT-006 — Try Trace UX (0 ms, accordions), activity labels, citations, link Knowledge

| | |
|--|--|
| **Estado** | `done` — tool latency_ms persist+API; Trace accordions; Try activity+citations; knowledge ?id= open |
| **Superficie** | Agent edit → Try · Details Trace · Knowledge & data |
| **Corrige** | UAT-005: tools **sí** se ven en Trace (reproducido por usuario); el problema restante es latency + layout + activity/citations en el hilo |

### Apunte (usuario)

> En el Try de un agente, el trace sí que pude ver la tool call; siempre sale a `0 ms` — no sé si está bien. En el Trace poner acordeón en Tool Calls, Graph y Knowledge, y dentro cada bloque también para las cosas individuales. En Knowledge & data, aparte de seleccionar el knowledge, añadir icon para ir hasta la ficha del knowledge. En Try tampoco aparece qué está haciendo el agente (`Searching…` / `Calling the tool…` / `Thinking…`, texto en inglés). En Try, las citations no aparecen aunque las active en Behavior.

### Trace — `0 ms` en tool calls (**no está bien**)

UI: `RunTraceDialog.astro` → `(tool.latency_ms || 0) + ' ms'`.

Cadena rota (doble drop):

1. Runtime sí mide: `supervisor_leaf.go` pasa `LatencyMS: time.Since(toolStarted).Milliseconds()` a `RecordToolExecution`.
2. Persist a metadata chat: `chatmedia.ToolExecutionInput` **no tiene** campo latency; `ResolveToolExecutions` escribe solo name/args/result/backend/… → **`latency_ms` nunca entra en `tools_executed`**.
3. Read path: `ToolCallInfo` en `chat_messages_enhanced.go` **tampoco** tiene `latency_ms`; `parseMetadataExtra` no lo mapea.

Consecuencia: Trace siempre muestra **0 ms** aunque el run midiera latencia. El `latency_ms` de mensaje (strip overview) es otra cosa (duración total del turn) y puede ser >0.

Fix lean: añadir `LatencyMS` a `ToolExecutionInput` + map `"latency_ms"` + campo en `ToolCallInfo` + parse; UI formatear s (UAT-005).

### Trace — acordeones

Hoy secciones planas siempre abiertas (`g2-run-trace__sec`): Tool calls / Graph / Knowledge (+ citations list) / Reasoning. Cards tool muestran args+result sin colapsar.

Pedido:

| Nivel | Secciones |
|-------|-----------|
| Outer `<details>` | Tool calls · Graph · Knowledge (citations dentro o sub) · Reasoning |
| Inner | cada tool call · cada graph agg · cada knowledge hit / citation |

Ponytail: `<details>` nativo, cerrados por defecto excepto Overview; o abrir Tools si `tools.length`.

### Knowledge & data → ficha

Chips actuales: checkbox + nombre (`agents/edit.astro`). Sin link.

Pedido: icono (↗ / open) → ficha Knowledge. Hoy Knowledge no tiene ruta `edit?id=`; ficha = modal `openDetail` en `/admin/discover/knowledge/`. Hace falta deep link p.ej. `?id=<uuid>` (o `?open=`) + handler en `knowledge-main.js` al `load()`. Hasta unificar página (UAT-001), link a listado + auto-open detail.

### Try — activity (“Running search_knowledge…”)

Backend ya emite steps EN vía `runstep.Label` (`Running {tool}…`, `Finished {tool}`, …) cuando `show_execution_steps` + stream.

| Superficie | ¿Pinta activity? |
|------------|------------------|
| `/app` chat | Sí — `app-activity` + `s.label` |
| Agent Try drawer | **No** — solo `m.content` + strip; ignora `m.steps` / `executionSteps` aunque SSE `applyActivityStep` los rellene |

Pedido: portar patrón `/app` al Try (EN). Incluir estado idle “Thinking…” mientras `tryBusy && !steps` / antes del primer token. Texto EN fijo en Try admin OK (user pedía inglés).

### Try — citations aunque Behavior “Require citation”

`requireRag` / `require_rag_citation` obliga grounding en el run; enhanced messages traen `citations[]`.

| Superficie | Citations UI |
|------------|--------------|
| `/app` | chips + toggle snippet (`app-cite`) |
| Try thread | **nada** |
| Trace Details → Knowledge | lista citations si vienen en metadata |

Pedido: chips citations bajo respuesta assistant en Try (reusar patrón app, compacto). Verificar también que metadata citations se persisten cuando require citation ON (si Trace tampoco las lista → persist path).

### Complejidad

`M` / ~250–400 (latency field + Try activity/citations + Trace details accordion + knowledge deep link) / risk low–medium / `chatmedia`, `chat_messages_enhanced`, `RunTraceDialog`, `agent-edit-try` + `edit.astro`, knowledge open-from-query / verify: Try tool latency ≠ 0, activity labels live, citation chip, open knowledge from chip.

---

## UAT-007 — Run stop “maximum number of steps” con Max tool rounds=20 y 76 tools

| | |
|--|--|
| **Estado** | `done` — distinct max tool rounds / LLM calls messages + UI hint |
| **Superficie** | Agent Try / run budget · guardrails |
| **Síntoma** | Pregunta “dime sobre Cherry y Crianza” → *“This agent reached the maximum number of steps for this run…”* + strip `76 tools · 1 kb · ~97s` · Timeline con muchas `search graph nodes` / `search knowledge` |

### Apunte (usuario)

> Max tool rounds está a 20 y Doom loop a 3… (pero el run para con ese mensaje y 76 tools).

### Veredicto (investigación código)

**No es un bug de “ignoró el 20”.** Desajuste de **semántica + mensaje genérico**:

| Concepto UI | Qué cuenta realmente | En este run |
|-------------|----------------------|-------------|
| **Max tool rounds** (`run_budget.max_tool_rounds`) | **Rondas** = cada batch de tools de un turn LLM (`toolRounds++` una vez por `executeToolRound` en `supervisor_leaf.go`) | Hasta **20 rondas** |
| Strip / Trace **“76 tools”** | Invocaciones individuales (`tools_executed`) | Varias tools **por** ronda (paralelo / multi-call) |
| **Doom-loop = 3** | N veces **seguidas** mismo tool+args → resultado sintético `[gratia:doom_loop]` (**nudge**, no hard stop) | No corta el run con ese mensaje |

Cálculo plausible: ~20 rondas × ~3–4 tools/ronda ≈ **76 tools** → el cap de rounds **sí** puede haber actuado.

Mensaje exacto (`guardrails.DefaultMaxRetriesMessage`):

> This agent reached the maximum number of steps for this run. Reduce task complexity or raise the agent run budget.

Se usa para **dos** caps distintos en `run_budget.go`:

- `CheckMaxToolRounds` (tool rounds)
- `CheckMaxLLMCalls` (LLM generate calls)

Copy dice “steps” / “run budget” — **no dice** si fue `max_tool_rounds` o `max_llm_calls`. Opaco para el operador. `Decision` ya lleva `Used`/`Limit` pero no se reflejan en el texto.

### Flujo relevante

```
leaf loop (supervisor_leaf.go):
  generateChecked  → CheckMaxLLMCalls(llmCalls)
  CheckMaxToolRounds(toolRounds)   // before next batch
  executeToolRound(resp.ToolCalls…)  // N tools in one round
  toolRounds++
```

Defaults: si `max_tool_rounds` **no** está en JSON → `EffectiveMaxToolRounds` = **10** (no unlimited). Doom default = 0 (off) si omitido.

UI: “Max tool rounds” **sin** hint (doom-loop sí tiene hint de identical tool+args).

### Por qué confunde

1. Label “Max tool rounds” sin explicar **1 round ≠ 1 tool**.
2. Mismo message string para LLM calls y tool rounds.
3. Trace/strip enfatizan **tool count** (76), no **round count** (p.ej. 20/20).
4. Doom-loop=3 no evita 76 llamadas si args/nodos cambian (search graph con queries distintas).
5. Try usa **config guardada** (“Save before testing edits”) — form 20 vs live puede diferir. **Verificar** `GET /api/v1/agents/{id}` → `run_budget`.

### Timeline corta

`runstep.maxSteps = 80` solo limita eventos SSE emitidos; no es el stop del agente. Labels `tool_end … completada` = locale ES en steps.

### Dirección de fix (propuesta)

| Prioridad | Cambio |
|-----------|--------|
| P0 copy | Mensaje distinto: *“Reached max tool rounds (20). This run executed 76 tool calls across 20 rounds.”* / *“…max LLM calls (N).”* Incluir `used`/`limit` del `Decision`. |
| P0 UI hint | Bajo “Max tool rounds”: *One round = one model turn that may call several tools.* |
| P1 Trace/strip | Mostrar `rounds` además de `tools` cuando exista en metadata. |
| P2 product | ¿Cap `max_tool_calls` (invocations) aparte de rounds? Solo si se pide; YAGNI hasta entonces. |
| Ops | En este agente: subir rounds **o** endurecer tool_policy / prompt para no multi-search; doom-loop no sustituye un cap de tools. |

### Complejidad

`S–M` / ~80–200 (messages + Decision wiring + hint i18n; opcional metadata rounds) / risk low / `guardrails`, agent Try strip, `edit.astro` hint / verify: unit `CheckMaxToolRounds` message; manual run con rounds=2 y 3 tools/round → stop a 2 rounds, mensaje nombra tool rounds, strip tools≥2.

---

## UAT-008 — Outbound webhooks: no se puede “controlar”; Actions no funciona

| | |
|--|--|
| **Estado** | `done` — outbound Actions outside+chevron+testid; gmToast+res.ok on Test/toggle/delete/rotate |
| **Superficie** | Operate → Webhooks → **Salientes** · `webhooks.astro` + `public/lib/admin/webhooks.js` |
| **Síntoma** | “No puedo controlar los webhooks outbound, el action no funciona.” |

### Apunte (usuario)

> no puedo controlar los webhooks outbound , el action no funciona

Interpretación más probable: columna **Acciones** del tab Outbound (Deliveries / Test / Edit / Rotate / Delete) y/o el switch Enabled — no el `action_type` de inbound (`agent_prompt` / `tool_invoke`).

### Qué hay hoy

| Control | UI | API | Feedback |
|---------|----|-----|----------|
| Acciones ▾ | `outboundActionMenu` + panel | — | Panel CSS `display:none` + `--open` |
| Deliveries | `openOutboundDetail` | `GET …/subscriptions/{id}/deliveries` | Modal |
| Test | `testOutbound` | `POST …/subscriptions/{id}/test` | **Silencio** si detail cerrado; sin toast error |
| Edit | `openOutboundEdit` | form → `PATCH` | Modal |
| Rotate | `rotateOutboundSecret` | `POST …/rotate-secret` | Confirm + secret modal |
| Delete | `deleteOutbound` | `DELETE` | Confirm; **ignora** `!res.ok` |
| Enabled switch | `toggleOutboundEnabled` | `PATCH {enabled}` | **Ignora** `!res.ok`; sin toast |

Backend PATCH/list/create de subscriptions en `webhooks_subscriptions_admin.go` **existe** y es coherente (partial `enabled` OK). No hay evidencia de “API ausente”.

### Hipótesis (orden)

1. **Menú Acciones parece muerto (clip / outside)**  
   - `PageStyles.astro`: `.g2-table-wrap--menus .g2-menu__panel { top:auto; bottom: calc(100% + 4px) }` → menú abre **hacia arriba**. Primeras filas / cerca del header pueden quedar **recortadas** (`g2-main` usa `overflow-x: clip`).  
   - Cada fila: `@click.outside="outboundActionMenu = ''"` (clear incondicional). Knowledge ya usa el patrón seguro `catalogMenu === id ? '' : catalogMenu`. Race multi-fila puede cerrar el menú al abrir.  
   - Inbound usa el mismo patrón — si inbound Acciones sí abre y outbound no, priorizar clip (posición tab / filas) o falta de chevron/feedback visual.

2. **“Controlar” = Test / toggle sin feedback**  
   Usuario pulsa Test o el switch → nada visible → “no funciona”. Código confirma: `testOutbound` no llama `gmToast`; toggle no chequea `res.ok`.

3. **Edit/save falla por validación** (menos probable si “action” = menú)  
   `ValidateTargetURL` / events / filter UUIDs — error solo en `outboundFormError` dentro del modal.

4. **Confusión inbound `action_type`**  
   Outbound no tiene Action type; solo events + filters. Si el usuario buscaba “action” en outbound form → gap de copy/producto, no bug de runtime.

### Dirección de fix (propuesta)

| P | Cambio |
|---|--------|
| P0 | Repro en prod: Acciones abre ¿sí/no? ¿clipped? Comparar inbound. |
| P0 | `@click.outside` como Knowledge: solo clear si `outboundActionMenu === row.id` (y mismo en inbound). |
| P0 | Menú: `overflow: visible` en cadena + abrir abajo si no hay espacio arriba (o portal). |
| P1 | `gmToast` success/error en Test / toggle / delete / rotate; `if (!res.ok)` + mensaje. |
| P1 | Outbound Acciones: chevron + `data-testid` parity inbound; E2E click Edit. |
| P2 | Copy: hint de que outbound se controla por Enabled + events (no “action type”). |

### Complejidad

`S` / ~40–120 (outside fix + toast + optional menu placement) / risk low / `webhooks.astro`, `webhooks.js`, `PageStyles` / verify: E2E outbound Acciones → Edit modal; toggle 403 shows toast; Test toast.

### Verificación pendiente

- Live click Acciones en prod/staging (esta sesión no pudo: `bare-compose-up` falló por `AI_MEMORY_ROOT_TOKEN`; computerUse spend limit).

---

## UAT-009 — Necesidad: crear Blue Agent + Red Agent (security pair)

| | |
|--|--|
| **Estado** | `discuss` / need |
| **Superficie** | Agents (seed / templates / demo) · prompts · tools · knowledge · run_budget |
| **Tipo** | Product need (no bug): dos agentes de seguridad complementarios |

### Apunte (usuario)

> Añadir a UAT una necesidad de crear los agentes de abajo  
> **Blue Agent** — Investiga detecciones, reconstruye el ataque, busca root cause y ayuda con forensics y respuesta.  
> **Red Agent** — Hace lo contrario: ataca continuamente tu propia infraestructura utilizando capacidades de IA actuales para encontrar los caminos que podría utilizar un atacante.  
> Ref: [How to Def… — YouTube](https://www.youtube.com/watch?v=PbD9pVXxsYM)  
> Idea clave: *Lo que ayer era seguro puede dejar de serlo simplemente porque hoy existe un modelo mejor.*

### Intención (para discusión)

| Agente | Rol | Orientación |
|--------|-----|-------------|
| **Blue** | Defense / IR | Detecciones → reconstrucción de ataque → root cause → forensics + respuesta |
| **Red** | Offense continuo (own infra) | Adversarial loop contra **nuestra** infra con modelos actuales; surface paths que un atacante usaría |

Tesis de producto: la superficie de ataque **deriva con el tiempo del modelo** (mejor LLM ⇒ nuevos caminos). Red no es “pentest one-shot”; es presión continua. Blue consume hallazgos / detecciones y cierra el loop.

### Qué documentar al diseñar (no implementar aún)

| Tema | Preguntas |
|------|-----------|
| Scope | ¿Templates en seed / catalog / solo docs? ¿Nombres fijos `Blue Agent` / `Red Agent`? |
| Tools | Blue: knowledge + graph + (¿logs/SIEM tools?) · Red: ¿sandbox-only / MCP allowlist / webhooks outbound? |
| Guardrails | Red: **solo own infra**, confirm destructive, `run_budget` bajo + tool_policy estricto, audit on |
| Knowledge | Playbooks IR / threat models / inventory; ¿shared KB o packs separados? |
| Coupling | ¿Red emite eventos → Blue? (webhooks outbound / agent channels) |
| Copy | System prompts EN (platform) + descripción ES/EN en UI; citar tesis “mejor modelo ⇒ obsolescencia de controles” |
| Ethics | Red nunca contra terceros; disclaimer en ficha agente |

### Dirección de entrega (cuando se apruebe)

1. Spec prompts + tool allowlists + budgets (ponytail: 2 agentes + 2 system prompts; no framework nuevo).  
2. Opcional: fixture seed / `make seed` demo.  
3. Docs: PRODUCT_MAP / GTM one-liner (Blue/Red pair).  
4. Feature surface checklist si se añade API/ops surface nueva (skill `gratiamesh-feature-surface`).

### Complejidad

`M–L` / ~200–600 (prompts + agent JSON/seed + tool wiring; más si hay loop Red→Blue) / risk **medium–high** (Red misuse) / `agents`, seed, docs / verify: Blue Try on sample detection; Red dry-run against lab target only; audit trail.

---

## UAT-010 — Necesidad: investigar model-router (+ fallback / smart routing) y agent-router

| | |
|--|--|
| **Estado** | `discuss` / investigate |
| **Superficie** | Models / LLMs · Bifrost gateway · Agents (supervisor) · Console UX · FinOps |
| **Tipo** | Product need: ¿gestión nativa en Gratia de routing de modelos (y quizá de agentes)? |

### Apunte (usuario)

> Añadir a UAT necesidad de investigar tener en Gratia una gestión de **model-router** y capacidades relacionadas: **fallback**, **smart routing**, … y **agent-router** tal vez.

### Qué hay hoy (baseline para la investigación)

| Capa | Hoy | Gap respecto a “model-router” |
|------|-----|-------------------------------|
| **LLM binding** | Agente apunta a **un** LLM (CRUD Models + Bifrost sync) | Sin primary/secondary, sin pool, sin policy por tarea |
| **Bifrost** | Gateway multi-provider, keys, deployments | Routing avanzado vive **en Bifrost** (o proveedor), no como ficha de 1ª clase en Console |
| **Fallback LLM** | Fallos → mensajes/HTTP (empty completion, upstream) | No hay failover automático a otro modelo configurado en Gratia |
| **Smart routing** | — | No hay router por coste / latencia / capability (vision, tools, context) / calidad |
| **Agent router** | `SupervisorGraph` routing decision (leaf vs tools / multi-agent path) | Router **interno** de grafo; no hay “Agent Router” gestionable (reglas, weights, A/B, escalation) en UI |

### Capacidades a investigar (checklist)

**Model-router**

| Capacidad | Pregunta |
|-----------|----------|
| Fallback chain | LLM A → B → C ante 429 / 5xx / timeout / empty |
| Smart routing | Por intent, tamaño contexto, modality, tool-need, SLA, coste |
| Affinity / sticky | Misma conversación → mismo modelo (o familia) |
| Load split | % tráfico entre modelos (canary / shadow) |
| Capability tags | `vision`, `tools`, `long-context`, `cheap` → matching |
| Observability | Qué modelo sirvió el turn; métricas fallback_hit / route_reason |
| Ownership | ¿Config en Gratia (JSONB + UI) o solo documentar Bifrost / OpenRouter? |

**Agent-router** (tal vez)

| Capacidad | Pregunta |
|-----------|----------|
| Entry router | Request → Blue vs Red vs general (rules / classifier LLM) |
| Escalation | Cheap leaf → specialist agent si confidence baja |
| vs Supervisor | ¿UI sobre el supervisor actual, o producto aparte? |
| Coupling | Model-router *dentro* de cada agente vs router *antes* del agente |

### Direcciones (para decidir después de investigar)

| Opción | Idea | Ponytail |
|--------|------|----------|
| **A. Bifrost-first** | Documentar + deep-link a Bifrost routing; Gratia solo muestra modelo efectivo | Más lazy; sin schema nuevo |
| **B. Thin Gratia policy** | `agents.model_policy` / `llms.router`: `{ primary, fallbacks[], rules[] }` aplicado en `llmgateway` / `agentrun` | Pequeño, auditable en Console |
| **C. Full router entity** | CRUD “Routers” + KPIs + gm_* + CLI | YAGNI hasta B demuestre demanda |
| **D. Agent-router** | Reglas/classifier → `agent_id`; reusar channels/webhooks | Solo si hay multi-agent demos reales (p.ej. Blue/Red UAT-009) |

### Dependencias / riesgos

- No duplicar lo que Bifrost ya hace bien (keys, providers).  
- FinOps: routing por coste necesita usage attribution clara por modelo efectivo.  
- Seguridad: Red/Blue (UAT-009) se benefician de router + budgets distintos.  
- Feature surface: si nace entidad/API nueva → checklist `gratiamesh-feature-surface`.

### Complejidad (investigación → prototipo)

Investigación: `S` / ~docs + spike.  
Prototipo B (fallback chain en agent): `M` / ~200–400 / risk medium / `llmgateway`, `agentrun`, agent edit UI / verify: kill primary → turn completa en fallback; Trace muestra `route_reason` + model id.

---

## UAT-011 — Necesidad: loop programado en el agente (cron + prompt) + control de flujo anti-solape → agente proactivo

| | |
|--|--|
| **Estado** | `discuss` / investigate |
| **Superficie** | Agent edit · `background_jobs` / worker ticker · Runs / Trace · (opcional) Channels |
| **Tipo** | Product opportunity: agente **proactivo** — loop cron + prompt **y** control de flujo para **no solapar** procesos entre ticks |

### Apunte (usuario)

> Añadir en UAT oportunidad de investigar posibilidad de controlar dentro de un agente un **loop programado con un prompt**, para que se ejecute a cada cron.  
> **También** el **control de flujo** para no solapar procesos entre loops — para volver: *“El verdadero agente es proactivo”*.

### Tesis de producto

> **El verdadero agente es proactivo.**

No espera solo al humano / webhook: inicia trabajo solo (schedule) y lo hace de forma **disciplinada** (un loop a la vez, sin pilas de runs solapados que queman tokens y confunden Trace).

### Intención

Operador configura en la ficha del agente algo como:

- **Cron** (o preset): p.ej. `*/15 * * * *` / cada hora  
- **Prompt** (user message o system overlay del tick)  
- **Enabled** on/off  
- **Overlap policy** (control de flujo): qué hacer si el tick anterior aún corre  

En cada tick el worker encola un **agent run** (mismo runtime que Try / channel) con ese prompt — sin humano en el loop. Casos: Red Agent continuo (UAT-009), health probes, digest, re-evaluación periódica.

### Control de flujo — no solapar loops (parte del need)

Sin esto, un cron agresivo + run largo = N procesos concurrentes del mismo agente → coste, race en tools/side-effects, Trace ilegible. **Investigar políticas:**

| Policy | Comportamiento al llegar un tick con run/job previo activo | Cuándo |
|--------|------------------------------------------------------------|--------|
| **`skip_if_running`** (default lean) | No encola; marca tick como skipped; métrica `scheduled_skip_overlap` | Default seguro |
| **`queue_one`** | Como máximo **1** run pendiente detrás del actual; ticks extra se descartan o coalescen | Backlog acotado |
| **`cancel_previous`** | Cancela/abort el run en curso y arranca el nuevo (HITL/park consciente) | Solo si el tick nuevo invalida el viejo |
| **`allow_parallel`** | N concurrentes (cap `max_parallel`) | YAGNI salvo demos explícitos |

**Mecanismo técnico a investigar (reutilizar, no inventar):**

- Lock por `agent_id` (+ `schedule_id` si multi-loop): fila `agent_schedule_leases` / advisory lock / “running job id” en JSONB.  
- Jobs: `SKIP LOCKED` ya existe; añadir **dedupe key** o “single-flight” antes de `Enqueue`.  
- UI: badge en Runs (`running` / `skipped_overlap`) + setting en Scheduled loop.  
- Safety: timeout de lease si el worker muere mid-run (reaper ya hay en jobs — alinear).

### Baseline hoy

| Mecanismo | Cron / schedule | Dispara agente con prompt libre? | Anti-solape |
|-----------|-----------------|----------------------------------|-------------|
| Knowledge `sync_schedule` | Sí (sync fuentes) | No — ingest/reindex | Por colección / job kind (parcial) |
| Eval suite `schedule_cron` | Presets día (`1d`…`30d`) | Eval run, no chat loop genérico | Suite-level next_run |
| Webhooks inbound | Event-driven | Sí, pero no cron nativo del agente | Rate limit; no “single flight” de agente |
| Agent editor | — | **No** schedule/loop UI | — |
| `background_jobs` + worker | SKIP LOCKED + tickers | Infra lista para `RunAgentScheduled` | Genérico; **no** policy por agente |

### Preguntas de diseño (investigación)

| Tema | Pregunta |
|------|----------|
| Modelo de datos | ¿`agents.schedule` JSONB (`cron`, `prompt`, `enabled`, `timezone`, `overlap_policy`) o tabla `agent_schedules`? |
| Prompt | ¿User message fijo, template con `{{now}}` / last_run, o override de system? |
| Sesión | ¿Nueva session cada tick, sticky session, o sin historial? |
| **Flujo / overlap** | Default `skip_if_running`; ¿exponer las 4 policies en UI o solo skip + queue_one? |
| Lease / stuck | ¿TTL lease = `run_budget` wall / job timeout; reaper libera? |
| Budget | Heredar `run_budget` + tope `max_scheduled_runs_per_day` (skipped no cuentan o sí — decidir) |
| Observability | Runs `trigger=schedule` + `schedule_outcome=ran\|skipped_overlap\|cancelled_prev`; Prom counters |
| UX | Sección “Scheduled loop” + overlap select; copy: proactivo ≠ spam concurrente |
| Safety | Confirm al enable; Red: own-infra; kill switch global pausa todos los schedules |

### Direcciones (ponytail)

| Opción | Idea |
|--------|------|
| **A. Thin** | Un schedule/agente: `cron` + `prompt` + `enabled` + **`overlap_policy=skip_if_running`**; job `AgentScheduledRun`; single-flight por `agent_id` |
| **B. Multi-loop** | N schedules + lock por `(agent_id, schedule_id)` | YAGNI hasta A |
| **C. External only** | Cron OS → webhook | Sin control de flujo nativo en ficha |

Preferir **A** (+ skip_if_running obligatorio en v1). Investigación valida overlap con webhooks + eval schedule + leases de jobs.

### Acoples

- UAT-009 Red: “ataca continuamente” **exige** anti-solape (si no, N red-runs en paralelo).  
- UAT-010: scheduled runs pueden usar model-router/fallback.  
- Feature surface si hay API/mutate nueva (audit, KPI, Prom, gm_*, CLI).  
- Framing GTM/docs: *proactivo* = schedule + flow control, no solo cron ciego.

### Complejidad

Investigación: `S`.  
Prototipo A: `M` / ~350–550 (JSONB + enqueue + **lease/single-flight** + worker + agent edit UI) / risk medium (cost runaway, stuck leases) / `agents`, `jobs`, edit.astro / verify: cron 1 min + run artificial lento → segundo tick **skipped**; Trace/Runs muestran outcome; disable → no nuevos; kill mid-run → lease liberada por reaper.

---

## Changelog del doc

| Fecha (Europe/Madrid) | Cambio |
|-----------------------|--------|
| 2026-11-23 | Alta UAT-001 (Knowledge unify + docs preview/size + naming) y UAT-002 (Datasources/Retrievers + source_type) |
| 2026-11-23 | Alta UAT-003 (Models Try UX + bug embed Try) y UAT-004 (Providers Test, Discovery, Direct URL) |
| 2026-11-23 | Alta UAT-005 (Agents list/Try/Channels/Save/latency; curl ch_* validado 200 en prod) |
| 2026-11-23 | Alta UAT-006 (Trace 0 ms bug, accordions, Try activity/citations, link Knowledge); nota tools Trace OK |
| 2026-11-23 | Alta UAT-007 (max tool rounds vs 76 tools: semántica round≠call + mensaje genérico) |
| 2026-11-23 | Alta UAT-008 (outbound Acciones / control: clip+outside+silent Test/toggle) |
| 2026-11-23 | Alta UAT-009 (need: Blue Agent + Red Agent security pair; tesis modelo→obsolescencia) |
| 2026-11-23 | Alta UAT-010 (investigate model-router + fallback/smart routing; maybe agent-router) |
| 2026-11-23 | Alta UAT-011 (investigate agent scheduled loop: cron + prompt inside agent) |
| 2026-11-23 | UAT-011+: control de flujo anti-solape + tesis “El verdadero agente es proactivo” |
| 2026-11-27 | UAT-001 done (`v0.18.0`); UAT-002 → investigación (Connections + Knowledge; Retrievers fuera/SQL real) |
| 2026-11-27 | UAT-004 done (`v0.18.1`): provider Test feedback + direct base_url + Catalog copy |
| 2026-11-27 | UAT-001 polish (`v0.18.3`): Agents-like TOC, docs-first, DI hidden on graph |
| 2026-11-27 | UAT-001 WordPress shell (`v0.18.5`): `g2-aedit` 2-col, side actions, open Settings/Docs |
