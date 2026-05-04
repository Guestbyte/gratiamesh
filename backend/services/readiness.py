"""
Comprobaciones de readiness (DB app, catálogo SQLite, PostgreSQL opcional).
"""

from __future__ import annotations

from sqlalchemy import text

from backend.core.database import get_engine, get_postgres_engine, get_sqlite_engine
from backend.schemas.health import ReadyChecks


def run_readiness_checks() -> tuple[bool, ReadyChecks, str | None]:
    """
    Ejecuta SELECT 1 en cada motor relevante.

    Returns:
        (all_ok, checks, error_summary) — error_summary solo si hay fallo (texto corto).
    """
    errors: list[str] = []

    app_ok = False
    try:
        engine = get_engine()
        with engine.connect() as conn:
            conn.execute(text("SELECT 1"))
        app_ok = True
    except Exception as e:
        errors.append(f"app_database: {e!s}")

    catalog_ok = False
    try:
        sqlite_eng = get_sqlite_engine()
        with sqlite_eng.connect() as conn:
            conn.execute(text("SELECT 1"))
        catalog_ok = True
    except Exception as e:
        errors.append(f"catalog_database: {e!s}")

    pg_engine = get_postgres_engine()
    pg_ok: bool | None = None
    if pg_engine is not None:
        try:
            with pg_engine.connect() as conn:
                conn.execute(text("SELECT 1"))
            pg_ok = True
        except Exception as e:
            pg_ok = False
            errors.append(f"postgresql: {e!s}")

    checks = ReadyChecks(
        app_database=app_ok,
        catalog_database=catalog_ok,
        postgresql=pg_ok,
    )

    # Falla si app o catálogo no responden; PostgreSQL solo cuenta si está configurado.
    critical_ok = app_ok and catalog_ok
    if pg_engine is not None:
        critical_ok = critical_ok and (pg_ok is True)

    summary = "; ".join(errors) if errors else None
    return critical_ok, checks, summary
