"""
Lista de tareas programadas en el proceso (purga de auditoría, etc.).

No confundir con `subscriptions` (cron de URL externas).
"""

from __future__ import annotations

from sqlalchemy.orm import Session

from backend.schemas.scheduled_task import ScheduledTaskResponse
from backend.services.audit_prune_task import (
    _get_prune_config_from_db,
    get_last_prune_snapshot,
)
from backend.services.db_replication_task import get_last_replication_snapshot
from backend.services.litellm_sync_task import get_last_litellm_sync_snapshot
from backend.services.scheduled_task_control import (
    TASK_AUDIT,
    TASK_LITELLM,
    TASK_REPLICATION,
    get_pause_map,
)


def _format_interval_label(seconds: int) -> str:
    if seconds <= 0:
        return "—"
    if seconds % 3600 == 0 and seconds >= 3600:
        h = seconds // 3600
        return f"every {h} h" if h != 1 else "every 1 h"
    if seconds % 60 == 0 and seconds >= 60:
        m = seconds // 60
        return f"every {m} min" if m != 1 else "every 1 min"
    return f"every {seconds} s"


def _replication_interval_and_enabled() -> tuple[int, bool]:
    try:
        from backend.core.database import get_catalog_session_local
        from backend.services.database_topology import get_or_create_topology

        cat = get_catalog_session_local()()
        try:
            topo = get_or_create_topology(cat)
            interval = max(
                60, min(topo.replication_interval_seconds or 3600, 7 * 24 * 3600)
            )
            return interval, bool(topo.replication_enabled)
        finally:
            cat.close()
    except Exception:
        return 3600, False


def list_scheduled_tasks(db: Session) -> list[ScheduledTaskResponse]:
    """Snapshot de tareas conocidas (extensible con más entradas)."""
    pause = get_pause_map(db)

    prune_enabled, interval = _get_prune_config_from_db()
    last_at, deleted, prune_ok, prune_err = get_last_prune_snapshot()
    prune_detail: str | None = None
    if prune_ok is True and deleted is not None:
        prune_detail = f"Deleted {deleted} row(s)"
    elif prune_ok is True:
        prune_detail = "OK"

    rep_int, rep_cfg_enabled = _replication_interval_and_enabled()
    rep_last, rep_detail, rep_ok, rep_err = get_last_replication_snapshot()

    litellm_int = 300
    ll_last, ll_detail, ll_ok, ll_err = get_last_litellm_sync_snapshot()

    return [
        ScheduledTaskResponse(
            id=TASK_AUDIT,
            name="Audit log retention purge",
            description=(
                "Deletes audit events older than the retention window "
                "(see Audit → Log retention). Runs in the background loop."
            ),
            schedule_kind="interval",
            interval_seconds=interval,
            interval_label=_format_interval_label(interval),
            enabled=prune_enabled,
            paused=pause.get(TASK_AUDIT, False),
            last_run_at=last_at,
            last_run_ok=prune_ok,
            last_run_detail=prune_detail if prune_ok else None,
            last_error=prune_err if prune_ok is False else None,
        ),
        ScheduledTaskResponse(
            id=TASK_REPLICATION,
            name="SQLite ↔ PostgreSQL replication",
            description=(
                "Copies application tables between the local SQLite file and the configured "
                "PostgreSQL (direction depends on primary in Settings → Database cluster). "
                "Requires replication enabled in topology."
            ),
            schedule_kind="interval",
            interval_seconds=rep_int,
            interval_label=_format_interval_label(rep_int),
            enabled=rep_cfg_enabled,
            paused=pause.get(TASK_REPLICATION, False),
            last_run_at=rep_last,
            last_run_ok=rep_ok,
            last_run_detail=rep_detail if rep_ok else None,
            last_error=rep_err if rep_ok is False else None,
        ),
        ScheduledTaskResponse(
            id=TASK_LITELLM,
            name="LiteLLM model sync",
            description=(
                "Imports/syncs models from configured LiteLLM instances (see LiteLLM settings). "
                "Runs every 5 minutes for instances with import enabled."
            ),
            schedule_kind="interval",
            interval_seconds=litellm_int,
            interval_label=_format_interval_label(litellm_int),
            enabled=True,
            paused=pause.get(TASK_LITELLM, False),
            last_run_at=ll_last,
            last_run_ok=ll_ok,
            last_run_detail=ll_detail if ll_ok else None,
            last_error=ll_err if ll_ok is False else None,
        ),
    ]
