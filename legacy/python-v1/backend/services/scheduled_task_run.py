"""
Ejecución manual inmediata de tareas programadas (POST .../scheduled-tasks/{id}/run).
"""

from __future__ import annotations

import asyncio

from fastapi import HTTPException

from backend.services.audit_prune_task import (
    _get_prune_config_from_db,
    run_prune_once_silently,
)
from backend.services.db_replication_task import run_replication_once_silently
from backend.services.litellm_sync_task import run_litellm_sync_cycle_once
from backend.services.scheduled_task_control import (
    KNOWN_TASK_IDS,
    TASK_AUDIT,
    TASK_LITELLM,
    TASK_REPLICATION,
)


def _run_audit_now_sync() -> None:
    enabled, _interval = _get_prune_config_from_db()
    if not enabled:
        raise HTTPException(
            status_code=400,
            detail="Audit retention purge is disabled (Audit → Log retention).",
        )
    run_prune_once_silently()


def _run_replication_now_sync() -> None:
    from backend.core.database import get_catalog_session_local
    from backend.services.database_topology import get_or_create_topology

    cat = get_catalog_session_local()()
    try:
        topo = get_or_create_topology(cat)
        if not topo.replication_enabled:
            raise HTTPException(
                status_code=400,
                detail="Replication is disabled in Settings → Database cluster.",
            )
    finally:
        cat.close()
    run_replication_once_silently()


async def run_scheduled_task_now(task_id: str) -> None:
    if task_id not in KNOWN_TASK_IDS:
        raise HTTPException(status_code=404, detail="Unknown scheduled task")
    if task_id == TASK_AUDIT:
        await asyncio.to_thread(_run_audit_now_sync)
    elif task_id == TASK_REPLICATION:
        await asyncio.to_thread(_run_replication_now_sync)
    elif task_id == TASK_LITELLM:
        await run_litellm_sync_cycle_once()
