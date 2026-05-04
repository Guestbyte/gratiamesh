# Almacenamiento S3 / MinIO en SofIA Light — implementación

## Objetivo

Permitir dar de alta **varias fuentes** de almacenamiento compatibles con S3 (p. ej. MinIO), con **credenciales y endpoint** configurables, y **asignar por propósito** qué bucket (y prefijo de clave) usa cada caso de uso — alineado con la idea de SofIA completo (`S3_BUCKET_USERS`, `S3_BUCKET_ASSETS`, `S3_BUCKET_SCRIPTS` y uso de MinIO en knowledge files vía `s3_client`).

## Backend (FastAPI)

### Persistencia (SQLite)

- **`storage_sources`**: nombre único, `endpoint_url`, `region`, `use_ssl`, `addressing_style` (`path` para MinIO típico, `virtual` para estilo AWS), credenciales cifradas (`access_key_encrypted`, `secret_key_encrypted`), `created_at`.
- **`storage_purpose_bindings`**: un registro por **propósito** (`purpose` único): `chat_context`, `avatars`, `scripts`, `knowledge`; cada uno apunta a un `storage_source_id`, `bucket_name` y `object_prefix` opcional.

Las credenciales se cifran en reposo con **Fernet** usando una clave derivada de `SOFIA_LIGHT_SECRET_KEY` (por defecto de desarrollo en código; en producción debe definirse la variable). Ver `backend/core/crypto_secrets.py`.

### API REST (`/api/v1/storage/…`)

| Método | Ruta | Descripción |
|--------|------|-------------|
| GET | `/storage/sources` | Lista fuentes (sin secretos; `has_credentials`) |
| POST | `/storage/sources` | Crea fuente |
| PUT | `/storage/sources/{id}` | Actualiza; si no se envían access/secret, se mantienen los guardados |
| DELETE | `/storage/sources/{id}` | Elimina fuente (cascade en bindings) |
| GET | `/storage/bindings` | Lista asignaciones propósito → bucket |
| PUT | `/storage/bindings` | **Reemplaza** todas las asignaciones (lista vacía = ninguna) |
| POST | `/storage/test-connection` | Prueba credenciales **sin guardar** (opcional `bucket_name` → HeadBucket; si no, ListBuckets) |
| POST | `/storage/sources/{id}/test-connection` | Prueba la fuente ya guardada (query opcional `bucket_name`) |

Código principal: `backend/api/storage_routes.py`, registro en `backend/api/__init__.py` (`prefix=/storage`).

### Uso futuro (uploads)

- `backend/services/storage_crud.resolve_purpose(db, purpose)` resuelve fuente + credenciales + bucket + prefijo.
- `backend/services/storage_files.put_bytes_for_purpose(...)` sube bytes con `put_object` al bucket/prefijo resuelto (para endpoints futuros: contexto de chat, avatares, scripts, knowledge).

Cliente S3 dinámico: `backend/services/s3_dynamic.py` (boto3, `botocore` Config con `addressing_style`).

### Dependencias

- `boto3`, `cryptography` en `backend/requirements.txt`.

### Tests

- `backend/tests/test_storage_api.py`: CRUD de fuentes, bindings, error si el `storage_source_id` no existe, test-connection sin MinIO real (respuesta estructurada).

### Otros

- Corregido import faltante de `build_openai_models_list_response` en `backend/api/__init__.py` (evitaba fallo al cargar el router de `/api/v1/models`).
- `backend/conftest.py`: en tests se recrean también las tablas de storage para aislamiento.

## Frontend (Astro)

- En **Settings** (`frontend/src/pages/settings.astro`): acordeón **“Storage (S3 / MinIO)”** (después de **Users**).
- Tabla de fuentes: crear/editar/borrar, probar conexión (usa bucket opcional del formulario superior).
- Modal de alta/edición: endpoint, región, SSL, estilo de direccionamiento, claves, prueba de conexión antes de guardar.
- Tabla **Purpose → bucket mapping** para los cuatro propósitos; botón **Save mappings** hace `PUT /api/v1/storage/bindings`.
- Apertura por `?panel=storage` o `#storage` (mismo patrón que usuarios).

## Paridad con SofIA “completo”

- SofIA backend usa un único cliente S3 desde **variables de entorno** y buckets por uso (`get_bucket_users`, `get_bucket_assets`, `get_bucket_scripts`) en `backend/src/utils/s3_client.py`.
- SofIA Light generaliza esto a **múltiples conexiones** y **mapeo explícito por propósito** en base de datos, preparando los mismos tipos de contenido sin depender solo de env.

## Cómo validar

- `make test-backend` desde `gratiamesh` (pytest en `backend/`).
- UI: login admin → Settings → abrir acordeón Storage.
