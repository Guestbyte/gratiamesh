# Plan: Versionado de Agents (Auto-snapshot + Draft/Publish)

> Reescrito (2026-09-11) tras sesión de grill con el owner. Sustituye el diseño
> draft/live de jun 2026 (estilo Dify, ~2k LOC) por un modelo **ligero**, basado en
> el patrón ya probado de `sandbox_commands.source_versions` (migración 00049) y
> extendido con ciclo draft/publish. Requisito original del admin: *"si el admin
> cambia algún parámetro (cuota, nombre, system prompt…), se guarde el estado
> anterior en una versión; el admin recupera una determinada versión (creando otra
> nueva); esa versión estará vinculada a los Evals de alguna manera"*.

**Estado:** ✅ implementado (2026-09-11, migración 00095 aplicada; unit + DB tests verdes, E2E `e2e/console/agent-versions.spec.ts` 5/5) · **Complejidad:** L · **~LOC:** ~900 (SQL ~120, Go ~450, UI ~280, tests ~250) · **Riesgo:** medio · **Superficie:** `migrations/`, `queries/`, `internal/agentversions/` (nuevo), `internal/handlers/`, `internal/server/`, `internal/eval/`, `internal/evalrunner/`, `internal/eval/promptimprove/`, `gratia-frontend/src/pages/admin/build/agents/`, `public/lib/admin/`

**Notas de implementación (desviaciones menores del plan):**

- `UpdateAgentLiveConfig` usa `sqlc.narg` para `llm_id`/`temperature`/`reasoning_effort` y `COALESCE` para `context_policy`/`orchestration_config`: los agentes pueden no tener LLM y los raw JSON vacíos no deben machacar el valor live.
- El sello de versión en evals es doble: `BuildTargetSnapshot` incluye `target_agent_version` en el snapshot y `evalrunner.ExecuteRun` lo persiste en la columna `eval_runs.target_agent_version` (idempotente, un solo punto de cambio).
- Legacy rewrite (`agentversions.LegacyUpdate`) es best-effort sin tx explícita en el handler — el snapshot se reescribe tras el update exitoso; una fila de versión ausente es no-op.
- `promptimprove.Accept` registra versión `prompt_improve` best-effort (el prompt ya se aplicó; un fallo de versionado no deshace el accept).
- Restore de la versión ya-live devuelve 409 `already_live` (el rewrite legacy mantiene la live honesta; restaurarla sobre sí misma es no-op).

---

## 0. Decisiones de grill (resumen)

| # | Decisión | Elección |
|---|----------|----------|
| D1 | Alcance | **Mezcla**: auto-snapshot de live + ciclo Draft/Publish |
| D2 | Qué genera versión | **Solo publish y restore** (el draft no genera versiones) |
| D3 | Restore | **Aplica al live directamente** y archiva el live anterior como versión nueva (rollback 1-click, nunca destructivo) |
| D4 | Storage | **Tabla dedicada `agent_versions`** (sin límite de versiones) |
| D5 | Contenido del snapshot | **Config editable completa** (no avatar, no fila completa) |
| D6 | Cuota | **`token_quota` y `run_budget` incluidos** y restaurables (gobernanza versionada) |
| D7 | Vínculo con Evals | **Sello pasivo**: los eval runs registran la versión del agente usada → comparar scores entre versiones |
| D8 | Materialización del draft | **Columna JSONB `draft_config` en `agents`** (no fila separada) |
| D9 | Gate en publish | **Reutiliza hard gate existente** (`agents.eval_suite_id` + `app_settings.eval_hard_gate_enabled`); `force=true` auditado |
| D10 | Retención | **Sin límite** |
| D11 | UI | **Editor de agente** (`/admin/build/agents/edit`): sección "Versiones" + diff en publish + restore |
| D12 | Cobertura | **Todos los agentes desde el día 1**; v1 = creación; sin flag legacy |
| D13 | Numeración | **Estilo Git**: la versión marca el estado que **entra** en live (el live vigente siempre tiene número) |
| D14 | Avatar | Fuera del snapshot (cosmético) |

---

## 1. Modelo mental

- **Live**: fila `gratia.agents` tal cual hoy. El runtime (`agentrun`, chat, evals contra agente) **no cambia**.
- **Draft**: `agents.draft_config` JSONB. Copia editable; los usuarios del chat siguen en live. `NULL` = sin cambios pendientes (draft == live).
- **Versión**: fila en `agent_versions` que captura el **estado que entra en live** (convención Git, D13). El live actual siempre tiene un `version_number` que se puede citar en evals.

### Operaciones y su efecto

| Operación | Efecto sobre versiones | Efecto en live |
|-----------|------------------------|----------------|
| Crear agente | Crea **v1** (snapshot del estado inicial) | Fila nueva |
| Editar draft (`PATCH` con `apply=false` o default en editor) | Ninguna (solo guarda `draft_config`) | Ninguna |
| **Publish** | Crea **vN+1** (snapshot del draft publicado) | Live ← draft; `draft_config = NULL` |
| **Restore vM** | Crea **vN+1** (snapshot = estado de vM) | Live ← contenido de vM; draft descartado (reset a == live) |
| Actualizar agente directo (API/CLI/assistant) | Sin versión nueva **pero actualiza el snapshot del live vigente** (§5.2) | Cambia (compatibilidad total con hoy) |

> El único caso sin rastro de versión es el update directo legacy (assistant/tools
> platform, prompt-improve accept), y se resuelve actualizando el snapshot de la
> versión vigente (ver §5). Nadie pierde trazabilidad.

---

## 2. Migración (00095_agent_versioning.sql)

```sql
-- +goose Up
-- +goose StatementBegin
-- Agent versioning (auto-snapshot live + draft/publish). See docs/PLAN_AGENT_VERSIONING.md.

CREATE TABLE IF NOT EXISTS gratia.agent_versions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id        UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    version_number  INT NOT NULL,
    config_snapshot JSONB NOT NULL,
    source          VARCHAR(16) NOT NULL DEFAULT 'publish'
                    CHECK (source IN ('publish', 'restore', 'create')),
    notes           TEXT,
    created_by      UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT agent_versions_agent_version_unique UNIQUE (agent_id, version_number)
);

CREATE INDEX IF NOT EXISTS agent_versions_agent_created_idx
    ON gratia.agent_versions (agent_id, version_number DESC);

COMMENT ON TABLE gratia.agent_versions IS
    'Immutable agent config snapshots (entering-live convention): create=v1, publish/restore archive+create next.';

-- Draft: JSONB en la misma fila (espíritu sandbox source_versions, sin fila separada).
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS draft_config JSONB,
    ADD COLUMN IF NOT EXISTS draft_saved_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS draft_saved_by UUID REFERENCES gratia.users(id) ON DELETE SET NULL;

COMMENT ON COLUMN gratia.agents.draft_config IS
    'Pending draft config (same shape as agent_versions.config_snapshot). NULL = draft == live.';

-- Live vigente siempre tiene versión (convención entering-live).
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS live_version_number INT NOT NULL DEFAULT 1;

-- Sello eval: qué versión de agente sirvió cada run.
ALTER TABLE gratia.eval_runs
    ADD COLUMN IF NOT EXISTS target_agent_version INT;

COMMENT ON COLUMN gratia.eval_runs.target_agent_version IS
    'Agent live_version_number at run time (null for llm targets / legacy rows).';

-- Backfill: v1 para agentes existentes (snapshot de su config actual, source=create).
INSERT INTO gratia.agent_versions (agent_id, version_number, config_snapshot, source, created_at)
SELECT a.id, 1,
       jsonb_build_object(
         'name', a.name, 'description', a.description, 'system_prompt', a.system_prompt,
         'llm_id', a.llm_id, 'temperature', a.temperature, 'enabled', a.enabled,
         'knowledge_ids', to_jsonb(a.knowledge_ids), 'chat_memory_limit', a.chat_memory_limit,
         'token_quota', a.token_quota, 'run_budget', a.run_budget,
         'require_rag_citation', a.require_rag_citation, 'reasoning_effort', a.reasoning_effort,
         'context_policy', a.context_policy, 'orchestration_config', a.orchestration_config
       ),
       'create', a.created_at
FROM gratia.agents a
WHERE NOT EXISTS (SELECT 1 FROM gratia.agent_versions v WHERE v.agent_id = a.id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.eval_runs DROP COLUMN IF EXISTS target_agent_version;
ALTER TABLE gratia.agents
    DROP COLUMN IF EXISTS live_version_number,
    DROP COLUMN IF EXISTS draft_saved_by,
    DROP COLUMN IF EXISTS draft_saved_at,
    DROP COLUMN IF EXISTS draft_config;
DROP TABLE IF EXISTS gratia.agent_versions;
-- +goose StatementEnd
```

---

## 3. `internal/agentversions/` (paquete de dominio nuevo)

Lógica pura, testeable sin HTTP/DB (regla `.cursor/rules/go-structure.mdc`).

### 3.1 Shape del snapshot

```go
// Snapshot captures the versionable agent config (D5: editable config only).
// JSON shape shared by agent_versions.config_snapshot and agents.draft_config.
type Snapshot struct {
    Name                string           `json:"name"`
    Description         *string          `json:"description,omitempty"`
    SystemPrompt        *string          `json:"system_prompt,omitempty"`
    LLMID               *uuid.UUID       `json:"llm_id,omitempty"`
    Temperature         *float64         `json:"temperature,omitempty"`
    Enabled             *bool            `json:"enabled,omitempty"`
    KnowledgeIDs        []uuid.UUID      `json:"knowledge_ids,omitempty"`
    ChatMemoryLimit     int              `json:"chat_memory_limit"`
    TokenQuota          json.RawMessage  `json:"token_quota,omitempty"`   // D6: versionado
    RunBudget           json.RawMessage  `json:"run_budget,omitempty"`    // D6: versionado
    RequireRagCitation  *bool            `json:"require_rag_citation,omitempty"`
    ReasoningEffort     *string          `json:"reasoning_effort,omitempty"`
    ContextPolicy       json.RawMessage  `json:"context_policy,omitempty"`
    OrchestrationConfig json.RawMessage  `json:"orchestration_config,omitempty"`
}
```

Helpers: `SnapshotFromAgent(db.GratiaAgent) Snapshot` y `ApplySnapshot(agent, snap)` (asigna solo campos versionables; avatar/indicator/agent_type/eval_suite_id quedan intactos). `agent_type` queda fuera del snapshot: cambiarlo es estructura, no versión de comportamiento — el plan original ya lo excluía (`is_versioned` solo cubría config de comportamiento).

### 3.2 Compare (diff para publish/restore UI)

`Diff(from, to Snapshot) []FieldChange` — lista de `{field, from, to}` sobre los campos escalares y booleanos; para JSONB (`context_policy`, `orchestration_config`, cuotas) compara igualdad profunda y reporta "changed". Sin librería externa.

### 3.3 Versionado transaccional

```go
// Publish: tx { lock agents row; snapshot live actual → agent_versions? NO:
// entering-live ⇒ version_number = agents.live_version_number + 1,
// config_snapshot = SnapshotFromDraft; UPDATE agents SET ... = draft, live_version_number+1, draft NULL }
func Publish(ctx, tx, agentID, notes, createdBy) (db.GratiaAgent, error)

// Restore: igual, pero config_snapshot sale de agent_versions[version_number=versionM].
// El live actual NO se archiva: la convención entering-live no duplica estados.
func Restore(ctx, tx, agentID, versionNumber, createdBy) (db.GratiaAgent, error)
```

> Nota de diseño (D13 entering-live): **no** se archiva el live saliente, porque el
> live saliente **ya es** la versión `live_version_number` vigente. Un restore de v2
> sobre live v5 produce v6 == contenido de v2, y el historial conserva v1..v5 completo.
> Unicamente el update directo legacy (§5) reescribe el snapshot de la versión vigente.

---

## 4. API HTTP

Todos bajo `eval.manage`-style perms existentes (`agents.write` / `agents.quota` según el campo; el editor actual ya aplica RBAC por permiso).

| Método | Path | Qué hace |
|--------|------|----------|
| `PATCH` | `/api/v1/agents/{id}` | Si body trae `draft=true` → guarda en `draft_config` (sin tocar live). Sin `draft=true` → update live directo (compat). |
| `GET` | `/api/v1/agents/{id}/versions` | Lista versiones (id, version_number, source, notes, created_by, created_at, summary). |
| `GET` | `/api/v1/agents/{id}/versions/{version_number}` | Detalle: `config_snapshot` completo. |
| `POST` | `/api/v1/agents/{id}/publish` | Draft → live. Body: `{notes?, force?}`. Crea vN+1. 409 si draft == live (`code:"no_pending_draft"`). Hard gate: 409 `{code:"eval_hard_gate", eval_warning}` si suite falla; `force=true` auditado (patrón prompt-improve accept 00079). |
| `POST` | `/api/v1/agents/{id}/restore/{version_number}` | vM → live (crea vN+1). 409 si `version_number == live_version_number` (`already_live`). Hard gate idem publish. |

**Mutaciones que deben respetar el draft:**
- `handlers/agents.go` `UpdateAgent` (live directo, y nuevo branch draft).
- `internal/tools/platform/manage_agents.go` `actionUpdateAgent` (assistant): opera sobre live directo, registra en audit log como hoy.
- `internal/eval/promptimprove/accept.go:116` usa `UpdateAgentSystemPrompt`: al aceptar, **publica**: system_prompt del live cambia y `live_version_number` += 1 (vN+1 con `source='publish'`, notes `"prompt-improve accept"`). El hard gate ya se evalúa en el accept — no duplicar.

**No versionan** (no tocan config versionable): avatar (`agent_avatar.go`), `enabled` toggle rápido (queda dentro del snapshot vigente como cualquier update legacy, §5), bindings de catálogo (`UpdateAgentCatalogBindings`).

---

## 5. Rutas de mutación sin draft (update legacy)

`UpdateAgent` directo (API, assistant, prompt-improve) muta el live sin crear versión
acordado (D2). Para que el sello eval no mienta ("run servido por v3" con config que ya
no es v3):

- `UpdateAgent` directo recalcula `config_snapshot` de la versión vigente
  (`live_version_number`) y lo reescribe: **la versión vigente es mutable-última**.
- Publica/restore **nunca** reescriben versiones previas (inmutables).

Alternativa descartada: crear versión en cada update directo (histórico ruidoso) y
dejar snapshot obsoleto (sello eval incorrecto).

---

## 6. Vínculo con Evals (D7: sello pasivo)

1. **Sello en runs**: cuando una suite `target_kind='agent'` corre, el runner escribe
   `eval_runs.target_agent_version = agents.live_version_number` en creación del run.
   Aparece en `/api/v1/eval/runs/{id}` y en la UI de runs (badge "agente v3").
2. **Comparación entre versiones**: `GET /api/v1/agents/{id}/versions` devuelve para cada
   versión: `first_seen_at`/`last_seen_at` (min/max `created_at` de eval runs con ese
   `target_agent_version`) + `avg_pass_rate` (agregado de `summary` de esos runs).
   Consulta en `queries/eval_versions.sql` con JOIN/GROUP BY; en la UI, columna "Evals"
   por versión: `N runs · X% pass`.
3. **target_snapshot**: se añade `agent_version` a `BuildTargetSnapshot`
   (`internal/eval/snapshot.go`) para que el JSON de cada run sea auto-descriptivo.
4. **Out of scope del sello**: pin de versión por suite, gate de publish por versión
   (el gate existente por suite ya cubre publish, D9), comparación A/B automática.

---

## 7. UI (`/admin/build/agents/edit`)

Extensión de la página dedicada 2-col existente (`agent-edit.js`):

- **Barra superior**: estado `Live vN` + badge `Draft pendiente` (si `draft_config != NULL`).
- **Editar**: por defecto edita el draft (si no existe, se inicializa desde live al primer cambio). Botones: `Guardar draft`, `Publicar`, `Descartar draft`.
- **Publicar** (dialog `window.gmConfirm` extendido): diff de campos desde live (helper §3.2), textarea opcional de notas, aviso del hard gate si aplica. On success: toast + reload.
- **Descartar draft**: `gmConfirm` danger.
- **Sección Versiones** (col derecha o tab): lista newest-first `vN · source · fecha · autor · notas · evals (N runs · X%)`, acciones por fila: `Restaurar` (dialog con diff vM → live actual + aviso gate; on success crea vN+1), `Ver snapshot` (read-only dialog JSON/campos). Sin edición de versiones, sin delete (inmutables, D10).
- **i18n**: claves `agents.versioning.*` en `i18n-en.json`/`i18n-es.json`.

---

## 8. Tests

| Nivel | Qué | Dónde |
|-------|-----|-------|
| Unit | `Diff` (add/change/remove por campo, JSONB igualdad profunda), `SnapshotFromAgent/ApplySnapshot` (round-trip, campos fuera de snapshot intactos) | `internal/agentversions/*_test.go` |
| Unit | Append/update de snapshot legacy (§5) | mismo paquete |
| Integration (DB) | `TestPublishCreatesNextVersion` (UNIQUE(agent,version) + entering-live), `TestRestoreCreatesNextVersionWithOldContent`, `TestBackfillV1`, `TestUpdateLegacyRewritesCurrentSnapshot`, `TestDraftRoundtrip` | `internal/agentversions/integration_test.go` (DATABASE_URL pattern existente) |
| Gate | `TestPublishHardGate` (suite fail → 409 + force ok) | handler test |
| Handler | draft save vs live update, 409 `no_pending_draft` / `already_live` | `handlers/agents_versioning_test.go` |
| E2E | `e2e/console/agent-versions.spec.ts`: editar draft → publish → badge v2 → restore v1 → gmConfirm `#app-confirm-ok` → live muestra v1 de nuevo (v3) | Playwright |

Regresión crítica: `make test` verde (agents CRUD existente), boundary `internal/agents/*` intacto (el paquete nuevo NO lo importa), `make frontend-embed` tras tocar UI.

---

## 9. Estimación (matriz del repo, sin tiempo)

`Ítem — Complejidad / ~LOC / riesgo / superficie / verificación`

- Migración 00095 + backfill — `M` / ~120 SQL / medio / `migrations/` / `make sqlc-generate` + test backfill
- Paquete `internal/agentversions/` (Snapshot, Diff, Publish/Restore, legacy-rewrite) — `M` / ~350 Go / medio / nuevo paquete + `queries/agents_versions.sql` / `make test`
- Wire en handlers + routes + OpenAPI — `M` / ~250 Go / medio / `handlers/`, `server/routes_agents.go` / tests handler + `make lint`
- Sello eval (`target_agent_version` + `BuildTargetSnapshot`) — `S` / ~60 Go / bajo / `internal/eval/`, `queries/eval_runs.sql` / test runner
- UI editor (draft/publish/restore/versiones + evals) — `M` / ~230 UI / medio / `src/pages/admin/build/agents/edit.astro`, `public/lib/admin/agent-edit.js`, i18n / `make frontend-embed` + E2E `agent-versions.spec.ts`
- prompt-improve accept → publish — `S` / ~30 Go / bajo / `internal/eval/promptimprove/accept.go` / test existente ajustado

**Total: L / ~1k LOC neto / riesgo medio** (regresión en UpdateAgent + flujo de agentes en chat).

---

## 10. Out of scope

- Draft/publish para LLMs, tools, datasources (solo agentes; extensible después).
- Comparación A/B automática entre versiones, auto-rollback.
- Firma criptográfica de versiones.
- Diff visual rich-text (JSON/diff textual básico en dialog).
- Branching/merging, promotion dev→staging→prod.
- Archivado por antigüedad (D10: sin límite; revisable si la tabla crece).
- Preview de draft en chat end-user (los usuarios siempre ven live; el admin valida vía evals contra draft — fase 2 si se pide).

---

## 11. Fases de implementación

1. **F1 — Schema + dominio**: migración, sqlc, `internal/agentversions/` + tests. Verificación: `make test` + backfill v1 presente.
2. **F2 — API**: handlers publish/restore/versions + draft en PATCH + hard gate + assistant/legacy rewrite + prompt-improve accept. Verificación: tests handler + `make test`.
3. **F3 — Sello eval**: `target_agent_version` en runner + agregados en listado de versiones. Verificación: run de suite muestra badge.
4. **F4 — UI + E2E**: editor draft/publish/restore + sección versiones + i18n + `agent-versions.spec.ts`. Verificación: `make frontend-embed test-e2e-targeted E2E_ARGS='e2e/console/agent-versions.spec.ts'`.

---

## 12. Referencias

- Patrón sandbox: `migrations/00049_sandbox_command_source_versions.sql`, `internal/handlers/sandbox_command_versions.go`, `public/lib/admin/sandboxes.js:580` (recover con `gmConfirm`).
- Hard gate existente: `internal/eval/hard_gate.go`, `handlers/agents.go:173`, `migrations/00076_eval_hard_gate.sql`, override auditado `migrations/00079_eval_prompt_accept_hard_gate_override.sql`.
- Sello preexistente: `internal/eval/snapshot.go` (`BuildTargetSnapshot`, `SystemPromptFromSnapshot`).
- Mutaciones de agentes a respetar: `handlers/agents.go:147` (`UpdateAgent`), `internal/tools/platform/manage_agents.go:110`, `internal/eval/promptimprove/accept.go:116`.
- Histórico: análisis Dify §11.4 (`DIFY_VS_GRATIAMESH_ANALYSIS.md`) y diseño draft/live original (jun 2026) — sustituidos por este plan; los primitivos Git (commit=publish, checkout=restore) siguen siendo la metáfora válida.