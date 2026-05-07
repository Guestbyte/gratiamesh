# Plan de Trabajo: Pool Config PostgreSQL + Migración a psycopg3

## Contexto
El backend de GratiaMesh usa actualmente SQLAlchemy 2.x síncrono con psycopg2 para PostgreSQL. Se solicita:
1. Hacer configurable la pool size de PostgreSQL desde la UI de admin.
2. Migrar de psycopg2 a psycopg3.

## Estado Actual

### Opción A: Pool Configurable (UI Admin) — ✅ COMPLETADO
- [x] Añadir columnas `pg_pool_size`, `pg_max_overflow`, `pg_pool_recycle` al modelo `AppSettings`
- [x] Añadir campos correspondientes a `AppSettingsResponse` y `AppSettingsUpdate` schemas
- [x] Actualizar `app_settings_service.py` para manejar los nuevos campos
- [x] Añadir migración condicional en `database.py` (`_migrate_app_settings_pg_pool`)
- [x] Actualizar `_ensure_postgres_engine_from_topology()` para leer config desde app_settings
- [x] Actualizar frontend `settings.astro` para mostrar/editar pool config

### Opción B: Migración psycopg2 → psycopg3 — ✅ COMPLETADO
- [x] Actualizar `requirements.txt`: reemplazar `psycopg2-binary` por `psycopg[binary]>=3.1.0`
- [x] Actualizar `build_postgres_url()` para usar `postgresql+psycopg://` en vez de `postgresql+psycopg2://`
- [x] Actualizar `knowledge_vector_store.py` (PgVectorKnowledgeStore) para usar `psycopg` v3
- [x] Actualizar `vector_endpoint_probe.py` (`probe_pgvector`) para usar `psycopg`
- [x] Actualizar `datasource_probe.py` para reconocer dialecto `psycopg` en lugar de `psycopg2`
- [x] Actualizar documentación (`features/database-sqlite-postgres.md`, `README.md`)
- [x] Verificar Dockerfile (Debian bookworm ya incluye libpq, psycopg3 binary wheel no requiere cambios)

## Detalles de Implementación

### Pool Defaults
```
pg_pool_size: 20 (default, rango 1–500)
pg_max_overflow: 30 (default, rango 0–500)
pg_pool_recycle: 300 (default, rango 30–3600, en segundos)
```

### Integración con Topología
`_ensure_postgres_engine_from_topology()` lee `app_settings` desde el catálogo SQLite y aplica los valores de pool tuning al crear el motor PostgreSQL via `create_engine(..., pool_size=..., max_overflow=..., pool_recycle=...)`.

### Frontend
Nueva sección "PostgreSQL pool tuning" en el panel de App Settings con tres campos numéricos: Pool size, Max overflow, Pool recycle (seconds). Se envían junto con el resto de app settings en el PATCH `/api/v1/app-settings`.

### psycopg3 Cambios
- URL: `postgresql+psycopg://`
- `PgVectorKnowledgeStore` usa `psycopg` + `psycopg.types.json.Jsonb` en lugar de `psycopg2.extras.Json`
- `vector_endpoint_probe` usa `psycopg.connect()`
- `datasource_probe` acepta `psycopg` como dialecto/driver

## Tests Pendientes
- [ ] Ejecutar tests backend con `make test-backend`
- [ ] Verificar que la migración `_migrate_app_settings_pg_pool` corre sin error sobre SQLite `:memory:`
- [ ] Verificar que el PATCH de app settings acepta los nuevos campos de pool
