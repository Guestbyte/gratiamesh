"""
Replicación de datos de aplicación entre SQLite (fichero local) y PostgreSQL externo.

No replica tablas de catálogo (external_database_connections, database_topology).
"""

from __future__ import annotations

import logging
from datetime import datetime, timezone

from sqlalchemy import MetaData, Table, delete, insert, select, text
from sqlalchemy.engine import Engine

logger = logging.getLogger(__name__)

# Orden respetando FKs (padres antes que hijos en INSERT).
APP_TABLE_ORDER: list[str] = [
    "users",
    "sessions",
    "audit_settings",
    "audit_events",
    "llms",
    "subscriptions",
    "storage_sources",
    "storage_purpose_bindings",
]

_TABLES_WITH_SERIAL_ID = frozenset(
    {
        "users",
        "audit_settings",
        "audit_events",
        "llms",
        "subscriptions",
        "storage_sources",
        "storage_purpose_bindings",
    }
)


def _reset_postgres_sequences(dest_engine: Engine) -> None:
    if dest_engine.dialect.name != "postgresql":
        return
    with dest_engine.begin() as conn:
        for t in _TABLES_WITH_SERIAL_ID:
            try:
                conn.execute(
                    text(
                        f"SELECT setval(pg_get_serial_sequence('{t}', 'id'), "
                        f"COALESCE((SELECT MAX(id) FROM {t}), 1))"
                    )
                )
            except Exception:
                logger.debug("setval skip for %s", t, exc_info=True)


def _clear_all_destination(dest_engine: Engine) -> None:
    """Borra todas las tablas de aplicación en orden inverso a las FK."""
    for table_name in reversed(APP_TABLE_ORDER):
        dm = MetaData()
        dt = Table(table_name, dm, autoload_with=dest_engine)
        with dest_engine.begin() as dconn:
            dconn.execute(delete(dt))


def _insert_table_from_source(
    src_engine: Engine, dest_engine: Engine, table_name: str
) -> int:
    sm = MetaData()
    dm = MetaData()
    st = Table(table_name, sm, autoload_with=src_engine)
    dt = Table(table_name, dm, autoload_with=dest_engine)
    col_names = [c.name for c in dt.columns]

    with src_engine.connect() as sconn:
        rows = sconn.execute(select(st)).fetchall()

    if not rows:
        return 0

    with dest_engine.begin() as dconn:
        for row in rows:
            m = {k: row._mapping[k] for k in col_names if k in row._mapping}
            dconn.execute(insert(dt), m)
    return len(rows)


def run_data_replication() -> tuple[bool, str, int]:
    """
    Replica tablas de aplicación según topología:
    - primary sqlite → copia hacia PostgreSQL (réplica externa).
    - primary postgresql → copia hacia SQLite (réplica local).

    Returns: (ok, message, rows_copied)
    """
    from backend.core.database import (
        get_catalog_session_local,
        get_postgres_engine,
        get_sqlite_engine,
    )
    from backend.models.catalog import DatabaseTopology
    from backend.services.database_topology import get_or_create_topology

    sqlite_engine = get_sqlite_engine()
    pg_engine = get_postgres_engine()

    cat = get_catalog_session_local()()
    try:
        topo = get_or_create_topology(cat)
        if not topo.external_connection_id or pg_engine is None:
            return (
                False,
                "PostgreSQL no configurado o sin motor (asocia una conexión en topología)",
                0,
            )
        if not topo.replication_enabled:
            return False, "Replicación desactivada en topología", 0

        if topo.primary_kind == "sqlite":
            src, dest = sqlite_engine, pg_engine
            direction = "sqlite → postgresql"
        elif topo.primary_kind == "postgresql":
            src, dest = pg_engine, sqlite_engine
            direction = "postgresql → sqlite"
        else:
            return False, f"primary_kind desconocido: {topo.primary_kind}", 0

        try:
            _clear_all_destination(dest)
        except Exception as e:
            msg = f"Error vaciando destino ({direction}): {e}"
            logger.exception(msg)
            return False, msg, 0

        total = 0
        for tbl in APP_TABLE_ORDER:
            try:
                n = _insert_table_from_source(src, dest, tbl)
                total += n
            except Exception as e:
                msg = f"Error en tabla {tbl} ({direction}): {e}"
                logger.exception(msg)
                return False, msg, total

        _reset_postgres_sequences(pg_engine)

        topo.last_replication_at = datetime.now(timezone.utc)
        topo.last_replication_message = f"OK ({direction}), {total} filas"
        topo.last_replication_rows = total
        cat.commit()
        return True, topo.last_replication_message or "ok", total
    except Exception as e:
        logger.exception("replication failed")
        try:
            topo = cat.get(DatabaseTopology, 1)
            if topo:
                topo.last_replication_at = datetime.now(timezone.utc)
                topo.last_replication_message = str(e)
                cat.commit()
        except Exception:
            cat.rollback()
        return False, str(e), 0
    finally:
        cat.close()


def test_postgres_url(url: str) -> tuple[bool, str]:
    """Comprueba SELECT 1 (sin persistir en topología)."""
    from sqlalchemy import create_engine as ce

    e = None
    try:
        e = ce(url, pool_pre_ping=True)
        with e.connect() as c:
            c.execute(text("SELECT 1"))
        return True, "Connected"
    except Exception as ex:
        return False, str(ex)
    finally:
        if e is not None:
            e.dispose()
