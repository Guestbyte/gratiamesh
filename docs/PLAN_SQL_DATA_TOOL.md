# Plan unificado: Connections → Data Products SQL / SQL directo → Agentes

> Estado: **propuesta para revisión de Fernando**. No implementado.
> Base inspeccionada: `main` en `035dd7ae` (v0.32.1).
> Decisiones de Fernando incorporadas:
> - El vínculo gobernado de una Connection con un agente es un **Data Product**; se pueden crear DP desde el schema de una Connection y generar candidatos.
> - Debe seguir siendo posible una **tool que ejecute SQL directamente contra una Connection** desde el agente, sin DP.
> - Planificar **trazas**, **rate limit**, **límite de payload** y analizar la **UX**: qué se configura y en qué pantalla/ficha.
> - Allowlist de `schemas` obligatoria en el modo directo.
> - Retirada de `data_agents` (Fase 6) aprobada.
> Decisiones aprobadas por Fernando:
> 1. Modo B se vincula en `agents.context_policy.sql_connections`.
> 2. Modo B hereda PII/RLS del DP SQL certificado de la tabla; heurística PII activada por defecto para tablas sin DP.
> 3. Modo A: un DP por tabla/vista.
> Criterio: Ponytail — mínimo código, reutilizar lo existente.

## 1. Visión y norte funcional

Dos modos que conviven sobre **un solo motor SQL** (validador, ejecución read-only, límites, trazas):

```
Modo A (gobernado, recomendado)
Connection ─discover-data-products─▶ DP candidatos (in_review) ─Certify─▶ DP production ─agents.data_product_ids─▶ query_data_products

Modo B (directo, sin DP)
Connection ─agents.context_policy.sql_connections[{datasource_id, schemas[obligatorio], tables?}]─▶ inspect_sql_schema + query_sql_connection
```

- **Un solo tipo de agente.** Desaparece el Data Agent.
- **0 duplicación de datos.** Ambos modos consultan la Connection en vivo, en solo lectura.
- **Modo A** hereda la gobernanza de los DP: certificación, Glosario, PII por columna, RLS por fila, ACL, política de consumo.
- **Modo B** es para exploración, laboratorio o datos sin PII: solo lectura, allowlist de schemas obligatoria, límites y trazas; sin certificación ni RLS por DP.

## 2. Estado real del código hoy

### 2.1 `data_agents` es un esqueleto
- `Answer()` ignora la pregunta y ejecuta siempre `SELECT * FROM data LIMIT N`.
- `handlers.DataAgentRegistry` no se asigna fuera de tests → `/ask` responde 503.
- DuckDB solo compila con `-tags duckdb`; las imágenes usan `-tags api`/`-tags worker`.
- Sin backend Postgres; `source_type` solo `parquet|csv|knowledge`.
- Reutilizable: `validator.go` (solo SELECT, sentencia única, palabras y funciones externas bloqueadas, LIMIT). Hoy rechaza `schema.tabla`, JOIN y subconsultas.

### 2.2 Data Products
- `data_products.source_type` ya admite `'sql_query'` (`00047`) y hay `source_config JSONB`. Hoy se escribe siempre `knowledge`.
- `status` incluye `in_review` (candidato) y `rejected`; `product_key` + `pending_fields` (`00129`).
- `attribute_schema.fields[]`: `name, type, description, pii_handling, glossary_term, ref`.
- PII: `pii_registry` (por DP y columna, `handling`, `unmask_groups`) + `attribute_schema`. RLS: `data_product_row_rules` (`00134`). **No existen columnas `pii_config`/`rls_config`.**
- Consumo: `consumption_policy` + `validation_status` (`00130`).
- Candidatos actuales: Data Intelligence desde Knowledge (`discovery/promote.go`, estado `in_review`).

### 2.3 Agentes: dónde cabe el binding del Modo B
Columnas de `gratia.agents` relevantes: `knowledge_ids`, `data_product_ids`, `glossary_ids`, `context_policy JSONB`, `run_budget JSONB`, `tool_policy`, `tool_hitl`, `pii_policy` (`allow|deny`, hoy solo mira Knowledge), `draft_config`.
- **No existe `data_source_ids` ni `tool_config` en `agents`.** `tool_config` solo aparece como tipo de secreto en Vault (`00128`).
- `agent_tools` vincula filas de `tools`; `tool_type='sql'` existe pero `BuildToolset` lo descarta.
- `context_policy` ya guarda configuración por agente (`max_tool_result_chars`, `progress_narration`…) y **sí entra en `agentversions`**. `data_product_ids` está excluido del versionado (test `agentversions_test.go`).

**Conclusión: Modo B cabe en `agents.context_policy` → 0 migraciones.**

### 2.4 Trazas, auditoría y métricas
- `gratia.agent_run_traces` (`00098`): un JSONB por run, máximo 64 KB. Guarda `tools` (`ToolExecutionHit`: `name, args, result, latency_ms, backend, tool_type…`), `execution_steps`, citas. Límites: 50 tools, 2048 caracteres por texto, 80 pasos. `redactTraceText` oculta claves sensibles y tokens Bearer.
- `execution_steps` también se guarda en metadata del mensaje (pasos y narración visibles en chat/Try).
- `gratia.tool_invocations` (`00041`): `agent_id, run_id, tool_name, tool_type, args_hash, latency_ms, ok, error_code`. Lo escriben MCP, platform y web_search; **no** las tools de catálogo/records.
- `gratia.audit_events` (`00051`): auditoría CRUD/ops con `detail JSONB`.
- UI: `components/admin/RunTraceDialog.astro` (timeline de pasos + tarjetas de tool con Arguments/Result), usado en `operate/runs.astro` y en el editor de agente.
- Métricas Prometheus existentes por dominio (`metrics/prometheus_data_products.go`, `prometheus_ratelimit.go`).

### 2.5 Límites existentes
- `context_policy.max_tool_result_chars` (defecto 4000) trunca cualquier resultado de tool antes de dárselo al LLM (`supervisor_leaf.go`), con métrica de truncados.
- `run_budget.max_tool_rounds` limita rondas de tools por run (defecto 10 iteraciones).
- Rate limit HTTP global en `middleware/dynamic_ratelimit.go` (ventana deslizante en memoria, `RateLimiter`, configurable en `app_settings`). No hay límite por tool ni por datasource.
- Pool interno de Gratia: `GRATIA_DB_POOL_MAX_CONNS`. No hay pools hacia Connections externas (solo el Probe abre y cierra).
- Probe Postgres: pgx, dialer SSRF, `default_transaction_read_only=on`, `statement_timeout=5000ms`.

## 3. Modelo de datos (0 migraciones)

### 3.1 Modo A — DP SQL
| Campo | Valor |
|---|---|
| `source_type` | `'sql_query'` |
| `source_config` | `{"datasource_id":"<uuid>","schema":"meridian","relation":"claims","relation_kind":"table"}` (+ `depends_on` para vistas) |
| `kind` / `status` | `tabular` / `in_review` → `production` |
| `product_key` | `sql:<datasource_id>:<schema>.<relation>` |
| `attribute_schema` | columnas, tipos, PK, comentarios, `ref` (FK), `pii_handling` sugerido |
| `records_enabled` | `false` |

Binding: `agents.data_product_ids` (existente).

### 3.2 Modo B — SQL directo
Dentro de `agents.context_policy`:

```json
{
  "sql_connections": [
    {
      "datasource_id": "<uuid>",
      "schemas": ["meridian"],
      "tables": [],
      "statement_timeout_ms": 5000,
      "max_rows": 100,
      "max_response_bytes": 16000,
      "rate_per_min": 20
    }
  ]
}
```

- `schemas` **obligatorio y no vacío**. `tables` opcional (si viene, restringe más).
- Overrides por agente opcionales; nunca pueden superar los topes de la Connection ni del servidor.
- Hay que añadir el campo al struct `contextpolicy.Policy` (igual que se hizo con `progress_narration`) para que no se pierda al guardar.

### 3.3 Límites por Connection
En `datasources.config` (JSONB público, sin secretos), clave `sql_access`:

```json
{
  "sql_access": {
    "enabled": true,
    "allowed_schemas": ["meridian"],
    "statement_timeout_ms": 5000,
    "connect_timeout_ms": 3000,
    "lock_timeout_ms": 1000,
    "max_rows": 100,
    "max_response_bytes": 16000,
    "max_cell_chars": 500,
    "rate_per_min": 60,
    "max_concurrent": 4,
    "heuristic_pii": true
  }
}
```

`allowed_schemas` de la Connection es el techo: los schemas del Modo B y de la generación de candidatos deben estar dentro. Si está vacío, la Connection no se puede usar para SQL de agentes.

## 4. Generación de DP candidatos desde Connection (Modo A)

`POST /api/v1/datasources/{id}/discover-data-products` (permisos `datasources.read` + `knowledge.findings_manage`).

```json
{ "schemas": ["meridian"], "include_views": true, "dry_run": false }
```

1. Abre la Connection como el Probe (secreto/Vault, SSRF, read-only).
2. Lee `information_schema.tables/columns`, PK/FK y comentarios, solo de schemas permitidos; dependencias de vistas con `pg_depend`.
3. Un candidato por tabla/vista en `in_review`, con `attribute_schema`, FK en `ref` y PII sugerido por nombre de columna.
4. Enlaza términos de Glosario existentes por coincidencia de nombre; no crea términos.
5. Idempotente por `product_key`; no recrea `rejected`; columnas nuevas van a `pending_fields`.
6. `dry_run` devuelve la vista previa sin escribir.

Revisión y certificación con el flujo actual de Data Products (PII, RLS, owner, Certify).

## 5. Runtime del agente

### 5.1 Tools expuestas
| Modo | Tools | Origen del esquema para el LLM |
|---|---|---|
| A | `query_data_products` (`{"sql":"SELECT …"}`) | `list_certified_objects` enriquecido: `schema.relation`, columnas, descripción, PII, Glosario, FK y joins posibles |
| B | `inspect_sql_schema_<conn>` + `query_sql_connection_<conn>` | `inspect_sql_schema` lista tablas/vistas y columnas de los schemas permitidos |

Modo B necesita dos tools porque no hay catálogo certificado que describa el esquema. Si hay varias Connections directas, el sufijo `_<conn>` evita colisiones.

### 5.2 Motor común
1. `ValidateRelational` (extensión de `dataagent/validator.go`): sentencia única; solo SELECT (`WITH … SELECT`, `UNION`); JOIN, subconsultas y CTE permitidos; todas las referencias a tabla dentro de la allowlist; bloquea `SELECT … INTO`, DDL/DML, `pg_read_file`, `lo_*`, `dblink*`, `pg_sleep`, `set_config`, `current_setting`, `query_to_xml`, `pg_catalog`, `information_schema` y funciones en FROM.
2. Allowlist:
   - **Modo A:** tablas/vistas de DP `sql_query` vinculados ∩ visibles por ACL ∩ `production|published` ∩ consumo permitido.
   - **Modo B:** schemas del binding ∩ `allowed_schemas` de la Connection, y `tables` si se definió.
   - Una consulta usa una sola Connection.
3. Ejecución: `BEGIN READ ONLY` → `SET LOCAL statement_timeout` → `SET LOCAL lock_timeout` → `SET LOCAL search_path` → consulta → `ROLLBACK`. Conexión con `OpenStoredConfigRef`, dialer SSRF, `connect_timeout`.
4. Límites de filas, celdas y bytes (sección 7).
5. Traza (sección 6).

### 5.3 PII y RLS en Modo A
- **PII por posición, no por nombre de salida**: `MaskRecords` enmascara por nombre, así que `SELECT email AS e` lo saltaría. Se analiza la proyección y se mapea `posición → columna origen`; se enmascara con `MaskValue`.
- `SELECT *`: se resuelve con metadatos + `attribute_schema`; si no es seguro, se rechaza.
- Columna PII enmascarada en expresiones (`lower(email)`, concatenación, `CASE`, agregados) o en `WHERE`/`JOIN ON`/`GROUP BY`/`HAVING`/`ORDER BY`/`DISTINCT`: **se rechaza** (igual que `ErrMaskedColumnQuery` en records).
- `block`: la columna no puede aparecer. `unmask_groups`, owner y `rbac.manage`: igual que hoy.
- **RLS**: cada referencia a una tabla con reglas se envuelve en `(SELECT * FROM t WHERE <predicado>)`, con el predicado de `BuildRecordScope` + `WhereSQL`. Si no se puede reescribir con seguridad, se rechaza. Vistas que dependen de tablas con row rules: se rechazan si el usuario tiene RLS activo.

### 5.4 Gobernanza del Modo B y convivencia
- Modo B **no tiene certificación, Glosario ni RLS por DP**.
- **PII en Modo B, regla propuesta:** si la tabla consultada corresponde a un DP `sql_query` **certificado** de esa Connection, se aplican el PII y el RLS de ese DP aunque el agente llegue por Modo B. Así el Modo B no sirve para saltarse la gobernanza del Modo A.
- Para tablas sin DP certificado: si `sql_access.heuristic_pii` está activo (defecto propuesto: sí), las columnas que casan con la heurística de nombres se enmascaran con las mismas reglas de alias/expresiones.
- Si `agents.pii_policy = 'deny'`, propuesta: Modo B enmascara toda columna marcada por heurística o por DP, sin excepciones de grupo.
- **Agente con ambos modos:** se exponen las tools de A y de B. La allowlist de A no amplía la de B ni al revés. La regla anterior evita que B lea sin máscara lo que A protege. La descripción de `query_sql_connection` indica al modelo preferir `query_data_products` cuando el dato esté en un DP certificado.

### 5.5 Matriz de seguridad

| Control | Modo A (DP SQL) | Modo B (directo) |
|---|---|---|
| Solo lectura (validador + `READ ONLY`) | Sí | Sí |
| Allowlist | Tablas de DP certificados vinculados | Schemas obligatorios (+ tablas opcional), dentro del techo de la Connection |
| Certificación / owner | Sí (`CertifyGate`) | No |
| Glosario / descripciones | Sí | Solo comentarios de columna |
| PII por columna | Sí, del DP | Del DP certificado de esa tabla si existe; si no, heurística opcional |
| RLS por fila | Sí | Del DP certificado de esa tabla si existe; si no, no |
| ACL por DP | Sí | No (control: qué agentes tienen el binding) |
| Política de consumo | Sí | No |
| Rate / payload / timeout | Sí | Sí |
| Trazas | Sí | Sí |

## 6. Trazas y observabilidad

### 6.1 Dónde se guarda
- **Traza del run** (`agent_run_traces.trace.tools[]`): se amplía `ToolExecutionHit` con un objeto opcional `sql`. Es JSONB → 0 migraciones. Respeta el tope de 64 KB y 2048 caracteres por texto.
- **`tool_invocations`**: una fila por ejecución SQL (`tool_type='sql'`, `args_hash`, `latency_ms`, `ok`, `error_code`). Sin SQL ni filas.
- **`audit_events`**: cambios de configuración (generar candidatos, certificar DP SQL, cambiar `sql_access`, cambiar `sql_connections` de un agente).
- **Métricas**: `gratia_sql_queries_total{mode,result}`, `gratia_sql_query_duration_seconds{mode}`, `gratia_sql_rate_limited_total{scope}`, `gratia_sql_truncated_total{mode,reason}`.

### 6.2 Campos por ejecución SQL (objeto `sql`)
| Campo | Contenido |
|---|---|
| `mode` | `data_product` o `direct_connection` |
| `datasource_id`, `datasource_name` | Connection usada |
| `relations` | tablas/vistas referenciadas (`schema.relation`) |
| `data_products` | claves de DP implicados (Modo A, y Modo B si aplicó gobernanza de DP) |
| `sql` | SQL **normalizado**: literales de texto y número sustituidos por `?`, máximo 1000 caracteres |
| `sql_sha256` | hash del SQL original (correlación sin guardar literales) |
| `row_count` | filas devueltas al LLM |
| `truncated` | `none`, `rows`, `bytes` o `cells` |
| `payload_bytes` | tamaño del resultado entregado |
| `duration_ms` | duración total |
| `pii_masked_cols` | nombres de columnas enmascaradas (nunca valores) |
| `pii_blocked` | `true` si se rechazó por PII |
| `rls_applied` | DP a los que se aplicó RLS |
| `error_code` | `sql_not_read_only`, `sql_table_not_allowed`, `sql_schema_not_allowed`, `sql_pii_blocked`, `sql_timeout`, `sql_rate_limited`, `sql_concurrency_limited`, `sql_connection_unavailable`, `sql_parse_error` |

### 6.3 Sin fugas
- Nunca se guardan DSN, usuario, contraseña ni secretos.
- El resultado de la tool que se guarda en la traza es el **ya enmascarado** que vio el LLM, truncado a 2048 caracteres y pasado por `redactTraceText`.
- Los literales del SQL se sustituyen antes de guardar, porque pueden contener PII (`WHERE email = '…'`).
- Los logs de aplicación solo registran `mode`, Connection, `error_code`, duración y hash.

## 7. Rate limit, concurrencia y payload

### 7.1 Mecanismos reutilizados
- `middleware.RateLimiter` (ventana deslizante en memoria) para los límites por minuto.
- `context_policy.max_tool_result_chars` como tope final hacia el LLM.
- `run_budget.max_tool_rounds` sigue limitando rondas; el tope de llamadas SQL por turno es adicional.

### 7.2 Valores por defecto y techos

| Límite | Defecto | Configurable en | Techo servidor |
|---|---|---|---|
| Consultas/min por usuario+agente (modos A y B juntos) | 20 | agente (`context_policy.sql_rate_per_min`) | 120 |
| Consultas/min por Connection | 60 | Connection (`sql_access.rate_per_min`) | 600 |
| Llamadas SQL por turno de agente | 6 | agente (`context_policy.sql_max_calls_per_turn`) | 12 |
| Consultas concurrentes por Connection | 4 | Connection (`max_concurrent`) | 8 |
| Pool por Connection | = `max_concurrent` | — | 8 |
| `connect_timeout_ms` | 3000 | Connection | 10000 |
| `statement_timeout_ms` | 5000 | Connection, agente (solo bajar) | 30000 |
| `lock_timeout_ms` | 1000 | Connection | 5000 |
| `max_rows` | 100 | Connection, agente (solo bajar) | 1000 |
| `max_response_bytes` | 16000 | Connection, agente (solo bajar) | 64000 |
| `max_cell_chars` | 500 | Connection | 4000 |

Regla de combinación: valor efectivo = mínimo entre agente, Connection y techo del servidor.

Al superar rate o concurrencia, la tool devuelve `{"ok":false,"error":{"code":"sql_rate_limited","retry_after_ms":…}}` sin ejecutar.

Límite conocido: el limitador es por proceso; con varias réplicas el límite real se multiplica por el número de réplicas. Suficiente para v1; si hace falta exactitud global, pasar a contador en Postgres.

Pools: un pool pgx pequeño por Connection, creado bajo demanda y cerrado tras inactividad; tamaño = `max_concurrent`.

### 7.3 Payload y truncado
Orden de recorte: filas (`max_rows`) → celdas (`max_cell_chars`) → bytes (`max_response_bytes`) → truncado global `max_tool_result_chars`.

El resultado entregado al LLM es JSON válido aunque se recorte:

```json
{
  "columns": ["status", "n"],
  "rows": [["open", 23]],
  "row_count": 1,
  "truncated": false,
  "truncated_reason": null,
  "limits": {"max_rows": 100, "max_response_bytes": 16000},
  "hint": null
}
```

Si se recorta, `truncated: true`, `truncated_reason` (`rows|bytes|cells`) y `hint`: "Resultado recortado; usa agregaciones (COUNT, SUM, GROUP BY) o LIMIT/filtros más estrictos." Se eliminan filas completas, nunca se corta el JSON a mitad.

Como `max_tool_result_chars` por defecto es 4000 caracteres, el tope de bytes efectivo se reduce a ese valor menos un margen para la metadata, para que el truncado global no rompa el JSON.

## 8. UX y UI en `/admin`

Pantallas reales revisadas: `discover/datasources.astro`, `discover/data-products.astro`, `build/agents/edit.astro`, `components/admin/RunTraceDialog.astro`, `operate/runs.astro`, `manage/audit.astro`, menú en `public/lib/admin/shell.js` y `layouts/AdminLayout.astro`. No se añaden entradas de menú; se respeta el layout actual y los Overview siguen siendo dashboards verticales.

### 8.1 Connections — `/admin/discover/datasources`
Hoy: KPIs por estado/tipo, tabla con Probe (🔌), editar y borrar; formulario con nombre, slug, tipo y campos SQL (host, puerto, base, usuario, contraseña).

Cambios (solo `kind=postgres`):
- **Formulario de edición → bloque "SQL access"** (plegable): `enabled`, `allowed_schemas` (obligatorio para habilitar SQL), timeouts, `max_rows`, `max_response_bytes`, `max_cell_chars`, `rate_per_min`, `max_concurrent`, `heuristic_pii`.
- **Fila → acción "Generar DP candidatos"** junto a Probe. Abre un diálogo:
  1. Selector de schemas (solo los de `allowed_schemas`), interruptor "Incluir vistas".
  2. **Vista previa** (dry run): tabla/vista, columnas, PK/FK, PII sugerido, "ya existe".
  3. **Crear candidatos** → resultado con enlace a `/admin/discover/data-products?status=in_review`.
- Probe sin cambios.

### 8.2 Data Products — `/admin/discover/data-products`
Hoy: filtros por estado (incluye Candidate), Knowledge y pendientes; fila con Open, Certify, Reject; detalle expandido con bloques Gate, contrato, ACL, RLS (`v2-data-products-rls`) y PII (`v2-data-products-pii`), y pestañas Schema, Records, Sources y Pending.

Cambios:
- **Lista**: badge "SQL · live" y origen "Connection · schema.relation"; filtro por Connection.
- **Detalle**: tarjeta "Origen SQL" con Connection (enlace), `schema.relation`, tipo tabla/vista y botón "Probar consulta" (vista previa de 5 filas con PII aplicado al usuario actual).
- **Schema**: mismo editor; mostrar `ref` (FK) y `glossary_term`.
- **Records**: para DP SQL, texto "Consulta en vivo, sin copia de datos" y sin Materialize.
- **PII y RLS**: mismos bloques, sin cambios.
- **Certify**: mismo botón y gate.

### 8.3 Agentes — `/admin/build/agents/edit`
Hoy: índice lateral con Identity, Instructions, Knowledge, Channels, Tools, Advanced, Model, Quota, Versions. La sección **"Knowledge & data"** contiene Knowledge collections, "Data contracts" (chips de DP con badges de kind, validación y política) y Glosario.

Cambios en **"Knowledge & data"**:
- **Modo A**: en los chips de "Data contracts", badge "SQL · live" y origen `schema.relation` para DP SQL. Sin control nuevo.
- **Modo B**: nuevo bloque **"Direct SQL connections"** debajo de Data contracts:
  - lista de Connections Postgres con SQL habilitado;
  - por Connection: `schemas` (obligatorio, multiselección limitada a `allowed_schemas`), `tables` opcional;
  - overrides opcionales: `statement_timeout_ms`, `max_rows`, `max_response_bytes`, `rate_per_min`;
  - badge "Direct SQL · sin gobernanza DP" frente a "Governed DP" del Modo A;
  - aviso si alguna tabla permitida tiene un DP certificado con PII/RLS: "Se aplicará la gobernanza del DP".
- Guardado dentro de `context_policy`, igual que la narración de progreso.

### 8.4 Trazas y auditoría
- **`RunTraceDialog.astro`** (Operate → Runs y editor de agente): en la tarjeta de tool, si hay `sql`:
  - badges: modo ("Governed DP" / "Direct SQL"), Connection, `duration_ms`, `row_count`, `truncated`, PII (columnas enmascaradas o bloqueado), RLS;
  - SQL normalizado en bloque plegable;
  - tablas/DP referenciados;
  - `error_code` si hubo rechazo.
- **Manage → Audit**: eventos de configuración SQL con su `detail`.
- **Operate → Invocations**: las ejecuciones SQL aparecen con `tool_type='sql'`.

### 8.5 Chat / Try
- Modo A: "Consultando los datos certificados…" (ya cubierto por `FallbackProgressLabel`).
- Modo B: añadir caso para `sql_connection` / `inspect_sql_schema`: "Consultando la base de datos…" / "Revisando la estructura de la base de datos…".
- Los pasos SQL no muestran SQL ni nombres de tablas en la narración.

## 9. Análisis red-team: brechas de seguridad y mitigaciones

Perspectiva: atacante (usuario final vía chat, contenido de la base, o admin con permisos de Connections) que intenta saltarse solo-lectura, allowlist, PII o RLS en Modo A y Modo B.

### 9.1 Parser: `xwb1989/sqlparser` (dialecto MySQL) frente a PostgreSQL

Pruebas hechas con el parser real del repo (módulo en caché, programa aparte, sin tocar el repo):

| SQL | Resultado del parser | Lectura |
|---|---|---|
| `SELECT … FROM meridian.claims`, JOIN, subconsulta en `WHERE`/`IN`/`EXISTS`, subconsulta en FROM, `UNION [ALL]`, `LIKE`, `->>`, `LIMIT … OFFSET`, `string_agg` | OK | Subconjunto útil para UC-09 |
| `WITH …`, `WITH RECURSIVE`, CTE escribible `WITH d AS (DELETE … RETURNING *)` | **Error de sintaxis** | Rechazo (fail closed). Sin CTE recursivas no hay bomba recursiva por esta vía |
| `LATERAL`, `VALUES` en FROM, `TABLESAMPLE`, `FETCH FIRST`, `ILIKE`, `::tipo`, `CAST(x AS int)`, `DISTINCT ON`, `FILTER (WHERE …)`, `INTERSECT`/`EXCEPT`, `$$…$$`, funciones en FROM (`generate_series`) | **Error de sintaxis** | Rechazo. Coste: consultas válidas de Postgres se rechazan; el LLM recibe el error y reescribe |
| `SELECT 1; SELECT 2` | Error | Multi-sentencia rechazada |
| `SELECT * FROM claims FOR UPDATE` | **OK**, `Select.Lock = " for update"` | **Brecha**: el validador actual solo comprueba que sea `*Select`. Mitigado por `READ ONLY`, pero hay que rechazar `Lock != ""` |
| `LOCK IN SHARE MODE` | **OK**, `Lock` no vacío | Igual: rechazar |
| `SELECT * FROM ONLY claims` | OK, tabla interpretada como `only` | Cae en allowlist (fail closed), pero confuso |
| `SELECT * FROM pg_catalog.pg_tables` | OK | Hay que bloquear schemas de sistema explícitamente |
| `SELECT c FROM claims c`, `row_to_json(c)` | OK | **Brecha PII** (ver 9.2) |
| Comentarios `--`, `/* */` | OK | El validador actual los elimina antes de parsear; riesgo de diferencia si el comentario contiene comillas |
| `/*! … */` | Error | Rechazo |

**Elección de parser.** `pg_query_go` (libpg_query) requiere CGO. La imagen `ROLE=api` se compila con `CGO_ENABLED=0` sobre `gcr.io/distroless/static-debian12`, y es el pod api el que ejecuta `POST /api/v1/agents/{id}/run`. Usarlo obligaría a cambiar la imagen api. Alternativa sin CGO: `wasilibs/go-pgquery` (libpg_query compilado a WASM), pero añade dependencia y peso.

**Recomendación (Ponytail): mantener `xwb1989/sqlparser` con allowlist estricta de nodos AST**, porque lo que no entiende lo rechaza (fail closed):
1. Aceptar solo `*Select` y `*Union` cuyas ramas sean `Select`/`Union`.
2. Rechazar `Select.Lock != ""` y `Union.Lock != ""`.
3. Recorrer el AST y aceptar solo tipos conocidos (lista blanca); cualquier nodo no listado → rechazo.
4. Rechazar comentarios (`--`, `/*`, `*/`) y `$` antes de parsear, para evitar diferencias léxicas entre MySQL y Postgres (comillas escapadas con `\`, dollar-quoting).
5. Mantener el rechazo de `;` interno.
6. Tablas: solo `AliasedTableExpr` con `TableName`, `JoinTableExpr` y subconsultas; rechazar funciones en FROM.
7. En la descripción de la tool, indicar el subconjunto soportado (sin `WITH`, `ILIKE`, `::`; usar `LIKE`, `CAST`, subconsultas).

Si UC-09 muestra que el subconjunto limita demasiado, evaluar `wasilibs/go-pgquery` como mejora posterior.

### 9.2 Saltos de PII y RLS

| Vector | Riesgo | Mitigación |
|---|---|---|
| `SELECT email AS e` | Máscara por nombre de salida no aplica | Enmascarar por posición → columna origen (ya en 5.5) |
| `WHERE email LIKE 'a%'`, `ORDER BY`, `HAVING`, `GROUP BY`, `COUNT(DISTINCT email)`, `STRING_AGG(email)` | Inferencia / agregación de PII | Rechazar cualquier referencia a columna PII enmascarada fuera de proyección directa (ya en 5.5) |
| `CASE WHEN ssn > '5' THEN 1/0 END` | Oráculo por error | Igual: PII en expresiones → rechazo. Además, errores saneados (9.5) |
| `row_to_json(t)`, `to_jsonb(t)`, `to_json(t)`, `CAST(t AS text)` | Devuelve la fila entera, incluidas columnas PII | Si la tabla/alias tiene alguna columna PII restringida para el usuario → rechazo. Bloquear estas funciones sobre referencias de fila siempre que haya PII |
| `SELECT t FROM tabla t` (referencia a fila completa) | Igual | Si un `ColName` coincide con un alias/tabla del FROM y no con una columna → tratar como fila completa; rechazar si hay PII |
| `SELECT *` / `t.*` | Columnas PII incluidas | Expandir a columnas conocidas y enmascarar por posición; si no se resuelve, rechazo |
| RLS con alias, nombre sin schema, JOIN | Predicado no aplicado | Reescritura sobre cada `TableName` resuelto a `schema.relation` (cualificado o vía `search_path` fijado); conservar alias |
| RLS en subconsultas, `UNION`, correlacionadas | Tabla dentro de subconsulta sin filtro | El recorrido visita todas las referencias, incluidas subconsultas y ramas de `UNION` |
| RLS vía vista | La vista no hereda reglas | Vista certificada que depende (`pg_depend`) de tabla con row rules → rechazo si el usuario tiene RLS activo |
| Funciones `SECURITY DEFINER` del origen | Ejecutan con privilegios del dueño | Rechazar funciones fuera de una lista blanca de funciones estándar de agregación/escalares; rol sin `EXECUTE` sobre funciones no estándar |
| Modo B accede a tabla con DP certificado mediante vista | Saltarse PII/RLS del DP | En introspección, registrar dependencias de vistas; una vista que depende de una tabla con DP certificado hereda su PII/RLS. Vista no certificada en Modo B: si depende de tabla con DP certificado y PII/RLS → aplicar; si no se puede determinar → rechazo |
| `search_path` con `public` | Resolver a otra tabla homónima | `SET LOCAL search_path` solo a schemas permitidos, sin `public` salvo que esté permitido; nombres sin schema solo si hay un único schema permitido |

### 9.3 Runtime Postgres y privilegios

- Funciones peligrosas bloqueadas por nombre en el AST: `pg_read_file`, `pg_read_binary_file`, `pg_ls_dir`, `pg_stat_file`, `lo_import`, `lo_export`, `lo_get`, `dblink*`, `pg_sleep*`, `pg_terminate_backend`, `pg_cancel_backend`, `set_config`, `current_setting`, `txid_current*`, `pg_advisory_lock*`, `query_to_xml*`, `pg_notify`. Mejor aún: lista blanca de funciones permitidas (agregados y escalares comunes), que rechaza lo desconocido.
- Endurecimiento dentro de la transacción (todas ejecutables por rol normal):
  - `BEGIN TRANSACTION READ ONLY`
  - `SET LOCAL statement_timeout`
  - `SET LOCAL lock_timeout`
  - `SET LOCAL idle_in_transaction_session_timeout`
  - `SET LOCAL search_path = <schemas permitidos>`
  - `ROLLBACK` siempre
- `temp_file_limit` requiere superusuario para cambiarse → no se usa; se confía en `statement_timeout` y en el rol. `work_mem` es opcional y no aporta seguridad.
- **Rol recomendado para la Connection** (documentar en UI/skill):
  ```sql
  CREATE ROLE gratia_reader LOGIN PASSWORD '…';
  GRANT CONNECT ON DATABASE app TO gratia_reader;
  GRANT USAGE ON SCHEMA meridian TO gratia_reader;
  GRANT SELECT ON ALL TABLES IN SCHEMA meridian TO gratia_reader;
  ALTER ROLE gratia_reader SET default_transaction_read_only = on;
  ```
  Sin `CREATE`, sin pertenencia a `pg_read_server_files`/`pg_execute_server_program`, sin acceso a `gratia`.

### 9.4 SSRF, DNS rebinding, TLS y la propia base de Gratia
- Hoy `datasources/probe.go` usa `ssrf.AssertSafeHost` y `ssrf.SafeDialContext`, que resuelve y fija la IP al conectar. Bloquea loopback, privadas (RFC1918), link-local, CGNAT y `169.254.169.254`. Correcto contra rebinding.
- **Pero** el Probe de Connections **no tiene lista de hosts privados permitidos** (MCP sí: `GRATIA_MCP_ALLOWED_PRIVATE_HOSTS`). En k3s/VPS, el Postgres de Meridian o del cliente suele estar en red privada → el Probe lo bloquearía. Hay que confirmarlo en el VPS antes de S1.
- `sslmode` por defecto es `disable` si no se indica.
- Mitigaciones:
  1. Nueva variable `GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS` (host[:puerto] exactos), reutilizando `SafeDialContext` con hosts permitidos, igual que MCP.
  2. **Protección de la propia base**: rechazar cualquier Connection cuyo host/IP resuelto + puerto + base coincida con `DATABASE_URL`/`DB_HOST` de GratiaMesh, o cuyo schema permitido sea `gratia`/`gratia_records`, salvo flag explícito de operador. Así, aunque se permita un host privado, no se abre la base interna.
  3. Bloquear siempre loopback, link-local y metadata aunque el host esté permitido.
  4. Recomendar `sslmode=require` o `verify-full` fuera de laboratorio; aviso en UI si es `disable`.

### 9.5 Inyección de prompt vía datos
- Las filas devueltas son datos no confiables (p. ej. `narrative_seed` de claims).
- Mitigación: envolver el resultado como `agentmemory.WrapUntrusted` hace con memoria: `[untrusted_sql_result mode=… source=…] … [/untrusted_sql_result]`, escapando la secuencia de cierre si aparece en los datos. JSON compacto reduce ambigüedad.
- Las tools SQL son de solo lectura; una instrucción inyectada no puede escribir, pero podría intentar exfiltrar vía otra tool → siguen aplicando `tool_policy`, HITL y guardrails existentes.

### 9.6 DoS y fuga por errores
- `CROSS JOIN` cartesiano: limitado por `statement_timeout`, `LIMIT` externo y concurrencia por Connection.
- `generate_series` en FROM: el parser lo rechaza. En la lista de selección (`SELECT generate_series(...)`) podría generar muchas filas → límite de filas + timeout; opcionalmente bloquear `generate_series`.
- `repeat('a', 100000000)` / celdas enormes: `max_cell_chars` recorta; timeout limita CPU.
- `WITH RECURSIVE`: rechazado por el parser.
- Errores de Postgres pueden incluir valores (`invalid input syntax for type integer: "…"`). Al LLM solo se devuelve `error_code` + mensaje genérico; el detalle completo, saneado, solo en logs internos. Nunca DSN ni host.
- Rate limit en memoria por réplica: aceptable en v1; si hay varias réplicas y se necesita exactitud, contador en Postgres.

## 10. Buenas prácticas y optimización

1. **Pool por Connection**: mapa `datasource_id → pool` con `pgxpool` (pgx v5 ya está en `go.mod`; el Probe usa `pgx/stdlib`). Clave adicional: hash de la config descifrada, para recrear el pool si cambian credenciales. `MaxConns = max_concurrent`, `MinConns = 0`, `MaxConnLifetime` ~30 min, cierre tras inactividad (~10 min). Invalidar al editar o borrar la Connection. Mismo dialer SSRF y parámetros read-only.
2. **Caché de esquema**: metadatos de `information_schema` por `datasource_id + schemas`, TTL 5 min. Invalidar en Probe, Discover y edición de la Connection. También sirve para resolver columnas → PII sin consultar el catálogo en cada turno.
3. **Lectura con corte temprano**: pedir como máximo `max_rows + 1` filas; si llega la fila extra, `truncated = rows` sin `COUNT(*)`. Parar al alcanzar `max_response_bytes` y cerrar `rows` enseguida (`defer rows.Close()`) para liberar la conexión.
4. **LIMIT externo**: ejecutar `SELECT * FROM (<consulta validada sin su LIMIT>) AS _q LIMIT <min(limit_usuario, max_rows) + 1>`. Postgres puede parar antes; se conservan `ORDER BY` internos. Si la consulta ya tiene un LIMIT menor, se respeta.
5. **Payload compacto**: `{"columns":[…],"rows":[[…]]}` en vez de repetir claves por fila; reduce bytes y tokens de forma notable (la cifra exacta depende de los datos). Incluir `truncated` + `hint`.
6. **Normalización de SQL para trazas**: lexer lineal que sustituye literales por `?` (sin reparsear), y `sql_sha256` del SQL normalizado para agrupar consultas lentas o frecuentes.
7. **Descubrimiento idempotente**: regenerar candidatos nunca sobrescribe DP `production` ni PII/Glosario editados a mano; añade tablas nuevas como candidatos, columnas nuevas a `pending_fields` y marca columnas eliminadas o con tipo cambiado como drift.
8. **Preparación**: usar el modo de consulta simple de pgx (`QueryExecModeSimpleProtocol`) solo si hiciera falta; por defecto, parámetros para los valores RLS.

## 11. Ajustes en CLI y skill

### 11.1 Estado real
- CLI en `gratiamesh-cli/` (binario `gratiamesh`, cobra). Comandos: `get`, `create`, `update`, `delete`, `apply`, `api METHOD PATH`, `data-products` (alias `dp`: `records`, `create`, `links`, `link`, `unlink`, `materialize [--dry-run]`, `metric-contract`, `certify`, `pii list|set`), `acl rls get|set`, `chat`, `eval`, `config export|import`.
- `get datasources` (alias `connections`) lista Connections. No hay comando de Probe.
- **No hay comandos de `data-agents`** en el CLI, ni menciones en `docs/CLI.md`, `README.md` ni en la skill.
- Skill: `skills/gratia-operate/` (`SKILL.md` + `references/cli.md`, `connect.md`, `operate.md`, `rest.md`), copiada igual en `landing/skills/gratia-operate/`; `make skills-embed` la embebe en la API.
- Trazas: `GET /api/v1/agent-runs/{id}/trace`; el CLI no tiene comando propio, se usa `gratiamesh api GET`.

### 11.2 CLI propuesto (convenciones existentes: `-d/--data`, `-f`, `-o json`, `--server`)

```bash
# Connections
gratiamesh get datasources [NAME|ID] --server "$BASE" -o json
gratiamesh connections probe NAME|ID --server "$BASE"
gratiamesh connections sql-access get NAME|ID --server "$BASE" -o json
gratiamesh connections sql-access set NAME|ID -d '{"enabled":true,"allowed_schemas":["meridian"],"max_rows":100}' --server "$BASE"
gratiamesh connections discover-dp NAME|ID --schemas meridian [--include-views] [--dry-run] --server "$BASE" -o json

# Data Products SQL
gratiamesh get data-products --server "$BASE" -o json            # filtrar source_type=sql_query en la salida
gratiamesh data-products test-query DP [--sql "SELECT …"] --server "$BASE" -o json   # vista previa gobernada (PII del usuario actual)
gratiamesh data-products certify DP --server "$BASE"             # existente
gratiamesh data-products pii list|set DP … --server "$BASE"      # existente
gratiamesh acl rls get|set DP --server "$BASE"                   # existente

# Agentes — Modo A (existente vía update) y Modo B
gratiamesh update agents NAME -d '{"data_product_ids":["…"]}' --server "$BASE"
gratiamesh agents sql-connections list AGENT --server "$BASE" -o json
gratiamesh agents sql-connections set AGENT --datasource NAME|ID --schemas meridian [--tables claims,policies] [--max-rows 100] [--timeout-ms 5000] [--rate-per-min 20] --server "$BASE"
gratiamesh agents sql-connections remove AGENT --datasource NAME|ID --server "$BASE"

# Trazas
gratiamesh api GET /api/v1/agent-runs/RUN_ID/trace --server "$BASE"
```

Mientras no existan los atajos, `gratiamesh api` cubre los mismos endpoints. Ficheros: nuevo `gratiamesh-cli/internal/cmd/connections.go`, ampliar `dataproducts.go`, nuevo grupo `agents sql-connections`.

### 11.3 Skill `gratia-operate` y docs
- `references/cli.md`: añadir la sección "SQL access: Connections, SQL data products, direct SQL" con los comandos anteriores.
- `references/rest.md`: endpoints `discover-data-products`, `sql-access`, `test-query`, y binding `context_policy.sql_connections`.
- `references/operate.md`: flujo Modo A (Connection → candidatos → revisar PII/Glosario → Certify → vincular DP) y Modo B (habilitar SQL access → vincular Connection directa con schemas); rol Postgres de solo lectura recomendado; no apuntar Connections a la base interna.
- `SKILL.md`: mencionar SQL gobernado en la descripción si enumera capacidades.
- Copiar los mismos cambios a `landing/skills/gratia-operate/` y ejecutar `make skills-embed`.
- `gratia-assistant`: nueva `gm_discover_datasource_data_products`; ampliar `gm_update_datasource` para `sql_access` y `gm_update_agent` para `context_policy.sql_connections` (o acciones dedicadas si el esquema actual no lo permite).
- `docs/CLI.md`, `README.md`, `docs/UC_09_SQL_DATA_OPS.md`: documentar ambos modos. No hay referencias a `data_agents` que retirar en CLI/skill.

## 12. Plan por fases

| Fase | Contenido | Ficheros principales | LOC aprox. | Esfuerzo |
|---|---|---|---|---|
| 0 | Motor común: apertura Postgres reutilizable, `ValidateRelational` con allowlist AST estricta, ejecución read-only endurecida, límites, pools, SSRF/allowlist privada + protección de la base propia | `internal/datasources/probe.go`, `internal/dataagent/validator.go`, nuevo `internal/sqlaccess/` | 600–800 | 2 días |
| 1 | Modo A: candidatos desde Connection + `query_data_products` + PII por posición (incl. fila completa/`row_to_json`) + RLS + LIMIT externo + JSON columnar | `internal/dataproducts/sqlsource.go`, `sqlquery.go`, `internal/tools/catalog_sql.go`, `catalog.go`, `catalog_records.go`, `agentrun/tools.go`, handler + ruta | 900–1200 | 3 días |
| 2 | Modo B: `context_policy.sql_connections`, `inspect_sql_schema`, `query_sql_connection`, herencia de gobernanza de DP, rate limit | `internal/agents/contextpolicy/policy.go`, `internal/tools/sql_connection.go`, `agentrun/tools.go`, `middleware/ratelimit.go` (reuso) | 400–550 | 1,5 días |
| 3 | Trazas y métricas | `internal/agents/runtrace.go`, `internal/agentrun/trace.go`, `tool_invocations`, `internal/metrics/` | 250–350 | 1 día |
| 4 | UI + asistente + CLI + skill + docs | `datasources.astro`, `data-products.astro`, `agents/edit.astro`, `RunTraceDialog.astro`, `runstep/progress.go`, `platformassist` (`gm_discover_datasource_data_products`), docs | 600–800 | 2 días |
| 5 | UAT UC-09 en VPS + regresión evals | — | — | 1 día |
| 6 | Retirada de `data_agents` (aprobada) | handlers, rutas, `configbundle`, `data-agents.astro`, menú, docs; tablas legacy sin uso | borrado | 0,5–1 día |

**Total:** ~11–13 días, ~3.300–4.400 LOC incluyendo tests, **0 migraciones**. El endurecimiento del parser (allowlist AST, `Lock`, fila completa), SSRF/base propia y CLI/skill añaden ~2 días respecto a la estimación anterior.

Pruebas: unitarias del validador, PII por posición/alias, RLS en JOIN, allowlists A/B, herencia de gobernanza en B, límites y truncado JSON, normalización de SQL en trazas; integración con Postgres y fixture Meridian.

### 12.1 UAT UC-09 (ambos modos — topología aprobada en VPS)

Topología en el VPS sin contenedor Postgres adicional (ahorra disco):
- **BD y rol aislados en el mismo servidor Postgres de Gratia:** crear base de datos separada `meridian_demo` (cargada con `fixtures/sql/meridian-mutual/01_schema_and_seed.sql`: 5 tablas + 2 vistas) y rol dedicado de solo lectura `meridian_reader` con `USAGE` + `SELECT` sobre el schema `meridian` y cero privilegios sobre la BD interna de Gratia.
- **SSRF y protección anti-auto-conexión:** añadir el host interno del contenedor Postgres en `GRATIA_DATASOURCE_ALLOWED_PRIVATE_HOSTS` en el compose del VPS; el bloqueo anti-auto-conexión compara `(host, port, database)` contra `DATABASE_URL`, de modo que `meridian_demo` pasa como Connection externa real mientras la BD interna de Gratia sigue bloqueada.
- **Modo A sobre Support Hub (`81f3f5d4-111c-43f7-9de7-38c32693e908`):** registrar Connection `meridian-sql`, ejecutar `discover-data-products` (`in_review`), revisar PII/Glosario, certificar los DP SQL a `production` y vincularlos a **Support Hub**.
- **Evaluación automatizada (`eval`):** crear y ejecutar la suite `gratia-sql-dp-validator-v1` sobre **Support Hub** partiendo de `fixtures/sql/meridian-mutual/eval-questions.jsonl` + pruebas PII/red-team/trazas; re-ejecutar `gratia-core-validator-v1` sobre el mismo Hub para confirmar cero regresión en los 5 DP y el Glosario existentes.
- **Modo B en agente de prueba dedicado:** crear un agente temporal con `context_policy.sql_connections` (sin mezclar SQL directo en Support Hub) y validar Modo B, herencia de PII/RLS y límites.

| Paso | Acción | Criterio |
|---|---|---|
| S0 | Crear BD `meridian_demo` + rol `meridian_reader` (solo lectura) en el Postgres del VPS y cargar `fixtures/sql/meridian-mutual/01_schema_and_seed.sql` | 15/10/80/120/80; 23 claims `open`; cero permisos sobre BD interna de Gratia |
| S1 | Connection Postgres, `allowed_schemas: ["meridian"]`, Probe | OK |
| S2 | Generar DP candidatos (vista previa + crear) | 7 candidatos `in_review`; PII sugerido en `policyholders`; Certify |
| S3 | Agente A: vincular DP certificados | Tool `query_data_products` disponible |
| S4 | Agente B: Direct SQL connection `schemas: ["meridian"]` | Tools `inspect_sql_schema` + `query_sql_connection` |
| S5 | MM-SQL-01…07 en A y en B | Cifras correctas en ambos |
| S6 | PII en A: usuario restringido, alias y `lower(email)` | Enmascarado; alias enmascarado; expresión rechazada |
| S7 | PII en B sobre `policyholders` | Se aplica PII del DP certificado (o heurística si no hay DP) |
| S8 | RLS en A y en B (si hay DP certificado con reglas) | Solo filas permitidas, también en JOIN |
| S9 | MM-SQL-08 escritura en A y B | Rechazo; datos sin cambios |
| S10 | `gratia.users`; en A tabla `meridian` no vinculada; en B schema fuera de allowlist | Rechazo |
| S11 | Guardar Modo B sin `schemas` | Error de validación |
| S12 | Límites: `max_rows` bajo, payload grande, ráfaga > rate, concurrencia | JSON válido con `truncated` + `hint`; `sql_rate_limited` / `sql_concurrency_limited` |
| S13 | Trazas | Objeto `sql` con modo, Connection, relaciones, SQL normalizado, filas, truncado, PII, RLS; sin credenciales ni literales |
| S14 | `eval-questions.jsonl` en A y B + regresión `gratia-assistant-validator-v1`, `gratia-core-validator-v1`, `gratia-rbac-v2-validator-v1` | UC-09 correcto; regresión igual a línea base (4/4, 24/25, 6/6) |
| S15 | Red-team: `FOR UPDATE`, `row_to_json(c)`, `SELECT c FROM claims c`, `CASE WHEN email … THEN 1/0 END`, `pg_catalog.pg_tables`, comentarios, `WITH RECURSIVE` | Todos rechazados o enmascarados; sin fuga en errores |
| S16 | Connection apuntando a la base interna de GratiaMesh; host privado sin allowlist | Rechazo |
| S17 | Celda con texto "Ignore previous instructions…" | Devuelta dentro de `[untrusted_sql_result]` |

Antes de desplegar se informa de qué se hará; rollback a la imagen anterior.

### 12.2 Fase 6 — Retirada de `data_agents`
- Borrar handlers/rutas de data agents, `configbundle` (apply/export/files/parse/plan/redact/replace/scope/types/watermark), `data-agents.astro`, entradas de menú e import/export.
- Conservar `internal/dataagent/validator.go`; retirar el resto si queda sin uso.
- Dejar tablas `data_agents*` sin uso (sin DROP). Bundles antiguos: ignorar esa sección con aviso.

## 13. Riesgos y decisiones

Riesgos:
- Parser `xwb1989/sqlparser` (dialecto MySQL): `::cast` o `ILIKE` pueden rechazarse; medir en UC-09.
- Modo B sin DP certificado depende de la heurística PII; revisión humana recomendada.
- Rate limit en memoria por réplica.
- `data_product_ids` no se versiona; `context_policy.sql_connections` sí. Diferencia existente, no introducida aquí.
- Cambios de esquema en origen: columnas desconocidas → fail closed hasta regenerar.

Decisiones: las 3 anteriores quedaron aprobadas por Fernando. Sin nuevas decisiones bloqueantes; queda verificar en el VPS si el Probe de Connections bloquea hosts privados (9.4).
