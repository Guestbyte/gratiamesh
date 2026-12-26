# Plan Técnico: Data Products (+ PII y Glosario) por API CRUD Gobernada, Gratia como IdP (OAuth 2.0 + PKCE) y Servidor MCP

> Actualización 0.36.0: las lecturas externas REST y MCP exigen estado `production`/`published`. La búsqueda híbrida SQL + RAG se describe en [PLAN_HYBRID_SQL_RAG_DP.md](PLAN_HYBRID_SQL_RAG_DP.md).

## 1. Decisiones cerradas

1. **Gratia como IdP para frontends externos (SPA o SSR):** OAuth 2.0 Authorization Code + PKCE (RFC 7636, `S256` obligatorio para clientes públicos). El usuario interno de Gratia (admin o estándar) se autentica en Gratia, autoriza la aplicación registrada y el frontend obtiene un Bearer JWT de acceso corto (`15m` por defecto, configurable con `GRATIA_OAUTH_ACCESS_TOKEN_TTL`) + refresh token rotatorio opaco con detección de reuso. La cookie `SameSite=Strict` de la consola interna no se relaja; las llamadas cross-origin usan `Authorization: Bearer` (inmune a CSRF) con CORS por allowlist explícita.
2. **Escritura sobre columna PII enmascarada:** rechazo estricto con `403 Forbidden` (`masked_column_write_forbidden`) cuando un usuario sin permiso de unmask intenta escribir una columna en `Scope.MaskedCols`. Evita sobrescribir PII real con valores enmascarados en round-trips de formularios.
3. **SQL Data Products (`source_type='sql_query'`):** estrictamente solo lectura vía `POST /api/v1/data-products/{id}/query` (reutilizando `sqlaccess.Execute` + `BuildRecordScope` + `audit.Record`). CRUD completo únicamente en DPs materializados (`records_enabled=true`) en estado de producción; Metric DPs exponen solo definición/contrato.
4. **API Keys (`sl_*`) acotadas y endurecidas:** `gratia.api_keys` añade `scopes TEXT[]` (`dp:read`, `dp:write`, `glossary:read`, `mcp`) y `allowed_dp_ids UUID[]` (ambos `NULL` por defecto para retrocompatibilidad), y `UserFromAPIKey` valida `expires_at`. Nunca se entregan `sl_*` a navegadores.
5. **Servidor MCP gobernado (`POST /api/v1/mcp`):** Streamable HTTP JSON-RPC 2.0 (`2025-03-26`) stateless, sin añadir SDK externo. Expone lectura completa y habilita herramientas de escritura (`upsert_record`, `patch_record`, `delete_record`) únicamente si el token/usuario combina `data_products.records_write` + scope `dp:write` + `resource_acl.write` en el DP destino.

---

## 2. Análisis de seguridad (IdP OAuth 2.0 + PKCE y API Keys `sl_*`)

### OAuth 2.0 Authorization Code + PKCE (RFC 7636 / RFC 8414 / RFC 7009)
- **Intercepción de `code` / open redirect:** `redirect_uri` se valida por coincidencia exacta contra `oauth_clients.redirect_uris` (nunca prefijos ni wildcards). `code_challenge_method=S256` es obligatorio; los códigos son de un solo uso (32 bytes aleatorios, almacenados como SHA-256) y caducan a los 60 segundos. El reuso de un `code` ya consumido revoca toda la familia de refresh tokens emitida por ese código.
- **Robo o reuso de refresh token:** cada `grant_type=refresh_token` rota el token (genera un nuevo token opaco y marca el anterior con `replaced_by_hash` y `revoked_at`). Si se presenta un refresh token ya rotado o revocado, se revoca **toda la familia** (`family_id`) para forzar re-autenticación.
- **No escalación de privilegios (intersección):** el claim `scope` del JWT de OAuth (y los `scopes`/`allowed_dp_ids` de una `sl_*`) **solo puede estrechar** los permisos efectivos del usuario; siempre se intersecan con RBAC (`rbac.RequirePermission`), `resource_acl`, RLS (`data_product_row_rules`) y masking PII (`pii_registry`).
- **Revocación global:** `gratia.users.token_version` (claim `tv`) se valida en el middleware de auth y se incrementa en cambio de contraseña o revocación forzada.
- **CORS y DNS rebinding:** middleware `cors.go` con allowlist explícita (`GRATIA_CORS_ALLOWED_ORIGINS` + `oauth_clients.allowed_origins` activos), `Vary: Origin`, nunca `*` con credenciales. El endpoint MCP rechaza cabeceras `Origin` no autorizadas para bloquear ataques de DNS rebinding desde navegadores.

### Seguridad de `sl_*` API keys
- Expiración aplicada en `UserFromAPIKey` (`expires_at <= now()` → `401`), sin mantener claves caducadas en caché más allá de su `expires_at`.
- Scopes y `allowed_dp_ids` propagados en el contexto de auth y comprobados en los endpoints de DP CRUD/query, Glosario y MCP.
- Creación y revocación de claves auditadas vía `audit.Record`.

---

## 3. Modelo de almacenamiento e índices en PostgreSQL 18

Los DPs materializados viven en tablas físicas tipadas por DP bajo `gratia_records.<relation>` (no en una tabla JSONB compartida), escalando cómodamente a 1M–10M filas/DP con estas mejoras:
- **Filtros tipados sin cast `::text`:** `recordWhere` coerciona los filtros de igualdad/rango según `attribute_schema` para que el planificador use índices B-tree en `int`, `bigint`, `numeric`, `float`, `boolean`, `date`, `timestamptz` y `uuid`.
- **Keyset pagination:** índice parcial `(updated_at DESC, id DESC) WHERE deleted_at IS NULL` + soporte de `?cursor=...&limit=...&include_total=false` (compatibilidad mantenida con `offset`).
- **Unicidad real y búsqueda opt-in:** `f.Unique == true` crea `CREATE UNIQUE INDEX ... WHERE deleted_at IS NULL`; `index: "gin"` crea `GIN (col jsonb_path_ops) WHERE deleted_at IS NULL` para `jsonb`; `index: "trgm"` crea `GIN (col gin_trgm_ops) WHERE deleted_at IS NULL` para `text` (con `pg_trgm`).
- **Índices automáticos para RLS:** al guardar reglas en `data_product_row_rules`, se asegura un índice B-tree parcial sobre las columnas referenciadas.
- **Protección de lectura:** `SET LOCAL statement_timeout = '10000'` (10s) en consultas de lectura/agregación.

---

## 4. Superficie REST y contrato MCP

### REST v1 (documentada en `/openapi.json`)
- **Records CRUD y agregación (DPs materializados):**
  - `GET /api/v1/data-products/{id}/records` (keyset `cursor`, `limit`, `sort`, `search`, `include_total`, filtros tipados; compatibilidad `offset`).
  - `GET /api/v1/data-products/{id}/records/{rid}` (cabecera `ETag`).
  - `POST /api/v1/data-products/{id}/records` (transaccional, validación estricta de `attribute_schema`, `403` en PII enmascarada, `If-Match` → `412`, `MaxBytesReader` 1 MiB, `ETag`).
  - `PATCH /api/v1/data-products/{id}/records/{rid}` (solo producción, no resucita borrados → `404`, `If-Match` → `412`, `audit.Record`, `WhereSQL` en `ClearOverrides`).
  - `DELETE /api/v1/data-products/{id}/records/{rid}` (solo producción, RLS, `audit.Record`).
  - `POST /api/v1/data-products/{id}/aggregate` (agregaciones gobernadas con `RecordScope`).
- **SQL DP Query (solo lectura):**
  - `POST /api/v1/data-products/{id}/query` (`sqlaccess.Execute` + `BuildRecordScope` + `ConsumptionAllowed` + `audit.Record`).
- **Glosario:** `GET/POST/PATCH/DELETE /api/v1/knowledge/catalog/glossary...` con enforcement de scope `glossary:read` / `dp:write`.
- **API Keys acotadas:** `GET/POST /api/v1/auth/api-keys`, `DELETE /api/v1/auth/api-keys/{id}`.
- **OAuth 2.0 IdP + PKCE:**
  - `GET /.well-known/oauth-authorization-server`
  - `GET/POST /api/v1/oauth/authorize`
  - `POST /api/v1/oauth/token`
  - `POST /api/v1/oauth/revoke`
  - `GET/POST /api/v1/admin/oauth-clients`, `PATCH/DELETE /api/v1/admin/oauth-clients/{id}`

### Servidor MCP (`POST /api/v1/mcp`, Streamable HTTP `2025-03-26`)
- Métodos: `initialize`, `notifications/initialized`, `ping`, `tools/list`, `tools/call`, `resources/list`, `resources/read`.
- Tools de lectura: `list_data_products`, `describe_data_product`, `list_records`, `get_record`, `aggregate_records`, `query_sql_data_product`, `lookup_glossary`, `list_glossary`.
- Tools de escritura (visibles y ejecutables solo con `data_products.records_write` + scope `dp:write`): `upsert_record`, `patch_record`, `delete_record`.
- Resources: `gratia://data-products/{id}/schema`, `gratia://glossary/{term}`.
- Toda invocación de tool se audita con `channel: "mcp"`.
