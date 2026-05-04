"""
Pausa/reanudación de tareas periódicas internas (persistente en `app_settings`).
"""

from __future__ import annotations

import json

from fastapi import HTTPException
from sqlalchemy.orm import Session

from backend.services.app_settings_service import get_app_settings

TASK_AUDIT = "audit_log_retention_prune"
TASK_REPLICATION = "db_sqlite_postgres_replication"
TASK_LITELLM = "litellm_model_sync"

KNOWN_TASK_IDS: frozenset[str] = frozenset(
    {TASK_AUDIT, TASK_REPLICATION, TASK_LITELLM}
)


def parse_pause_map(raw: str | None) -> dict[str, bool]:
    if not raw or not str(raw).strip():
        return {}
    try:
        data = json.loads(raw)
        if not isinstance(data, dict):
            return {}
        out: dict[str, bool] = {}
        for k, v in data.items():
            if k in KNOWN_TASK_IDS and v:
                out[k] = True
        return out
    except Exception:
        return {}


def is_task_paused_quick(task_id: str) -> bool:
    """Lee pausa desde la BD de aplicación (sesión corta)."""
    if task_id not in KNOWN_TASK_IDS:
        return False
    try:
        from backend.core.database import get_session_local

        SessionLocal = get_session_local()
        db = SessionLocal()
        try:
            row = get_app_settings(db)
            return parse_pause_map(getattr(row, "scheduled_tasks_pause_json", None)).get(
                task_id, False
            )
        finally:
            db.close()
    except Exception:
        return False


def get_pause_map(db: Session) -> dict[str, bool]:
    row = get_app_settings(db)
    return parse_pause_map(getattr(row, "scheduled_tasks_pause_json", None))


def set_task_paused(db: Session, task_id: str, paused: bool) -> None:
    if task_id not in KNOWN_TASK_IDS:
        raise HTTPException(status_code=404, detail="Unknown scheduled task")
    row = get_app_settings(db)
    m = parse_pause_map(getattr(row, "scheduled_tasks_pause_json", None))
    if paused:
        m[task_id] = True
    else:
        m.pop(task_id, None)
    row.scheduled_tasks_pause_json = json.dumps(m) if m else None
    db.commit()
    db.refresh(row)
