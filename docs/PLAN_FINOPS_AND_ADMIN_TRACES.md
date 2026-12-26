# Plan: FinOps real y trazas auditables (P0)

Estado de partida: `0.36.0` (`250c7c16`). Sin despliegue en esta entrega. Gratia sigue siendo un nodo dedicado por instalación.

## Estado actual verificado

- **`usage_log`** (00001, 00005, 00027, 00031, 00074): ya tiene `cost_estimate NUMERIC(20,10)`, pero la única consulta de inserción, `InsertUsageLog` (`queries/usage_log.sql`), no la rellena. No existen `run_id` ni `cost_center`.
- **Escritores de `usage_log`**:
  - `handlers.insertUsageLogWithAgent`: chat directo y chat de agentes (`/v1/chat/completions`), chat de sesión, ejecución síncrona de agente y `/v1/responses` (LLM y agente).
  - `evalrunner.recordEvalUsage` y `evalrunner.recordEvalUsageLLM`: evaluaciones.
  - Las ejecuciones asíncronas (`agentrun.ExecuteStoredRun`) y sus reanudaciones HITL (`ResumeAfterHITL`) **no escriben `usage_log`**. Son precisamente las únicas que persisten filas en `agent_runs`, que es lo que muestra Operate → Runs.
  - `/v1/responses` escribe `source` = `responses` / `responses_agent`, valores que `usage_log_source_check` rechaza; el error se ignora y esas filas se pierden.
  - Varias rutas de agentes guardan el nombre visible del LLM o del agente en `usage_log.model`, y `/v1/chat/completions` con agentes no guarda `llm_id`. El precio no puede buscarse solo por esa columna.
- **Lectores**: métricas y dashboard (`internal/metrics`, `handlers/dashboard.go`, `metrics_chat.go`), uso por LLM y por usuario, cuotas y alertas (`guardrails`, `alerts`), herramientas de plataforma, retención y vistas Grafana (00082). Prometheus no calcula coste por modelo.
- **Precios**: `app_settings.model_prices` (00099), USD por millón de tokens, editable solo por `GET/PUT /api/v1/app-settings/model-prices`; Settings → General y Quota no tienen editor. `costestimate.Estimate` (proyección) y `eval.UsageCostUSD` (evals, redondea a 3 decimales y admite fallback plano) duplican la fórmula.
- **Agentes**: `handlers/agents.go` crea y actualiza agentes; la UI es `agents/edit.astro` + `agent-edit-main.js`. Publicar o restaurar versiones no toca columnas ajenas a la configuración versionada.
- **Runs**: `GET /api/v1/agent-runs`, `/{id}` y `/{id}/trace` solo permiten ver los propios. El detalle y la traza devuelven 403 para runs ajenos (revela existencia), y el detalle deja pasar la lectura si no hay usuario válido en el contexto.
- **RBAC** (00071; 00080 añade roles heredados por grupos; migraciones posteriores solo añaden permisos):

| Rol | Propósito | `runs.read_all` |
|---|---|---|
| `superadmin` | Propietario de la instancia | Sí |
| `admin` | Administrador de plataforma | Sí |
| `developer` | Construye agentes, knowledge, tools y sandboxes | No |
| `analyst` | Consola de lectura para auditoría y métricas | No |
| `readonly` | Consola de solo lectura | No |
| `operator` | Usuario final, solo chat; `default_role` de OIDC | No |

No hay un rol dedicado de operaciones o auditoría. Las trazas contienen argumentos y resultados de herramientas, así que se aplica mínimo privilegio; un superadmin puede conceder el permiso a un rol personalizado.

## Migración `00138_finops_and_runs_read_all.sql`

- `agents.cost_center TEXT NOT NULL DEFAULT ''`: solo informativo para FinOps. **Nunca** se usa para RBAC ni seguridad.
- `usage_log.run_id UUID` nullable + índice parcial. Sin FK: las ejecuciones síncronas generan un `run_id` que no siempre persiste en `agent_runs`, y el historial de costes debe sobrevivir a la retención de runs.
- `usage_log.cost_center TEXT` nullable + índice parcial: copia del centro de coste del agente al ejecutar. Llamadas directas a LLM y agentes sin centro de coste quedan en `NULL`.
- Permiso `runs.read_all` (`assignable_to = 'user'`) para `superadmin` y `admin` de sistema.
- Ampliar `usage_log_source_check` con `responses` y `responses_agent`.
- Sin backfill: las filas históricas conservan `NULL`. La migración Down revierte columnas y permiso.

## Cálculo canónico de coste

`internal/costestimate` será la única fuente de búsqueda de precio y fórmula:
`(tokens_in × input_usd_per_million_tokens + tokens_out × output_usd_per_million_tokens) / 1.000.000`.

Orden de búsqueda: clave exacta `provider/model_name` (precio específico del proveedor) y después `model_name` exacto. Si el LLM no tiene `model_name`, se usa su nombre visible, como ya hace `llmgateway.EffectiveModelName`. Sin coincidencias parciales ni precios inventados. La proyección de agentes y las evaluaciones reutilizan estas funciones; las evaluaciones conservan su redondeo y su fallback existentes.

Un único escritor compartido enriquecerá todas las inserciones:
1. Resuelve el LLM por `llm_id` o, si falta, por el LLM del agente.
2. Calcula el coste; si falta el precio, es inválido o falla la lectura, guarda `NULL` y continúa.
3. Guarda `run_id` y el snapshot de `cost_center`. `agentrun.Run` captura ambos al iniciar la ejecución en el `UsageAccumulator` del contexto; el agente raíz imputa todo el run, sin doble conteo por subagentes. Si no hay captura, se usa el agente que registra el uso.
4. Las ejecuciones asíncronas y reanudaciones HITL registran su consumo con `source = 'agent'`.

## API

### Agentes
- Crear/actualizar aceptan `cost_center` opcional (se recorta; máximo 100 caracteres). En actualización, omitirlo conserva el valor y `""` lo borra.
- Las respuestas de agente devuelven `cost_center`.

### FinOps
- Nuevo `GET /api/v1/metrics/costs?days=7&cost_center=...`, protegido por `metrics.view` como el resto de métricas. `days`: 1–365, por defecto 7.
- Respuesta: `currency` (`USD`), `days`, `model_prices_configured`, `total` y desgloses `by_agent`, `by_user`, `by_model`, `by_cost_center` y `by_run` (los 50 runs más caros). Cada grupo: `key`, `label`, `requests`, `tokens_in`, `tokens_out`, `cost_estimate` (suma de costes conocidos o `null`) y `unpriced_requests`.
- `cost_center` filtra por el snapshot exacto.
- Los endpoints existentes conservan sus campos JSON.

### Runs
- Con `runs.read_all`: `GET /api/v1/agent-runs` lista todos; filtros opcionales `user_id`, `agent_id`, `cost_center` y `mine=true`. Puede leer cualquier run y traza.
- Sin el permiso (o si falla la comprobación): siempre `user_id = caller`. Pedir otro `user_id`, o un run/traza ajeno, devuelve 404 sin revelar existencia. Sin usuario autenticado válido: 401.
- Tokens con scopes restringidos y canales embebidos no obtienen acceso entre usuarios.
- Cada lectura de un run o traza de otro usuario registra `audit.Record` con acción `agent_run.read_other` o `agent_run.trace.read_other`, recurso `agent_run`, `run_id` y `target_user_id`, sin contenido de prompts ni respuestas. Leer un run propio no genera auditoría.
- El listado añade `user_id`, `user_email`, `cost_center`, `cost_estimate` y `unpriced_requests`; la respuesta indica `can_read_all`. El detalle y la traza añaden los mismos datos de coste.

## UI

- `agents/edit.astro`: campo opcional **Cost center**, marcado como solo para informes FinOps.
- `operate/metrics.astro`: sección de costes con total, selector de periodo, desglose por centro de coste / agente / usuario / modelo / run y filtro por centro de coste. Aviso si `model_prices` no está configurado o hay consumo sin precio.
- `operate/runs.astro` y `RunTraceDialog`: columna de coste; columna y filtros de usuario, agente y centro de coste para `runs.read_all`.

## Verificación

Tests Go de coste, precio ausente, snapshot tras cambiar el agente, desgloses y autorización con auditoría. `npm run build`, tests de frontend, sincronización de assets embebidos, `go vet ./...` y `go test ./...`. Mantener `VERSION` en `0.36.0` y añadir una sección Unreleased al changelog.

## Fuera de alcance

Backfill histórico, presupuestos por centro de coste, editor de precios en Settings, Workspaces y federación.
