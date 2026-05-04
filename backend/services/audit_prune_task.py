"""
Tarea periódica: purga de eventos de auditoría según `audit_settings`.
"""

from __future__ import annotations

import asyncio
import threading
from datetime import datetime, timezone

import logfire

from backend.services.scheduled_task_control import TASK_AUDIT, is_task_paused_quick


_lock = threading.Lock()
_last_prune_at_utc: datetime | None = None
_last_prune_deleted: int | None = None
_last_prune_ok: bool | None = None
_last_prune_error: str | None = None


def _get_prune_config_from_db() -> tuple[bool, int]:
    """(prune_enabled, interval_seconds) desde audit_settings."""
    try:
        from backend.core.database import get_session_local
        from backend.services.audit_service import get_audit_settings

        SessionLocal = get_session_local()
        db = SessionLocal()
        try:
            s = get_audit_settings(db)
            interval = max(60, min(s.prune_interval_seconds or 3600, 7 * 24 * 3600))
            return (bool(s.prune_enabled), interval)
        finally:
            db.close()
    except Exception:
        return (True, 3600)


def get_last_prune_snapshot() -> tuple[
    datetime | None, int | None, bool | None, str | None
]:
    """Última purga: (at_utc, deleted_count, ok, error_message)."""
    with _lock:
        return (
            _last_prune_at_utc,
            _last_prune_deleted,
            _last_prune_ok,
            _last_prune_error,
        )


def run_prune_once_silently() -> None:
    """Ejecuta una pasada de purga; errores solo en log (no rompe el proceso)."""
    global _last_prune_at_utc, _last_prune_deleted, _last_prune_ok, _last_prune_error

    try:
        from backend.core.database import get_session_local
        from backend.services.audit_service import (
            get_audit_settings,
            prune_audit_events_by_retention,
        )

        SessionLocal = get_session_local()
        db = SessionLocal()
        try:
            settings = get_audit_settings(db)
            n = prune_audit_events_by_retention(db, settings.retention_days)
            if n:
                logfire.info("audit retention purge: deleted {n} row(s)", n=n)
            with _lock:
                _last_prune_at_utc = datetime.now(timezone.utc)
                _last_prune_deleted = n
                _last_prune_ok = True
                _last_prune_error = None
        finally:
            db.close()
    except Exception as e:
        logfire.exception("audit retention purge failed")
        try:
            from backend.services.system_events import emit_task_failed

            emit_task_failed("audit_prune", error=f"{type(e).__name__}: {e}")
        except Exception:
            pass
        with _lock:
            _last_prune_at_utc = datetime.now(timezone.utc)
            _last_prune_deleted = None
            _last_prune_ok = False
            _last_prune_error = f"{type(e).__name__}: {e}"[:500]


async def run_audit_prune_loop() -> None:
    """Bucle en segundo plano: purga según audit_settings (prune_enabled, prune_interval_seconds)."""
    await asyncio.sleep(0)
    logfire.info("background task started: audit_log_retention_prune")
    enabled, interval = _get_prune_config_from_db()
    if enabled and not is_task_paused_quick(TASK_AUDIT):
        await asyncio.to_thread(run_prune_once_silently)
    elif enabled:
        logfire.debug("audit prune skipped: paused by user (initial)")
    else:
        logfire.debug("audit prune skipped: prune_enabled=false (initial)")
    while True:
        await asyncio.sleep(interval)
        enabled, interval = _get_prune_config_from_db()
        logfire.debug(
            "audit prune tick: enabled={enabled} interval_s={interval}",
            enabled=enabled,
            interval=interval,
        )
        if not enabled:
            logfire.debug("audit prune skipped: prune_enabled=false")
            continue
        if is_task_paused_quick(TASK_AUDIT):
            logfire.debug("audit prune skipped: paused by user")
            continue
        await asyncio.to_thread(run_prune_once_silently)
