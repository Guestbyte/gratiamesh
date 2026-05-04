"""
Loop en background para sincronizar modelos desde LiteLLM.
"""

from __future__ import annotations

import asyncio
import threading
from datetime import datetime, timezone

import logfire

from backend.core.database import get_session_local
from backend.services.litellm_instances_crud import list_litellm_instances
from backend.services.litellm_sync import sync_litellm_instance
from backend.services.scheduled_task_control import TASK_LITELLM, is_task_paused_quick

_lock = threading.Lock()
_last_litellm_at_utc: datetime | None = None
_last_litellm_detail: str | None = None
_last_litellm_ok: bool | None = None
_last_litellm_error: str | None = None


def get_last_litellm_sync_snapshot() -> tuple[
    datetime | None, str | None, bool | None, str | None
]:
    with _lock:
        return (
            _last_litellm_at_utc,
            _last_litellm_detail,
            _last_litellm_ok,
            _last_litellm_error,
        )


async def run_litellm_sync_cycle_once() -> None:
    """Una pasada de sync (usada por el bucle y por ejecución manual)."""
    SessionLocal = get_session_local()
    db = SessionLocal()
    n_import = 0
    cycle_ok = True
    cycle_err: str | None = None
    try:
        instances = list_litellm_instances(db)
        n_import = sum(1 for i in instances if i.import_enabled)
        logfire.debug(
            "litellm sync tick: instances={total} import_enabled={n_import}",
            total=len(instances),
            n_import=n_import,
        )
        for inst in instances:
            if not inst.import_enabled:
                continue
            try:
                c, u, d = await sync_litellm_instance(db, inst)
                if c or u or d:
                    logfire.info(
                        "litellm sync: {name} created={c} updated={u} disabled_missing={d}",
                        name=inst.name,
                        c=c,
                        u=u,
                        d=d,
                    )
            except Exception as e:
                cycle_ok = False
                cycle_err = f"{inst.name}: {type(e).__name__}: {e}"[:500]
                try:
                    from backend.services.system_events import emit_task_failed

                    emit_task_failed(
                        "litellm_sync",
                        error=f"{inst.name}: {type(e).__name__}: {e}",
                    )
                except Exception:
                    pass
                inst.last_sync_at = datetime.now(timezone.utc)
                inst.last_sync_message = f"Sync failed: {type(e).__name__}: {e}"
                db.commit()
        detail_ok = (
            "No LiteLLM instances with import enabled"
            if n_import == 0
            else ("OK" if cycle_ok else None)
        )
        ok_final = True if n_import == 0 else cycle_ok
        with _lock:
            _last_litellm_at_utc = datetime.now(timezone.utc)
            _last_litellm_ok = ok_final
            _last_litellm_error = None if ok_final else cycle_err
            _last_litellm_detail = detail_ok if ok_final else None
    finally:
        try:
            db.close()
        except Exception:
            pass


async def run_litellm_sync_loop() -> None:
    # Primer sync con poco delay al arrancar.
    await asyncio.sleep(0)
    interval_seconds = 300
    logfire.info(
        "background task started: litellm_model_sync interval_s={interval}",
        interval=interval_seconds,
    )

    while True:
        if is_task_paused_quick(TASK_LITELLM):
            logfire.debug("litellm sync skipped: paused by user")
            await asyncio.sleep(interval_seconds)
            continue

        await run_litellm_sync_cycle_once()
        await asyncio.sleep(interval_seconds)
