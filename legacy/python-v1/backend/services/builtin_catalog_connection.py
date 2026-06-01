"""
Conexión sintética id=0: catálogo local (siempre el SQLite de DATABASE_URL).

No existe fila en `external_database_connections`; se expone en GET /database/connections
para que el listado refleje todas las bases usadas por la app. No se puede borrar ni editar vía API.
"""

from __future__ import annotations

from datetime import datetime, timezone
from pathlib import Path
from typing import Literal

from sqlalchemy import text
from sqlalchemy.engine.url import make_url

from backend.core.config import Settings
from backend.core.database import get_sqlite_engine
from backend.schemas.database_cluster import ExternalDatabaseConnectionResponse

BUILTIN_CATALOG_CONNECTION_ID = 0


def build_builtin_catalog_connection_response(
    settings: Settings,
) -> ExternalDatabaseConnectionResponse:
    """Describe el fichero / URL del catálogo (mismo motor que `get_catalog_db`)."""
    raw = settings.database_url
    u = make_url(raw)

    if u.drivername == "sqlite":
        db_part = (u.database or "").strip()
        if not db_part or db_part == ":memory:":
            db_display = ":memory:"
            created = datetime.now(timezone.utc)
        else:
            db_display = db_part
            p = Path(db_part)
            try:
                if p.is_file():
                    created = datetime.fromtimestamp(p.stat().st_mtime, tz=timezone.utc)
                else:
                    created = datetime.now(timezone.utc)
            except OSError:
                created = datetime.now(timezone.utc)
        host_display = "(catalog file)"
        kind_lit: Literal["sqlite", "postgresql"] = "sqlite"
    else:
        # URL no sqlite (poco habitual para catálogo); mostrar URL acotada
        db_display = str(raw)[:512]
        host_display = "(catalog)"
        created = datetime.now(timezone.utc)
        kind_lit = "postgresql"

    return ExternalDatabaseConnectionResponse(
        id=BUILTIN_CATALOG_CONNECTION_ID,
        name="SofIA catalog" + (" (SQLite)" if kind_lit == "sqlite" else ""),
        host=host_display,
        port=0,
        db_user="—",
        database=db_display,
        sslmode="disable",
        last_test_ok=None,
        last_test_message=None,
        created_at=created,
        kind=kind_lit,
        is_builtin=True,
    )


def test_catalog_sqlite_engine() -> tuple[bool, str]:
    """Comprueba que el motor SQLite del catálogo responde."""
    try:
        eng = get_sqlite_engine()
        with eng.connect() as conn:
            conn.execute(text("SELECT 1"))
        return True, "Catalog database OK"
    except Exception as e:
        return False, str(e)[:1000]
