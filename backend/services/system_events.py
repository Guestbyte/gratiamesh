"""
Eventos de sistema (para alertas): registrar fallos de background tasks, checks, etc.

Usa audit_events para no introducir otra tabla de eventos.
"""

from __future__ import annotations

import json
from datetime import datetime, timezone

from backend.core.database import get_session_local
from backend.services.audit_service import append_audit_event


def emit_task_failed(task_name: str, *, error: str) -> None:
    """Evento duradero: usado por reglas `scheduled_task_failures`."""
    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        append_audit_event(
            db,
            event_kind="system",
            action=f"task_failed:{task_name}",
            actor_user_id=None,
            actor_username=None,
            method=None,
            path=None,
            status_code=None,
            resource_type="task",
            resource_id=str(task_name)[:64],
            ip=None,
            user_agent=None,
            detail={
                "error": (error or "")[:500],
                "at_utc": datetime.now(timezone.utc).isoformat(),
            },
        )
    finally:
        db.close()

