# UAT fix notes (living)

Apuntes de pruebas manuales en GratiaMesh (p. ej. [https://gratiamesh.com](https://gratiamesh.com)).  
**No son fixes aplicados**: inventario + investigación para discutir e implementar punto a punto.

Estado: `open` · `discuss` · `deferred` · `done`  
Fecha de arranque: 2026-11-23 (Europe/Madrid).

Relacionado: [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md), [`FLOWS.md`](FLOWS.md) (tools/datasources), [`PRODUCT_MAP.md`](PRODUCT_MAP.md).

---

## Cómo usar este doc

1. Cada bloque = un apunte de UAT + hallazgos de código.
2. Al aplicar un fix: marcar `done`, link al commit, y no borrar el apunte (historial de decisión).
3. Nuevos apuntes: añadir al final con `### UAT-NNN` incremental.

---

## UAT-001 — Knowledge: unificar edit + ficha (estilo Agents)

| | |
|--|--|
| **Estado** | `discuss` |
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
| **Estado** | `discuss` |
| **Superficie** | Discover → Datasources · Data Retrievers |
| **Pregunta extra** | ¿Ya no hay `source_type` en knowledges? |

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

## Backlog de discusión (esta tanda)

- [ ] UAT-001 naming Knowledge vs Collection (A/B/C)
- [ ] UAT-001 layout: ¿página `edit` Agents-like + TOC, o tabs por `source_type`?
- [ ] UAT-001 preview docs: ¿solo `extracted_text`, o también PDF/imagen?
- [ ] UAT-001 Data Intelligence vs Graph nodes: ¿hide DI on graph? ¿glossary ≠ graph entities?
- [ ] UAT-002 simplificación Datasources/Retrievers (S1–S5)
- [ ] UAT-002 ¿Data Agents siguen siendo el “porqué” de datasources SQL?

---

## Changelog del doc

| Fecha (Europe/Madrid) | Cambio |
|-----------------------|--------|
| 2026-11-23 | Alta UAT-001 (Knowledge unify + docs preview/size + naming) y UAT-002 (Datasources/Retrievers + source_type) |
