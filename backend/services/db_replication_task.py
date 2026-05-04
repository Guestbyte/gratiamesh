"""
Bucle de replicación SQLite ↔ PostgreSQL (intervalo desde topología en catálogo).
"""

from __future__ import annotations

import asyncio
import threading
from datetime import datetime, timezone

import logfire

from backend.services.scheduled_task_control import (
    TASK_REPLICATION,
    is_task_paused_quick,
)

_lock = threading.Lock()
_last_replication_at_utc: datetime | None = None
_last_replication_detail: str | None = None
_last_replication_ok: bool | None = None
_last_replication_error: str | None = None


def get_last_replication_snapshot() -> tuple[
    datetime | None, str | None, bool | None, str | None
]:
    with _lock:
        return (
            _last_replication_at_utc,
            _last_replication_detail,
            _last_replication_ok,
            _last_replication_error,
        )


def run_replication_once_silently() -> None:
    global _last_replication_at_utc, _last_replication_detail
    global _last_replication_ok, _last_replication_error
    try:
        from backend.services.db_replication import run_data_replication

        ok, msg, n = run_data_replication()
        detail = f"{msg} ({n} rows)" if ok else msg
        with _lock:
            _last_replication_at_utc = datetime.now(timezone.utc)
            _last_replication_detail = detail[:500]
            _last_replication_ok = ok
            _last_replication_error = None if ok else (msg[:500] if msg else "failed")
        if ok and n:
            logfire.info("db replication: {detail}", detail=detail)
        elif not ok and msg:
            logfire.warning("db replication skipped/failed: {msg}", msg=msg)
    except Exception as e:
        logfire.exception("db replication task failed")
        try:
            from backend.services.system_events import emit_task_failed

            emit_task_failed("db_replication", error=f"{type(e).__name__}: {e}")
        except Exception:
            pass
        with _lock:
            _last_replication_at_utc = datetime.now(timezone.utc)
            _last_replication_detail = None
            _last_replication_ok = False
            _last_replication_error = f"{type(e).__name__}: {e}"[:500]


async def run_db_replication_loop() -> None:
    await asyncio.sleep(0)

    from backend.core.database import get_catalog_session_local
    from backend.services.database_topology import get_or_create_topology

    logfire.info("background task started: db_sqlite_postgres_replication")
    while True:
        interval = 3600
        enabled = False
        cat = get_catalog_session_local()()
        try:
            topo = get_or_create_topology(cat)
            interval = max(
                60, min(topo.replication_interval_seconds or 3600, 7 * 24 * 3600)
            )
            enabled = bool(topo.replication_enabled)
        finally:
            cat.close()

        logfire.debug(
            "db replication tick: enabled={enabled} interval_s={interval}",
            enabled=enabled,
            interval=interval,
        )
        if enabled and not is_task_paused_quick(TASK_REPLICATION):
            await asyncio.to_thread(run_replication_once_silently)
        elif enabled:
            logfire.debug("db replication skipped: paused by user")
        else:
            logfire.debug("db replication skipped: replication_enabled=false")

        await asyncio.sleep(interval)
