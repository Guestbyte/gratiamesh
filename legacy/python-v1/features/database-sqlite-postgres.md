# SQLite ↔ PostgreSQL en SofIA Light

## Arquitectura

| Componente | Dónde vive |
|------------|------------|
| **Catálogo** (`external_database_connections`, `database_topology`) | Siempre en el SQLite configurado por `DATABASE_URL` (fichero local, p. ej. `./data/sofia.db`). |
| **Datos de aplicación** (`users`, `sessions`, `llms`, `subscriptions`, `audit_*`, `storage_*`) | En el motor **principal**: el mismo SQLite o un PostgreSQL externo según `database_topology.primary_kind`. |

- `get_db()` / `get_session_local()` → motor **principal** (app).
- `get_catalog_db()` / `get_catalog_session_local()` → **siempre** SQLite (catálogo).

Tras cambiar topología o conexión desde la API, se llama a `reinit_app_engines()` para recrear el pool PostgreSQL y la `Session` de app.

## Topología

- **`primary_kind = sqlite`**: lectura/escritura en el fichero SQLite; PostgreSQL registrado actúa como **réplica** si la replicación está activa (copia **SQLite → PostgreSQL**).
- **`primary_kind = postgresql`**: lectura/escritura en PostgreSQL; el SQLite local recibe copias **PostgreSQL → SQLite** cuando la replicación está activa.

`external_connection_id` debe apuntar a un registro en `external_database_connections` cuando el primary es PostgreSQL.

## Replicación programada

- Bucle en segundo plano (`run_db_replication_loop`): intervalo = `database_topology.replication_interval_seconds` (mínimo 60 s).
- Desactivar bucle: `DISABLE_DB_REPLICATION_LOOP=1`.
- La replicación **solo** corre si `replication_enabled` es true en topología y existe motor PostgreSQL.
- Estrategia: **vaciar** tablas de destino (orden inverso a FK) e **insertar** filas desde el origen (orden directo). No es sincronización incremental ni merge conflictivo.

## Compatibilidad de tipos (réplica)

| Tipo / caso | SQLite | PostgreSQL | Replicable |
|-------------|--------|------------|------------|
| Enteros, texto, booleanos, fechas, `REAL`/`Float` | Sí | Sí | Sí (modelos actuales) |
| `JSON` (columnas `extra`, `user_ids`, `roles`) | JSON/TEXT | `JSON`/`JSONB` según dialecto | Sí con `sqlalchemy.JSON` |
| Autoincrement / `SERIAL` | `INTEGER PK` | `SERIAL` | Sí; tras copia se ajustan secuencias en PG con `setval` |
| **pgvector** / `vector(n)` | No nativo en SQLite | Extensión en PG | **No** en el esquema actual de gratiamesh; si se añaden columnas vectoriales en PG, habría que excluirlas de la réplica o usar solo PG como primary |
| Tipos solo-PostgreSQL (enum nativo, arrays, etc.) | No | Sí | Requerirían mapeo explícito; **no** usados hoy |

**Resumen:** el esquema actual de SofIA Light es portable entre SQLite y PostgreSQL. Lo que **no** se puede replicar de forma trivial son extensiones que no existen en ambos motores (p. ej. **vector** / pgvector en columnas que SQLite no puede almacenar igual).

## Tablas replicadas

Orden lógico: `users` → `sessions` → `audit_settings` → `audit_events` → `llms` → `subscriptions` → `storage_sources` → `storage_purpose_bindings`.

**No** se replican las tablas de catálogo: la configuración de conexión permanece solo en SQLite.

## API

Base `/api/v1/database/`: `topology`, `connections`, `test-connection`, `replication/run` (ver OpenAPI).

## Dependencia

- `psycopg[binary]` (psycopg3) para el dialecto `postgresql+psycopg://`.
