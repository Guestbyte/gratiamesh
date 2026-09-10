# Plan: Versionado de Agents (Agent Versioning)

> Plan detallado para implementar versionado de agents en GratiaMesh, alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.4 y `TODO.md` (investigación #1).

**Estado:** investigación (jun 2026) · **Prioridad:** 🟡 Media · **Esfuerzo:** 2-3 semanas · **Target:** Q1 2027

---

## 1. Contexto y motivación

**Problema actual**: en `gratia.agents` cada agent es un único registro. Cuando un admin publica un cambio (system prompt, tools, RAG config), el cambio se aplica directamente y el historial se pierde. Esto tiene 3 consecuencias graves:

1. **Sin audit trail**: no se puede responder "¿qué configuración de agent respondió al usuario X el 2026-06-30 a las 14:23?". Compliance officer (SOC2/ISO27001) lo pide.
2. **Sin rollback rápido**: si publicas un prompt malo que rompe una integración crítica, volver a la versión anterior requiere editar JSON manualmente y redeploy. Minutos o horas, no segundos.
3. **Sin promotion flow**: no hay forma de hacer dev → staging → prod. El mismo registro se edita en producción.

**Comparativa con Dify**: Dify tiene "Version Control" (3 estados: Current Draft, Latest Version, Previous Versions) con name + release notes + restore, pero **solo en Chatflow/Workflow apps, no en agents**. Eso significa que GratiaMesh puede cubrir un gap que Dify ni cierra.

**Comparativa con código**: este feature es el equivalente Git del agent. `git commit` = publish; `git checkout` = restore; `git log` = history. Mismas primitivas.

---

## 2. Modelo de datos

### 2.1 Cambios al schema actual

**Tabla `agents` (existente)** — añadir columnas:

```sql
-- Migration 00030_agent_versioning.sql
ALTER TABLE gratia.agents
    ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'live',  -- 'draft' | 'live' | 'archived'
    ADD COLUMN draft_of UUID NULL REFERENCES gratia.agents(id) ON DELETE SET NULL,
    ADD COLUMN live_version_id UUID NULL,  -- FK a agent_versions (creado abajo)
    ADD COLUMN is_versioned BOOLEAN NOT NULL DEFAULT TRUE;

-- Index: lookup rápido del "live" agent
CREATE UNIQUE INDEX agents_one_live_per_root
    ON gratia.agents (COALESCE(draft_of, id))
    WHERE status = 'live';
```

**Tabla nueva `agent_versions`**:

```sql
CREATE TABLE gratia.agent_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    version_number INT NOT NULL,  -- 1, 2, 3, ... monotónico por agent_id
    name VARCHAR(255) NOT NULL,  -- "v1.0 initial" o "fix prompt 2026-07-15"
    release_notes TEXT NULL,
    config_snapshot JSONB NOT NULL,  -- copia completa de system_prompt, tools, rag_config, etc.
    is_auto_generated BOOLEAN NOT NULL DEFAULT FALSE,  -- true si fue auto-snapshot al cambiar draft
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID NOT NULL REFERENCES gratia.users(id),
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (agent_id, version_number)
);

CREATE INDEX agent_versions_agent_id_idx ON gratia.agent_versions (agent_id, version_number DESC);
CREATE INDEX agent_versions_created_at_idx ON gratia.agent_versions (created_at DESC);
```

**Tabla nueva `agent_runs_with_version`** (audit trail) — opcional pero recomendado:

```sql
CREATE TABLE gratia.agent_runs_with_version (
    run_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    version_id UUID NOT NULL REFERENCES gratia.agent_versions(id),
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NULL,
    PRIMARY KEY (run_id)
);

CREATE INDEX arwv_agent_id_idx ON gratia.agent_runs_with_version (agent_id);
CREATE INDEX arwv_version_id_idx ON gratia.agent_runs_with_version (version_id);
```

Esto permite: "muéstrame las 10 últimas ejecuciones de este agent y qué versión de config usó cada una". **Crítico para debugging y compliance.**

### 2.2 Invariantes del modelo

1. **Cada `agent` tiene exactamente un registro `live`** y opcionalmente un `draft` (su `draft_of` apunta al live).
2. **`version_number` es monotónico** por `agent_id` (no se reinicia).
3. **`is_archived = TRUE` en `agent_versions`** significa "no se puede restaurar, pero sí se puede ver históricamente".
4. **Al publicar un draft**, se crea automáticamente una `agent_versions` nueva (snapshot del `config_snapshot` del draft) y el `agents.live_version_id` se actualiza.
5. **NO se puede eliminar un agent que tenga `is_versioned = TRUE` con versiones publicadas** — soft-delete vía `status = 'archived'`.

---

## 3. API HTTP

### 3.1 Endpoints nuevos

| Método | Path | Descripción |
|--------|------|-------------|
| `GET` | `/api/v1/agents/{id}/versions` | Lista todas las versiones del agent (con paginación) |
| `GET` | `/api/v1/agents/{id}/versions/{version_number}` | Devuelve el `config_snapshot` de una versión específica |
| `POST` | `/api/v1/agents/{id}/publish` | Publica el draft: crea nueva versión, actualiza `live_version_id` |
| `POST` | `/api/v1/agents/{id}/restore/{version_number}` | Carga el `config_snapshot` de la versión al draft (overwrite) |
| `PATCH` | `/api/v1/agents/{id}/versions/{version_number}` | Edita `name` o `release_notes` (NO `config_snapshot`) |
| `DELETE` | `/api/v1/agents/{id}/versions/{version_number}` | Soft-delete: `is_archived = TRUE` |

### 3.2 Endpoints modificados

- `POST /api/v1/agents` — ahora crea agent con `status='live'` y `version_number=1` automático.
- `PATCH /api/v1/agents/{id}` — si `is_versioned=true`, modifica el `draft`. Si `is_versioned=false`, modifica el `live` directamente (legacy mode).
- `GET /api/v1/agents/{id}` — devuelve también `live_version_id` y `draft_id` (si existe).

### 3.3 Contrato de error

```json
// 409 si intentas publicar un agent sin draft
{
  "error": "no_draft_to_publish",
  "message": "Agent X has no draft. Use PATCH to create one, or publish from a version via /restore"
}

// 409 si intentas restaurar sobre un draft con cambios sin guardar
{
  "error": "draft_has_unsaved_changes",
  "message": "Current draft has unpublished changes. Confirm restore to overwrite them.",
  "confirmation_required": true
}

// 403 si intentas restaurar una versión archivada
{
  "error": "version_archived",
  "message": "Version 5 is archived. Unarchive first to restore."
}
```

---

## 4. UI (gratia-frontend)

### 4.1 Tabs en `/agents/{id}`

- **Current Draft** (default tab): editor del draft. Muestra "draft has unpublished changes" si difiere del live.
- **Live**: read-only view del live actual.
- **History**: tabla cronológica de versiones con name, release notes, created_by, created_at, action buttons (Restore, Edit name, Archive).
- **Settings**: `is_versioned`, auto-publish on save, etc.

### 4.2 Botón "Publish" en tab Draft

```
┌────────────────────────────────────────────┐
│  Publish Draft v3 → Live                   │
│  ─────────────────────────────────────     │
│  Changes since v2:                         │
│  + system_prompt: 234 chars added         │
│  + tools: 1 added (search_web)            │
│  ~ rag_mode: tool_only → always           │
│                                             │
│  Release notes (optional):                │
│  [ textarea 5 lines                  ]    │
│                                             │
│  [ Cancel ]           [ Publish v3 ]      │
└────────────────────────────────────────────┘
```

### 4.3 Botón "Restore" en tab History

```
┌────────────────────────────────────────────┐
│  Restore v2 → Draft                        │
│  ─────────────────────────────────────     │
│  This will OVERWRITE current draft:       │
│  + system_prompt: 156 chars (will be lost) │
│  + tools: 2 (will be lost)                │
│                                             │
│  Current draft will NOT be auto-saved.    │
│  Are you sure?                             │
│                                             │
│  [ Cancel ]           [ Restore ]         │
└────────────────────────────────────────────┘
```

### 4.4 Banner global en `/agents/{id}`

```
⚠️ Draft has 3 unpublished changes since v2 (live). [Publish v3] [Discard]
```

### 4.5 Detail en chat run

Cuando un chat usa un agent, la UI muestra al lado del nombre del agent:
```
Agent: customer-support [v2] (live)
```

Y clickable para ver la versión en el History.

---

## 5. Cambios al agent runtime

### 5.1 `agentrun.Run` debe registrar la versión

```go
// internal/agentrun/runner.go (modificar)
func (r *Runner) Run(ctx context.Context, agentID uuid.UUID, input RunInput) (*RunResult, error) {
    agent, err := r.repo.GetAgent(ctx, agentID)
    if err != nil { return nil, err }

    // Resolver versión a usar: si status='live', usar live_version_id
    // si hay un draft activo y user es admin, usar draft; si no, usar live
    versionID, config, err := r.resolveConfigForRun(ctx, agent, input.UserRole)
    if err != nil { return nil, err }

    // Registrar run con version_id
    defer func() {
        r.repo.RecordRunWithVersion(ctx, input.RunID, agentID, versionID)
    }()

    return r.executeWithConfig(ctx, config, input)
}
```

### 5.2 `resolveConfigForRun` — qué config usar

| Caso | Versión usada | Justificación |
|------|---------------|---------------|
| `is_versioned = false` (legacy) | `agents` row directo | Backwards compat |
| `is_versioned = true`, no draft | `live_version.config_snapshot` | Producción estable |
| `is_versioned = true`, draft existe, user es admin, run explícitamente "draft" | `draft.config_snapshot` | Testing del admin |
| `is_versioned = true`, draft existe, user NO es admin | `live_version.config_snapshot` | Los users ven siempre live |

### 5.3 Auto-snapshot en ciertos cambios

Algunos cambios estructurales (borrar una tool, cambiar el `rag_mode`) merecen auto-snapshot incluso sin publish explícito. Decisión: **NO** — el publish es siempre explícito. El draft puede tener cambios; el live solo cambia con publish.

Razón: si haces auto-snapshot, el "live" se confunde con "último cambio". El publish explícito es la disciplina que se necesita.

---

## 6. Métricas Prometheus

```
gratia_agent_versions_total{agent_id="..."}                       # counter: versiones creadas
gratia_agent_publishes_total{agent_id="..."}                      # counter: publish events
gratia_agent_restores_total{agent_id="..."}                       # counter: restore events
gratia_agent_runs_by_version{agent_id="...", version="vN"}       # counter: runs por versión
gratia_agent_draft_age_seconds{agent_id="..."}                    # gauge: segundos desde último cambio en draft
gratia_agent_live_version_number{agent_id="..."}                  # gauge: número de la versión live
gratia_agent_versions_archived{agent_id="..."}                    # gauge: cuántas versiones archivadas
```

---

## 7. Tests

### 7.1 Unit tests

- `agent_versions_test.go`: crear, listar, restaurar, archivar, invariants.
- `agent_publish_test.go`: flow completo draft → publish → live.
- `agent_restore_test.go`: confirma que restore copia correctamente el snapshot.

### 7.2 Integration tests (requieren DB)

- `TestPublishCreatesNewVersion`: publish crea nueva fila en `agent_versions` y actualiza `live_version_id`.
- `TestRunRecordsVersion`: cada run graba `agent_runs_with_version`.
- `TestRestoreOverwritesDraft`: restore con draft modificado → confirmación → overwrite.
- `TestCannotDeleteArchivedVersion`: archived versions quedan en DB.
- `TestDraftNotVisibleToNonAdmin`: non-admin queries al agent siempre ven live.

### 7.3 E2E (Playwright)

- `e2e/agent_versioning.spec.ts`: crear agent → editar draft → publish → editar de nuevo → publish v2 → restore v1 → confirmar chat usa v1.
- `e2e/agent_versioning_audit.spec.ts`: run un agent → query `/api/v1/agents/{id}/runs?since=...` → confirmar que devuelve `version_id` correcto.

---

## 8. Plan de implementación (3 semanas)

| Semana | Tarea | Commit |
|--------|-------|--------|
| 1 | Migración `00030_agent_versioning.sql` | `feat(db): agent versioning schema` |
| 1 | Modelo Go `AgentVersion` en `internal/db/` (regenerar sqlc) | `feat(db): sqlc types for agent_versions` |
| 1 | Repository: `InsertVersion`, `ListVersions`, `GetVersion`, `SoftDeleteVersion` | `feat(graphrepo): agent versions repo` |
| 2 | `internal/agentrun/runner.go`: `resolveConfigForRun` + `RecordRunWithVersion` | `feat(agentrun): version-aware runtime` |
| 2 | Handlers `internal/handlers/agents.go`: 6 nuevos endpoints | `feat(handlers): agent versioning API` |
| 2 | Tests unit + integration | `test: agent versioning tests` |
| 3 | UI `gratia-frontend/src/pages/agents/[id].astro`: tabs Draft/Live/History | `feat(frontend): agent versioning UI` |
| 3 | Banner de cambios no publicados + dialog Publish | `feat(frontend): publish dialog` |
| 3 | Dialog Restore + tests E2E | `test(e2e): agent versioning E2E` |
| 3 | Métricas Prometheus + docs (`docs/PLAN_AGENT_VERSIONING.md` ya escrito) | `feat(metrics): agent versioning metrics` |

**Entregable**: 1 PR `feat/agent-versioning` con 6-8 commits, 1500-2000 LOC, tests pasando.

---

## 9. Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|-----------|
| **Performance**: cada run añade 1 INSERT en `agent_runs_with_version` | La tabla es append-only y bien indexada. Si volumen es problema, partition por mes. |
| **Storage**: `config_snapshot` JSONB puede ser grande (1-10KB) por versión × N versiones × N agents | Política: archivar automáticamente versiones con `created_at < now() - interval '6 months'` Y `is_auto_generated = true`. Compression en PG (`jsonb_compress`) si necesario. |
| **Concurrent publish**: dos admins publican a la vez → race condition | `SELECT ... FOR UPDATE` en `agents WHERE id = ?` durante el publish. Si ya hay un publish en curso, devolver 409. |
| **Restore accidental con pérdida de trabajo** | El draft se archiva automáticamente antes del restore (snapshot a `agent_versions` con `name="auto-archive-before-restore-vN"`). Siempre puedes volver. |
| **Auditor pide "muéstrame TODOS los cambios en los últimos 12 meses"** | Tabla `agent_versions` es append-only. Query simple: `SELECT * FROM agent_versions WHERE agent_id = ? AND created_at > now() - interval '12 months' ORDER BY version_number`. |
| **Quitar el feature en el futuro** (rollback) | Las columnas en `agents` son nullable. Soft-drop: poner `is_versioned = false` en todos y dejar las tablas sin usar. |
| **Compliance officer pide firma digital de cada versión** | Out of scope V1. Si surge: añadir `signed_hash BYTEA` + `signed_at TIMESTAMPTZ` en `agent_versions` + integración con sigstore. |

---

## 10. Out of scope (explícito)

Lo que **NO** se hace en V1:

- Branching/merging estilo Git (draft branches paralelos). Demasiado complejo, no aporta para uso típico.
- Diff visual entre dos versiones. Se puede añadir en V2 con `jsondiffpatch`.
- Auto-rollback si error rate sube (necesita observability, fuera de scope).
- Firma criptográfica de versiones (ver §9).
- Versionado de `tools` o `knowledges` (solo agents en V1; las tools tienen su propio versionado via `tools.version`).
- Promotion dev → staging → prod (cada `agent_id` es único por entorno hoy; en V2 con workspaces explícitos se podría).

---

## 11. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.4 — análisis del Version Control de Dify.
- `docs/WORKFLOWS_SANDBOX_IMPLEMENTATION_PLAN.md` §2 — todo es una Tool (mismo principio: un solo registry).
- `docs/RAG_ARCHITECTURES_ANALYSIS.md` — otro caso de "cambios de config sin audit trail" (RAG config).
- `TODO.md` (investigación #1) — entrada actualizada con este plan.
- PRs relacionados: `feat/rag-fase2-adk-streaming` (introduce background_jobs y metrics), `feat/graph-fase4-text-extraction` (Fase 4 graph memory, similar patrón de versionado en `graph_config`).
