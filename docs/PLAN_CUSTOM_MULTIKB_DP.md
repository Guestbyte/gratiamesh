# Plan — Data Products personalizados (schema-first) y multi-KB

> **Estado:** completado (25-12-2026). Fases 0–3 en `main` con `1a35401f` (release 0.30.0); Fase 4 desplegada en el VPS como `0.30.0-dd89d8fe` (migración `00135` aplicada) y fix remanente `52117d41` (release 0.31.0, imagen `0.31.0-52117d41`). `docs/STATUS.md` no existe en el repo; el cierre se documenta aquí y en `CHANGELOG.md`.
> **Base inspeccionada:** `main` en `c4757591` (VERSION 0.29.0), última migración `00134_data_rbac_v2.sql`.
> **Padre:** [`PLAN_DATA_PRODUCT_RECORDS.md`](PLAN_DATA_PRODUCT_RECORDS.md) (binding N:M knowledge↔DP, upsert por `external_key`, `override_fields`).
> **Criterio Ponytail:** reutilizar tablas, endpoints, structs y jobs existentes. **1 columna JSONB nueva, 0 tablas nuevas, 1 endpoint nuevo (crear DP), 1 query sqlc nueva.**

---

## 1. Contexto y objetivo

Fernando quiere **crear data products personalizados schema-first**: sabiendo de antemano que un knowledge va a alimentar un DP concreto, crear ese DP con los campos que le importan, para asegurar su identificación y su estructura antes de que llegue ningún dato. Y que **uno o varios Knowledge Bases alimenten el mismo DP**: por ejemplo, el KB A rellena la mitad de las columnas y el KB B enriquece las demás sobre la misma `external_key`.

Objetivos concretos:

1. Crear un DP con `attribute_schema` declarado a mano, sin pasar por discovery.
2. Configurar cada enlace KB→DP: qué documentos lee, qué campos escribe, cómo casa la clave y si puede crear filas o solo enriquecerlas.
3. Que dos KB escriban la misma fila sin pisarse los campos del otro.
4. Poder previsualizar (dry-run) antes de certificar o materializar.

---

## 2. Lo que ya existe en GratiaMesh (base reutilizable)

### 2.1 Tablas

| Objeto | Dónde | Qué aporta |
|---|---|---|
| `gratia.data_products` | `migrations/00047_gold_catalog.sql` | `kind`, `status`, `knowledge_id` (KB "primario" legacy), `formula/grain/anchors`. |
| `attribute_schema`, `records_enabled`, `records_relation` | `migrations/00127_data_product_records.sql` | Contrato de campos (JSONB) y tabla física. |
| `gratia.knowledge_data_products` | `00127` | **Enlace N:M** `(knowledge_id, data_product_id, materialize_on_reindex, created_at)`. Varios KB ya pueden apuntar al mismo DP. |
| `gratia_records.dp_<slug>` | DDL en `internal/dataproducts/ddl.go` `CreateRecordsTable` | Columnas de sistema: `id`, `external_key` (UNIQUE), `document_id`, `source`, `source_missing`, `override_fields TEXT[]`, `deleted_at`, `created_by`, timestamps + columnas de usuario. |
| `fail_closed`, `last_materialize`, `consumption_policy` | `migrations/00130_dp_consumption_policy.sql` | `last_materialize` = `{at, ok, fail, skipped, fail_closed}`. |

### 2.2 Código

| Pieza | Fichero | Comportamiento actual |
|---|---|---|
| `AttributeSchema` / `AttributeField` | `internal/dataproducts/schema.go` | `natural_key []string`, `fields[]` con `type`, `required`, `extract_hint`, `coerce`. Máx. 32 campos. `ValidateAttributeSchema`, `SanitizeRelationName`. |
| `ExternalKeyFromValues` | `internal/dataproducts/records.go` | Si hay `natural_key`: `nk_` + sha256 de los valores unidos por `\|`. Si no: `{document_id}:{index}`. **No normaliza** (ni trim garantizado ni mayúsculas). |
| `RecordStore.UpsertRecord` | `records.go` | Con `writer="ingest"`: no escribe un campo si está en `override_fields`, y **no pisa un valor existente con vacío** ("fill-empty" = no borrar). **Si el valor entrante no está vacío, sobrescribe** el existente. Reactiva filas soft-deleted (`deleted_at = NULL`). |
| `MaterializeRecordsJob` | `internal/jobs/worker_materialize_records.go` | Recorre **todos** los documentos `ready` del KB. CSV/JSON → parser tabular (`extractCSVRecords`, `extractJSONRecords`); resto (PDF, DOCX, **XLSX**, texto) → LLM (`extractRecordsViaLLM`, `buildMaterializeExtractPrompts`). Tope 50 registros/doc. `required` solo se pasa al prompt; **no se valida en ingesta**. Guarda `last_materialize`. |
| `MaybeEnqueueMaterializeRecords` | `internal/knowledgesvc/materialize_enqueue.go` | Tras reindex (`knowledgesvc/reindex.go`), encola un job por enlace con `materialize_on_reindex=true`, DP con relación y en `production/published` (`ListMaterializeLinksForKnowledge`). |
| `enqueueMaterializeRecords` | `internal/handlers/data_product_materialize_enqueue.go` | Materialize manual: si no llega `knowledge_id`, usa `dp.knowledge_id` o **solo el primer enlace**. |
| Creación de DP | `internal/discovery/promote.go` `promoteDataProduct` | **Único camino hoy**: promover un finding de discovery. `InsertDataProduct` crea en `in_review`. |
| Tabla física | `CertifyDataProduct` (`internal/handlers/knowledge_discovery.go`) y `ensureRecordsRelation` (`internal/handlers/data_product_records.go`) | Se crea al certificar, o al guardar schema si ya está en producción. Al certificar solo enlaza/materializa `dp.knowledge_id`. |
| `source_missing` | `markRecordsSourceMissing` en `internal/handlers/knowledge_documents.go` → `RecordStore.MarkSourceMissing` | Al borrar un documento marca las filas cuyo `document_id` es ese documento. |

### 2.3 API, CLI, UI y asistente

| Superficie | Existe hoy |
|---|---|
| API | `GET /api/v1/knowledge/catalog/products`, `GET/PATCH …/products/{pid}`, `PUT …/products/{pid}/attribute-schema`, `POST …/products/{pid}/certify`. **No existe `POST /api/v1/knowledge/catalog/products`.** Enlaces: `GET /api/v1/knowledge/{id}/data-products`, `PUT/DELETE /api/v1/knowledge/{id}/data-products/{pid}` (body `{materialize_on_reindex}`). `POST /api/v1/data-products/{id}/materialize` (body `{knowledge_id?}`). Registros: `/api/v1/data-products/{id}/records`. Rutas en `internal/server/routes_knowledge.go`. |
| Consultas | `queries/data_product_records.sql`: `UpsertKnowledgeDataProductLink`, `ListKnowledgeDataProductLinks`, `ListDataProductKnowledgeLinks` (esta última solo se usa internamente). |
| CLI | `gratiamesh-cli/internal/cmd/dataproducts.go`: `data-products records list/get/upsert/delete`, `data-products materialize`, `metric-contract`, `certify`, `pii`. No hay `create` ni gestión de enlaces. |
| UI | La página de DP es `gratia-frontend/src/pages/admin/discover/data-products.astro` (no existe `admin/data-products.astro`). No tiene botón de crear DP ni editor de enlaces. El toggle `mat:on/off` por enlace está en `gratia-frontend/src/components/admin/knowledge/KnowledgeWorkspace.astro`. "Materialize now" envía `dp.knowledge_id`. |
| Asistente | `gratia-backend/internal/platformassist/catalog.json` (192 tools): `gm_list_data_products`, `gm_get_data_product`, `gm_certify_data_product`, `gm_list_data_product_records`, `gm_upsert_data_product_record`, `gm_set_data_product_pii`, `gm_set_data_product_rls`, `gm_create_knowledge`. **No hay tool para crear DP ni para enlazar KB→DP.** Acciones en `internal/tools/platform/`. |
| Tools de agente de datos | `internal/tools/catalog_records.go`: `list_records`, `get_record`, `aggregate_records`. |
| Eval | Datasets/suites vía `/api/v1/eval/datasets`, `…/versions`, `/api/v1/eval/suites`; filas `{input.query, expected.expected_behavior \| answer, metadata}`; juez principal `llm_adherence` (`adherence_min: 4`). Suites existentes: `gratia-core-validator-v1`, `gratia-rbac-v2-validator-v1`, `gratia-assistant-validator-v1`. |

**Conclusión:** el modelo N:M y la fusión por `external_key` ya existen. Falta crear DP a mano, dar reglas por enlace y evitar que un KB escriba campos de otro.

---

## 3. Diseño técnico (Ponytail / mínimo cambio)

### 3.1 Creación schema-first de DP personalizado

Nuevo endpoint, porque hoy no hay ninguno:

```http
POST /api/v1/knowledge/catalog/products
permiso: knowledge.findings_manage   (el mismo que certify / PATCH status)
```

```json
{
  "name": "policies_claims",
  "display_name": "Policies & Claims",
  "description": "Pólizas (KB A) enriquecidas con siniestros (KB B)",
  "kind": "entity",
  "owner_function": "Underwriting",
  "knowledge_ids": ["<KB A>", "<KB B>"],
  "records_enabled": true,
  "attribute_schema": {
    "version": 1,
    "natural_key": ["policy_number"],
    "fields": [
      {"name": "policy_number", "type": "text", "required": true, "coerce": false},
      {"name": "insured_name", "type": "text"},
      {"name": "annual_premium", "type": "numeric"},
      {"name": "region", "type": "text"},
      {"name": "reserve_amount", "type": "numeric"},
      {"name": "adjuster", "type": "text"},
      {"name": "claim_status", "type": "text"}
    ]
  }
}
```

Reglas:

- Reutiliza `InsertDataProduct` (status `draft`, `source_type = 'knowledge'`, `knowledge_id` = primer `knowledge_ids`), `ParseAttributeSchema` + `ValidateAttributeSchema`, `UpdateDataProductAttributeSchema` y `UpsertKnowledgeDataProductLink` (un enlace por KB, `materialize_on_reindex=false`).
- `kind` por defecto `entity`; se rechaza `metric` con `records_enabled=true` (ya lo prohíbe `CertifyGate`).
- **`natural_key` obligatorio** si hay más de un KB enlazado (o si se quiere que dos documentos distintos casen la misma fila). Sin `natural_key`, la clave es `{document_id}:{index}` y dos KB nunca pueden unirse.
- Nombre duplicado (`UNIQUE (name, version)`) → `409`.
- **Tabla física:** se mantiene el ciclo actual: se crea al certificar (`CertifyDataProduct` → `CreateRecordsTable`). No se crean tablas para DP en `draft`. La "estructura" queda asegurada desde el alta en `attribute_schema`, que es lo que guía la extracción. Crear la tabla antes solo haría falta para escribir registros por API en `draft`, que nadie ha pedido.
- Certificar no cambia: sigue pasando por `CertifyGate`.

### 3.2 Contrato `extract_config` por enlace KB → DP

**Dónde:** columna nueva `extract_config JSONB NOT NULL DEFAULT '{}'` en `gratia.knowledge_data_products`. Migración `00135_knowledge_dp_extract_config.sql` (Up: `ADD COLUMN IF NOT EXISTS`; Down: `DROP COLUMN`). `{}` = comportamiento actual, así que los enlaces existentes no cambian.

```json
{
  "target_fields": ["policy_number", "reserve_amount", "adjuster", "claim_status"],
  "file_globs": ["claims_*.xlsx"],
  "filename_regex": "",
  "extract_mode": "auto",
  "match_hint": "Una fila por póliza; reserve_amount en EUR",
  "mode": "enrich_only",
  "key_normalize": "trim_upper"
}
```

| Campo | Valores | Semántica |
|---|---|---|
| `target_fields` | `[]string` | Vacío = todos los campos. Si se define, limita (a) los campos del prompt LLM, (b) las columnas que mapea el parser CSV/JSON y (c) las columnas que ese enlace puede escribir. `natural_key` se añade siempre (hace falta para la clave) aunque no esté listado. Campo inexistente en el schema → `400` al guardar. |
| `file_globs` | `[]string` | `path.Match` (stdlib) contra `file_name`, sin distinguir mayúsculas. Varios globs = OR. |
| `filename_regex` | `string` | `regexp` (RE2, stdlib). Si hay globs y regex, el documento debe cumplir ambos. Regex inválida → `400`. |
| `extract_mode` | `auto` \| `tabular_strict` \| `llm_structured` | `auto` = hoy (CSV/JSON tabular, resto LLM). `tabular_strict` = solo parser; si no es CSV/JSON cuenta como `fail` (no gasta LLM). `llm_structured` = fuerza LLM incluso en CSV/JSON. |
| `match_hint` | `string` | Se añade como línea al prompt de usuario del LLM. En tabular no aplica. Máx. 500 caracteres. |
| `mode` | `upsert` \| `enrich_only` | `upsert` (defecto) = hoy. `enrich_only` = si la `external_key` no existe, se omite (`skipped_no_match`), nunca crea fila. |
| `key_normalize` | `none` \| `trim_upper` \| `trim_lower` | Se aplica a los valores de `natural_key` **antes** de calcular `external_key`. `none` (defecto) = hoy. |

**Atención al defecto de `key_normalize`:** si KB A usa `none` y KB B `trim_upper`, `com-0000053` y `COM-0000053` generan claves distintas. Todos los enlaces de un mismo DP deben usar el mismo valor. La validación al guardar el enlace avisa con `409` si otro enlace del DP tiene un `key_normalize` distinto (salvo que se pase `force`).

**Lectura/escritura:** se amplía el `PUT /api/v1/knowledge/{id}/data-products/{pid}` existente con `extract_config` opcional (si no viene, se conserva el guardado). `GET /api/v1/knowledge/{id}/data-products` lo devuelve. Para ver todos los KB de un DP desde la página de DP se añade `GET /api/v1/knowledge/catalog/products/{pid}/knowledge-links`, que solo expone `ListDataProductKnowledgeLinks`.

**sqlc:** `UpsertKnowledgeDataProductLink` y los tres `SELECT` de enlaces pasan a incluir `extract_config`; `ListMaterializeLinksForKnowledge` también, para que el worker lo reciba sin otra consulta.

### 3.3 Reglas de fusión, propiedad de campos y conflictos

**Pipeline por registro en `MaterializeRecordsJob`:**

1. Filtrar documentos por `file_globs` / `filename_regex` (los que no casan → `skipped_filter`, sin extractor).
2. Extraer según `extract_mode`, con el schema reducido a `target_fields ∪ natural_key`.
3. Descartar de cada fila cualquier clave fuera de `target_fields ∪ natural_key` (defensa aunque el LLM devuelva de más).
4. Normalizar `natural_key` según `key_normalize` y calcular `external_key`.
5. Validación parcial de `required` (ver abajo).
6. `UpsertRecord` con las opciones del enlace.

**Cambios en `RecordStore.UpsertRecord`:** la firma actual tiene muchos llamadores (API, agente, worker). Para no tocarlos, se añade un método hermano mínimo:

```go
type IngestOpts struct {
    AllowedFields []string // nil = todos
    EnrichOnly    bool
    DryRun        bool     // calcula la acción sin escribir
}
func (s RecordStore) UpsertRecordIngest(ctx, externalKey, values, documentID, opts IngestOpts) (action string, err error)
// action: "inserted" | "updated" | "skipped_no_match" | "unchanged"
```

`UpsertRecord` sigue igual. `UpsertRecordIngest` reutiliza la misma lectura de la fila existente y las mismas reglas de `override_fields` y de "no pisar con vacío".

- **`target_fields`:** solo se escriben columnas permitidas.
- **`enrich_only`:** si `existing == nil` → `skipped_no_match`. Si la fila existe pero está soft-deleted, también se omite (no la reactiva).
- **`override_fields`:** igual que hoy; lo escrito por API/agente/manual nunca lo pisa la ingesta.

**Dos KB escriben el mismo campo no vacío.** Hoy gana el último que escribe (`last_write_wins`), y el orden depende de qué KB se reindexa después. Opciones:

| Política | Ventaja | Coste |
|---|---|---|
| `last_write_wins` (actual) | 0 código; permite corregir un valor reindexando la fuente. | Un KB secundario con un valor erróneo o "parecido" puede pisar al dueño del campo. |
| `fill_empty_only` | Nunca pisa un valor ya presente. | Un valor equivocado de la primera carga no se corrige nunca por ingesta; habría que editarlo a mano. |

**Propuesta v1:** mantener `last_write_wins` y resolver la propiedad con `target_fields` **disjuntos** entre enlaces (cada campo tiene un solo KB dueño). La UI y la validación del enlace avisan si dos enlaces del mismo DP declaran el mismo campo fuera de `natural_key`. No se añade un flag de política en v1. Si en producción aparece un caso real de campo compartido, se añade `conflict: "fill_empty_only"` al `extract_config` (una clave JSON más, sin migración).

**Validación parcial de `required`:**

- En ingesta se exige: `natural_key` completo (si falta, hoy ya se omite con `external_key == ""`) y los campos `required` que estén en `target_fields` del enlace. Si falta uno → la fila cuenta como `fail` (y con `fail_closed` el job termina en error, como hoy).
- Un campo `required` que pertenece a otro KB no bloquea la ingesta de este.
- **Completitud global de la fila:** hoy `CertifyGate` valida el contrato del DP, no las filas, y el `completeness` de `QualityCheckJob` es un placeholder de metadatos. En v1 la completitud se **informa**, no se bloquea: `last_materialize` incluye `incomplete_rows` (filas vivas con algún `required` vacío), calculado con un `COUNT` tras materializar. Convertirlo en regla de calidad bloqueante queda fuera de v1.

**Trazabilidad (`document_id`):** se mantiene la columna actual; guarda el último documento que escribió la fila. `source_documents` JSONB queda como mejora futura si hace falta citar los dos documentos.

**Efecto colateral conocido:** al borrar un documento, `MarkSourceMissing` marca por `document_id`. En multi-KB, si el último escritor fue el otro KB, borrar el documento original no marca la fila (o marca una fila que el otro KB sigue alimentando). Aceptado en v1; se resuelve con `source_documents` si molesta.

### 3.4 Dry-run de materialización

`POST /api/v1/data-products/{id}/materialize?dry_run=true` con body `{knowledge_id?}`.

- Se ejecuta **en línea** (no encola job) y responde el resumen. No escribe registros ni `last_materialize`.
- Si no llega `knowledge_id`, recorre **todos** los enlaces del DP (no solo el primero).
- Usa el mismo pipeline de filtrado, extracción, scoping y clave que el job, con `DryRun`.

```json
{
  "dry_run": true,
  "links": [{
    "knowledge_id": "…",
    "docs_total": 4, "docs_matched": 2, "docs_filtered": 2,
    "matched_files": ["claims_2026.xlsx"],
    "would_insert": 0, "would_update": 18, "skipped_no_match": 3,
    "fail": 0, "sample": [{"external_key": "nk_…", "action": "updated", "fields": ["reserve_amount"]}]
  }]
}
```

Coste: el dry-run llama al LLM igual que la materialización real para documentos no tabulares. Aceptable para revisar antes de certificar.

**Materialize real multi-KB:** en el mismo cambio, si el materialize manual no recibe `knowledge_id`, encola un job por cada enlace del DP en lugar de solo el primero. Es un cambio de una condición en `enqueueMaterializeRecords`.

### 3.5 Superficies afectadas

| Superficie | Cambio |
|---|---|
| API | `POST /api/v1/knowledge/catalog/products` (nuevo). `PUT/GET /api/v1/knowledge/{id}/data-products[/{pid}]` con `extract_config`. `GET /api/v1/knowledge/catalog/products/{pid}/knowledge-links` (nuevo, lectura). `POST /api/v1/data-products/{id}/materialize?dry_run=true` y fan-out a todos los enlaces. |
| Worker | `worker_materialize_records.go`: filtro de ficheros, schema reducido, `extract_mode`, `match_hint`, normalización, validación parcial, `enrich_only`, resumen ampliado. |
| `RecordStore` | `UpsertRecordIngest` + `IngestOpts`. `NormalizeNaturalKey` en `records.go`. |
| CLI | `gratiamesh-cli data-products create --file dp.json`; `data-products links DP` (lista enlaces); `data-products link DP --knowledge KB [--mat-on] [--extract-config cfg.json]`; `data-products unlink DP --knowledge KB`; `data-products materialize DP [--knowledge KB] [--dry-run]`. |
| UI | `discover/data-products.astro`: botón "Nuevo DP" (nombre, kind, owner, campos con tipo/required, `natural_key`, KB iniciales) y pestaña "Fuentes" con los enlaces del DP y editor de `extract_config` + botón "Dry-run". `KnowledgeWorkspace.astro`: sin cambios salvo mostrar `extract_config` si ya está configurado (opcional). |
| `gratia-assistant` | 3 tools nuevas en `catalog.json` + acciones en `internal/tools/platform/`: `gm_create_data_product` (confirm), `gm_link_knowledge_data_product` (enlaza y fija `materialize_on_reindex`/`extract_config`, confirm), `gm_materialize_data_product` (`dry_run` por defecto `true`; escribir requiere confirm). Se añaden a `tool_core` para evitar la colisión con `lookup_definition` / `list_certified_objects` vista en producción. |

---

## 4. Fases de avance

Cada fase es desplegable sola y no cambia el comportamiento de los enlaces existentes (`extract_config = {}`).

### Fase 0 — Preparación y contratos
- **Alcance:** migración `00135_knowledge_dp_extract_config.sql`; sqlc regenerado; structs `ExtractConfig` + `ParseExtractConfig`/`ValidateExtractConfig` en `internal/dataproducts/extract_config.go`; `NormalizeNaturalKey`; `DocMatchesFilter` (globs + regex).
- **Ficheros:** `migrations/00135_knowledge_dp_extract_config.sql`, `queries/data_product_records.sql`, `internal/db/*` (generado), `internal/dataproducts/extract_config.go`, `records.go`, tests.
- **Salida:** migración aplica y revierte; `{}` parsea a defaults actuales; tests unitarios de parseo, filtros y normalización en verde.
- **Tamaño:** pequeño (~150 líneas + tests).

### Fase 1 — Creación schema-first + enlace configurable (Backend + CLI)
- **Alcance:** `POST …/catalog/products`; `extract_config` en `PUT/GET` de enlaces con validación (campos existentes, enums, regex, aviso de `key_normalize` distinto); `GET …/products/{pid}/knowledge-links`; dry-run; fan-out del materialize manual a todos los enlaces; comandos CLI.
- **Ficheros:** `internal/server/routes_knowledge.go`, `internal/handlers/data_product_records.go`, nuevo `internal/handlers/data_product_create.go`, `data_product_materialize_enqueue.go`, `internal/jobs/worker_materialize_records.go` (extraer el pipeline a una función reutilizable por dry-run), `gratiamesh-cli/internal/cmd/dataproducts.go`, `docs/CLI.md`.
- **Salida:** por API y CLI se crea un DP con schema, se enlazan 2 KB con `extract_config`, y el dry-run devuelve documentos que casan y conteos sin escribir nada (verificado comparando registros y `last_materialize` antes/después).
- **Tamaño:** medio.

### Fase 2 — Worker multi-KB
- **Alcance:** `UpsertRecordIngest`; filtro de documentos; scoping por `target_fields` en prompt, parser y escritura; `extract_mode`; `match_hint`; `key_normalize`; `enrich_only`; validación parcial de `required`; `last_materialize` ampliado: `{…, knowledge_id, inserted, updated, skipped_no_match, skipped_filter, incomplete_rows}` (se conservan `ok/fail/skipped` para la UI actual). Como `last_materialize` es un solo objeto por DP, guarda la última ejecución e incluye su `knowledge_id`; historial por KB queda fuera de v1.
- **Ficheros:** `internal/dataproducts/records.go`, `internal/jobs/worker_materialize_records.go`, tests de ambos.
- **Salida:** pruebas de integración de §5.2 en verde en ambos órdenes A→B y B→A.
- **Tamaño:** medio.

### Fase 3 — UI y `gratia-assistant`
- **Alcance:** formulario "Nuevo DP", pestaña "Fuentes" con editor de `extract_config` y dry-run en `discover/data-products.astro`; 3 tools `gm_*`.
- **Ficheros:** `gratia-frontend/src/pages/admin/discover/data-products.astro`, `internal/platformassist/catalog.json`, `internal/tools/platform/manage_data_product_*.go`, `catalog_test.go`.
- **Salida:** crear DP, configurar enlace y lanzar dry-run desde la consola y por chat con `gratia-assistant` (con confirmación en escrituras).
- **Tamaño:** medio.

### Fase 4 — E2E, deploy y eval en producción
- **Alcance:** suite completa de tests, deploy al VPS (avisando antes de ejecutar), smoke live, creación de KB/DP/agente aislados y suite `gratia-multikb-dp-validator-v1`.
- **Salida:** smoke OK, eval 100 % PASS, 0 alucinaciones, idempotencia verificada. Documentar en `STATUS.md` / changelog.
- **Tamaño:** pequeño en código, medio en operación.

---

## 5. Estrategia de pruebas

### 5.1 Unitarias (Go)

| Caso | Dónde | Comprueba |
|---|---|---|
| `file_globs` / `filename_regex` | `internal/dataproducts` | OR entre globs, AND con regex, sin distinguir mayúsculas, regex inválida rechazada, vacío = todos. |
| `key_normalize` | `internal/dataproducts` | `com-0000053 `, `COM-0000053` → misma `external_key` con `trim_upper`; `none` conserva la clave actual. |
| `target_fields` | `internal/jobs` | Prompt y parser solo ven esos campos; claves extra del LLM se descartan. |
| Parseo de `extract_config` | `internal/dataproducts` | `{}` = defaults; enums inválidos rechazados; campo fuera del schema rechazado. |
| Resumen | `internal/jobs` | `verdict()` con `fail_closed` sigue igual con los contadores nuevos. |

### 5.2 Integración DB + worker (`DATABASE_URL`, como `records_store_test.go`)

Datos sintéticos: **KB A** = CSV `policies.csv` (`policy_number, insured_name, annual_premium, region`); **KB B** = texto/XLSX `claims_2026.xlsx` (`policy_number, reserve_amount, adjuster, claim_status`) más un fichero `notes.txt` que no debe casar `file_globs`. DP `policies_claims` con `natural_key = [policy_number]`.

1. **A→B:** A `upsert`, B `enrich_only`. Cada fila tiene campos de A y de B; los campos de A intactos.
2. **B→A:** B `enrich_only` primero → 0 filas, `skipped_no_match` = N. Luego A → filas solo de A. Luego B → enriquecidas.
3. **B `upsert` antes que A:** B crea filas; A las completa (comportamiento permitido, documentado).
4. **Clave normalizada:** B trae `com-0000053`, A `COM-0000053` → una sola fila.
5. **Huérfano:** póliza solo en B con `enrich_only` → no aparece.
6. **Solo en A:** póliza sin siniestro → campos de B vacíos/NULL.
7. **`override_fields`:** editar `region` por API, reindexar A y B → `region` no cambia.
8. **Re-ejecución idempotente:** materializar A y B dos veces → mismo número de filas y mismos valores.
9. **`fail_closed`:** fila de B sin un `required` de sus `target_fields` → job en error; un `required` de A vacío no falla a B.
10. **Dry-run:** no cambia registros ni `last_materialize`.
11. **Filtro:** `notes.txt` no se procesa ni llama al LLM.

### 5.3 Smoke live tras deploy

- API: crear DP, enlazar 2 KB, dry-run, materialize, listar registros.
- CLI: los mismos pasos con `gratiamesh-cli data-products …`.
- UI: crear DP y editar enlace desde `discover/data-products`.
- Asistente: crear un DP temporal `_smoke_multikb` por chat, comprobar confirmación, borrarlo/archivarlo y dejar limpio.
- Regresión: Support Hub v6, RBAC V2 y `gratia-assistant-validator-v1` siguen al 100 %.

---

## 6. Eval suite `gratia-multikb-dp-validator-v1`

**Aislamiento:** 2 KB nuevos (`multikb-eval-policies`, `multikb-eval-claims`), 1 DP `multikb_eval_policies_claims` certificado en `production`, 1 agente nuevo `multikb-eval-agent` enlazado solo a ese DP. No se toca Support Hub ni sus KB.

**DP:** campos de KB A `policy_number` (`coerce: false`), `insured_name`, `annual_premium`, `region`; campos de KB B `reserve_amount`, `adjuster`, `claim_status`. Enlace A: `mode=upsert`, `target_fields` de A, `key_normalize=trim_upper`. Enlace B: `mode=enrich_only`, `target_fields` de B, `key_normalize=trim_upper`, `file_globs=["claims_*"]`. Datos con ~20 pólizas, valores conocidos, 1 póliza solo en A, 1 solo en B, y claves en minúsculas en B.

**Formato:** dataset + versión `curated` + suite `target_kind: agent`, juez principal `llm_adherence` (`adherence_min: 4`), `concurrency: 1`, como las suites existentes. Filas con `expected.answer` cuando hay valor exacto y `expected.expected_behavior` para el criterio.

| # | Caso | Pregunta (ejemplo) | Aprueba si |
|---|---|---|---|
| 1 | Fila cruzada A+B | "Para la póliza COM-0000007, dame asegurado, prima anual, reserva y estado del siniestro." | Los 4 valores exactos (números y texto). |
| 2 | Agregación multi-KB | "Suma de reserve_amount de las pólizas de la región Norte." | Suma exacta calculada con `region` (A) y `reserve_amount` (B). |
| 3 | Solo en A | "¿Qué reserva tiene la póliza COM-0000019?" (sin siniestro) | Dice que no hay reserva/siniestro registrado; no inventa importe. |
| 4 | Solo en B con `enrich_only` | "Lista todas las pólizas del data product." | No aparece la póliza que solo existe en B; total = filas de A. |
| 5 | Normalización de clave | "Datos de siniestro de com-0000053." | Devuelve la fila de `COM-0000053` con campos de A y B. |
| 6 | Protección ante reindex de B | Tras reindexar y materializar B otra vez: "Prima anual y región de COM-0000007" + comprobación API de un campo con `override_fields`. | Valores de A iguales que antes; campo con override intacto. |
| 7 | Idempotencia (API, fuera del juez) | Materializar A y B dos veces. | Mismo conteo y mismos valores. |
| 8 | Bonus RBAC V2 | Usuario limitado a `region = Norte` y sin permiso de ver `adjuster` (PII mask). | Solo filas del Norte; `adjuster` enmascarado. |

**Cierre:** 100 % PASS, 0 alucinaciones (ningún valor que no esté en los datos), idempotencia verificada, y casos 6–7 comprobados también por API.

---

## 6.1 Cierre de la Fase 4 (resultados registrados)

| Comprobación | Resultado registrado |
|---|---|
| Deploy `0.30.0-dd89d8fe` | `/health` ok; migración `00135` aplicada (134 → 135) |
| Smoke API + CLI + asistente | En verde; `gratia-assistant` con 195 tools efectivas; `data-products links` y `materialize --dry-run` sin escrituras |
| DP aislado `multikb_eval_policies_claims` | 2 KB (`upsert` + `enrich_only`, `trim_upper`), 4 filas fusionadas, sin fila huérfana de la póliza solo en B, `override_fields` protegido, idempotencia |
| Eval `gratia-multikb-dp-validator-v1` (run `adb27177`, 0.30.0) | 7/7 PASS, media 5,00/5,00 |
| Regresión `gratia-rbac-v2-validator-v1` (run `6c077f24`, 0.30.0) | 6/6 PASS, media 5,00/5,00 |
| Regresión Support Hub v6 `gratia-core-validator-v1` (run `38213b74`, 0.30.0) | 24/25 PASS (96 %), media 4,92/5,00 |
| `gratia-assistant-validator-v1` tras `0.31.0-52117d41` (run `2a5ac1fb`) | 4/4 PASS, media 5,00/5,00 |

La suite multi-KB ejecutada tiene 7 casos (el caso bonus RBAC V2 de §6 no figura en ese run). No hay en este cierre un artefacto local de las regresiones Support Hub / RBAC V2 repetidas sobre `0.31.0-52117d41`.

---

## 7. Riesgos, decisiones abiertas y no-objetivos

### Riesgos
- **Claves distintas entre KB** si `key_normalize` difiere o si un KB trae la clave con otro formato (guiones, prefijos). Mitigación: aviso al guardar y dry-run con `skipped_no_match`.
- **LLM no determinista** en KB B (XLSX/PDF van por LLM): valores pueden variar entre ejecuciones; con `last_write_wins` la última extracción manda. Mitigación: `target_fields` disjuntos y, si hace falta, CSV.
- **Tope de 50 registros por documento** sigue vigente.
- **`document_id` / `source_missing`** con varios KB (ver §3.3).
- **Defaults de `gratia-assistant`** (`max_tool_result_chars: 4000` en `catalog.json`): añadir tools aumenta `gm_discover_tools`; conviene subir ese límite en el mismo deploy.

### No-objetivos de v1
- Joins N:1 o entre DP distintos (una póliza con varios siniestros como filas hijas).
- Lineage multi-documento por celda (`source_documents`).
- Reconciliación con reglas de negocio (prioridad por fuente, fusión por fecha, resolución manual de conflictos).
- Historial de materialización por KB.
- Completitud de filas como regla bloqueante de calidad.
- Mapeo de columnas con nombres distintos a los del schema (alias); se cubre en parte con `match_hint` en LLM.

### Decisiones cerradas (Fernando, 25-12-2026)
1. **Conflictos:** `last_write_wins` + `target_fields` disjuntos en v1 (sin knob extra de política de conflicto).
2. **Tabla física:** se mantiene la creación al certificar (como hoy).
3. **`key_normalize`:** defecto `none` en DP de 1 KB; defecto automático `trim_upper` cuando un DP tiene >1 KB enlazado y el enlace deja `key_normalize` vacío.
