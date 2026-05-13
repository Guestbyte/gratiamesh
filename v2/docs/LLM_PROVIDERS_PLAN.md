# Plan: Gestión de Providers y LLMs en GratiaMesh v2
## GratiaMesh como Fuente de la Verdad

### Principio Arquitectónico

**GratiaMesh es la fuente única de verdad.** Todo se registra primero en PostgreSQL (`gratia.*`). El **Reconciler** empuja periódicamente a Bifrost. Bifrost nunca se toca directamente; solo consume lo que GratiaMesh le ordena.

```
┌──────────────┐     ┌──────────────────┐     ┌─────────────┐     ┌──────────────┐
│   Usuario    │────▶│  UI GratiaMesh   │────▶│  PostgreSQL │────▶│  Reconciler  │
└──────────────┘     └──────────────────┘     └─────────────┘     └──────┬───────┘
                                                                          │
                                                                          ▼
                                                                   ┌─────────────┐
                                                                   │   Bifrost   │
                                                                   │   Gateway   │
                                                                   └──────┬──────┘
                                                                          │
                                                                          ▼
                                                                   ┌─────────────┐
                                                                   │  Providers  │
                                                                   │    LLM      │
                                                                   └─────────────┘
```

### Modelo de Datos

#### Tabla `gratia.llms` — Modelos de lenguaje (fuente de verdad)

```sql
CREATE TABLE gratia.llms (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,  -- nombre lógico (ej: "gpt-4o")
    provider        TEXT NOT NULL,          -- provider canónico (openai, azure, anthropic, groq, gemini, ollama, litellm_proxy)
    model_name      TEXT NOT NULL,          -- identificador en el proveedor (gpt-4o, claude-3-opus)
    base_url        TEXT,                   -- URL base del endpoint
    api_key         TEXT,                   -- API key del proveedor
    enabled         BOOLEAN NOT NULL DEFAULT true,
    max_input_tokens INT,
    max_output_tokens INT,
    temperature     FLOAT DEFAULT 1.0,
    extra           JSONB,                  -- config adicional (api_version Azure, real_provider LiteLLM, etc.)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

#### Tabla `gratia.bifrost_sync_state` — Estado de sincronización

```sql
CREATE TABLE gratia.bifrost_sync_state (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type     TEXT NOT NULL,  -- 'provider', 'key'
    entity_id       UUID NOT NULL,  -- ID en gratia
    bifrost_name    TEXT,           -- Nombre asignado en Bifrost
    last_synced_at  TIMESTAMPTZ,
    sync_status     TEXT DEFAULT 'pending',  -- pending, synced, failed
    error_message   TEXT,
    UNIQUE(entity_type, entity_id)
);
```

### Flujo de Datos

```
1. Usuario crea/edita LLM en UI GratiaMesh
2. POST/PUT /api/v1/llm → INSERT/UPDATE gratia.llms
3. Reconciler (River job cada 5 min o manual):
   a. Lee gratia.llms donde updated_at > last_synced_at
   b. Construye payload Bifrost:
      - Provider: name=llm.provider, base_url=llm.base_url...
      - Key: id=llm.id, name=llm.name, value={api_key: llm.api_key}, models=[llm.model_name]
   c. POST/PUT a Bifrost API
   d. Actualiza bifrost_sync_state → synced
4. Chat completions usa Bifrost como gateway
```

### API Endpoints (GratiaMesh)

```
GET    /api/v1/llm                    # Listar LLMs (query: provider, enabled, search)
GET    /api/v1/llm/{id}               # Obtener LLM
POST   /api/v1/llm                    # Crear LLM
PUT    /api/v1/llm/{id}               # Actualizar LLM
DELETE /api/v1/llm/{id}               # Eliminar LLM (bloqueado si agentes lo usan)
PATCH  /api/v1/llm/{id}/enabled       # Activar/desactivar
POST   /api/v1/llm/test-connection    # Test de conexión (usa datos de BD, llama Bifrost)
GET    /api/v1/llm/{id}/topology      # Agentes que usan este LLM
POST   /api/v1/llm/import-sofia       # Importar JSON exportado de SofIA Admin
GET    /api/v1/llm/providers          # Catálogo de providers disponibles
GET    /api/v1/llm/sync-status        # Estado de sincronización con Bifrost
POST   /api/v1/llm/reconcile          # Forzar reconciliación manual
```

### UI Astro

```
┌──────────────────────────────────────────────────────┐
│ LLMs                    [Import] [New LLM]           │
├──────────────────────────────────────────────────────┤
│ Filters: [search___] [provider▼] [status▼] [Clear]   │
├──────────────────────────────────────────────────────┤
│ ☑ Status  Name        Provider   Model      Sync    │
│ ☑ Active  gpt-4o      openai     gpt-4o     ✅      │
│ ☑ Active  claude-3    anthropic  claude-3   ✅      │
│ ☐ Inact   gemini-pro  google     gemini-pro ⚠️      │
├──────────────────────────────────────────────────────┤
│ 2 selected: [Test] [Disable] [Delete]                │
└──────────────────────────────────────────────────────┘

Modal "New/Edit LLM":
┌─────────────────────────────────────────────────────┐
│ Name *: [my-gpt4o_______________________]          │
│ Provider *: [openai ▼]                              │
│   └─ hint: "OpenAI: set base_url for Azure proxy"  │
│ Model (provider id) *: [gpt-4o____________]         │
│ Base URL: [https://api.openai.com/v1______]         │
│ API Key: [sk-...__________________________]         │
│ ☑ Enabled                                           │
│                                                     │
│ ▼ Advanced settings                                 │
│   Max input tokens: [128000_______________]         │
│   Max output tokens: [4096________________]         │
│   Temperature: [0.7_______________________]         │
│   Extra (JSON): [{"api_version":"2024-02"}]        │
│                                                     │
│ [Cancel] [Test connection] [Save]                   │
└─────────────────────────────────────────────────────┘
```

### Catálogo de Providers

Definido en código (no en BD), similar a SofIA v1:

| Provider | Campos adicionales | Notas |
|----------|-------------------|-------|
| openai | base_url (opcional) | |
| azure | base_url (req), api_version en extra | |
| anthropic | | |
| groq | | |
| gemini | base_url (opcional) | |
| ollama | base_url (opcional), api_key (opcional, Bearer) | |
| litellm_proxy | base_url (req), real_provider en extra | |
| bedrock | | |

### Test de Conexión

Usa `/raw/v1/chat/completions` con el modelo especificado. Bifrost resuelve el provider y modelo. Devuelve `{success: true}` o `{success: false, error: "..."}`.

### Fases de Implementación

#### Fase 1: Schema + CRUD Backend (3 días)
- [ ] Migration goose: `gratia.llms`, `gratia.bifrost_sync_state`
- [ ] sqlc queries: CRUD completo
- [ ] Handlers: `/api/v1/llm/*`
- [ ] Validación: provider en catálogo, name único

#### Fase 2: Reconciler (2 días)
- [ ] Extender reconciler para empujar `gratia.llms` → Bifrost providers/keys
- [ ] Job River periódico
- [ ] Endpoint manual reconcile

#### Fase 3: UI Astro (3 días)
- [ ] Refactor `llms.astro`: tabla, filtros, bulk actions
- [ ] Modal crear/editar con campos dinámicos por provider
- [ ] Test connection integrado
- [ ] Indicador de sync status (✅/⚠️)

#### Fase 4: Import/Export + Chat (2 días)
- [ ] Import JSON SofIA Admin
- [ ] Export configuración
- [ ] Panel "Chat with model" en modal

**Total: 10 días**

### Ventajas de esta arquitectura

1. **Fuente única de verdad**: Todo vive en PostgreSQL gratia
2. **Desacoplamiento**: Bifrost puede cambiarse sin perder datos
3. **Audit trail**: Todos los cambios en GratiaMesh
4. **Offline-first**: GratiaMesh funciona sin Bifrost
5. **Backup simple**: pg_dump de una sola base

