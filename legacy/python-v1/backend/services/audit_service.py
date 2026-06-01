"""
Persistencia y consulta de eventos de auditoría.
"""

from __future__ import annotations

import json
import re
from datetime import datetime, timedelta
from typing import TYPE_CHECKING, Any

import logfire
from sqlalchemy.orm import Session

from backend.core.utc_now import utc_now_naive
from backend.models.audit_event import AuditEvent

if TYPE_CHECKING:
    from backend.models.audit_settings import AuditSettings

MAX_DETAIL_LEN = 8192

# Rutas /api/v1/* que no registran filas http (ruido o endpoints públicos).
_AUDIT_HTTP_SKIP_PATH_PREFIXES: tuple[str, ...] = (
    "/api/v1/health",
    "/api/v1/ready",
    "/api/v1/version",
    "/api/v1/audit-events",
    "/api/v1/audit-settings",
)


def _truncate_detail(payload: dict[str, Any] | None) -> str | None:
    if not payload:
        return None
    try:
        s = json.dumps(payload, ensure_ascii=False, default=str)
    except TypeError:
        s = str(payload)
    if len(s) > MAX_DETAIL_LEN:
        s = s[: MAX_DETAIL_LEN - 3] + "..."
    return s


@logfire.instrument("audit_append_event")
def append_audit_event(
    db: Session,
    *,
    event_kind: str,
    action: str,
    actor_user_id: int | None = None,
    actor_username: str | None = None,
    method: str | None = None,
    path: str | None = None,
    status_code: int | None = None,
    resource_type: str | None = None,
    resource_id: str | None = None,
    ip: str | None = None,
    user_agent: str | None = None,
    detail: dict[str, Any] | None = None,
) -> AuditEvent:
    row = AuditEvent(
        event_kind=event_kind[:32],
        action=action[:512],
        actor_user_id=actor_user_id,
        actor_username=(actor_username[:255] if actor_username else None),
        method=(method[:16] if method else None),
        path=(path[:1024] if path else None),
        status_code=status_code,
        resource_type=(resource_type[:64] if resource_type else None),
        resource_id=(resource_id[:64] if resource_id else None),
        ip=(ip[:64] if ip else None),
        user_agent=(user_agent[:512] if user_agent else None),
        detail_json=_truncate_detail(detail),
    )
    db.add(row)
    db.commit()
    # Emit to webhooks listening for this event type
    try:
        from backend.services.webhook_delivery import enqueue_webhook_delivery
        from backend.services.webhook_crud import list_webhooks

        webhooks = list_webhooks(db)
        for wh in webhooks:
            if wh.enabled:
                event_types = json.loads(wh.event_types) if wh.event_types else []
                if event_kind in event_types or "*" in event_types:
                    enqueue_webhook_delivery(
                        wh.id,
                        event_kind,
                        {
                            "event_type": event_kind,
                            "action": action,
                            "actor_user_id": actor_user_id,
                            "actor_username": actor_username,
                            "method": method,
                            "path": path,
                            "status_code": status_code,
                            "resource_type": resource_type,
                            "resource_id": resource_id,
                            "detail": detail,
                            "timestamp": utc_now_naive().isoformat(),
                        }
                    )
    except Exception:
        pass  # Webhook delivery is best-effort
    # No refresh: en algunos entornos SQLite el refresh tras commit falla si la sesión no ve el PK.
    return row


def should_log_http_request(path: str, method: str) -> bool:
    """Decide si el middleware HTTP debe persistir (mutaciones + auth; no listados masivos)."""
    if path.startswith("/raw"):
        if path in ("/raw", "/raw/health"):
            return False
        return method.upper() == "POST" and (
            "/v1/chat/completions" in path or "/chat/completions" in path
        )

    if not path.startswith("/api/v1"):
        return False
    for p in _AUDIT_HTTP_SKIP_PATH_PREFIXES:
        if path == p or path.startswith(p + "/"):
            return False
    m = method.upper()
    if m in {"POST", "PUT", "PATCH", "DELETE"}:
        return True
    if m == "GET" and (
        path.startswith("/api/v1/auth/") or path.startswith("/api/v1/dashboard/")
    ):
        return True
    return False


def infer_resource_from_path(path: str) -> tuple[str | None, str | None]:
    """Heurística simple para resource_type / resource_id desde la URL."""
    # /api/v1/users/123
    m = re.match(r"^/api/v1/users/(\d+)$", path)
    if m:
        return "user", m.group(1)
    m = re.match(r"^/api/v1/llm/(\d+)$", path)
    if m:
        return "llm", m.group(1)
    m = re.match(r"^/api/v1/subscriptions/(\d+)$", path)
    if m:
        return "subscription", m.group(1)
    m = re.match(r"^/api/v1/subscriptions/delete/(\d+)$", path)
    if m:
        return "subscription", m.group(1)
    if path.rstrip("/") == "/api/v1/users":
        return "user", None
    if path.rstrip("/") == "/api/v1/llm/providers":
        return "llm", None
    if path.rstrip("/") == "/api/v1/llm":
        return "llm", None
    if path.rstrip("/") == "/api/v1/subscriptions":
        return "subscription", None
    return None, None


@logfire.instrument("audit_list_events")
def list_audit_events(
    db: Session,
    *,
    skip: int = 0,
    limit: int = 50,
    event_kind: str | None = None,
    action_contains: str | None = None,
    path_contains: str | None = None,
    resource_type: str | None = None,
    resource_id: str | None = None,
    actor_username_contains: str | None = None,
    status_code: int | None = None,
    from_ts: datetime | None = None,
    to_ts: datetime | None = None,
) -> tuple[list[AuditEvent], int]:
    q = db.query(AuditEvent)
    if event_kind:
        q = q.filter(AuditEvent.event_kind == event_kind)
    if action_contains:
        like = f"%{action_contains}%"
        q = q.filter(AuditEvent.action.ilike(like))
    if path_contains:
        like = f"%{path_contains}%"
        q = q.filter(AuditEvent.path.ilike(like))
    if resource_type:
        q = q.filter(AuditEvent.resource_type == resource_type)
    if resource_id:
        q = q.filter(AuditEvent.resource_id == resource_id)
    if actor_username_contains:
        like = f"%{actor_username_contains}%"
        q = q.filter(AuditEvent.actor_username.ilike(like))
    if status_code is not None:
        q = q.filter(AuditEvent.status_code == status_code)
    if from_ts:
        q = q.filter(AuditEvent.created_at >= from_ts)
    if to_ts:
        q = q.filter(AuditEvent.created_at <= to_ts)

    total = q.count()
    rows = (
        q.order_by(AuditEvent.created_at.desc())
        .offset(skip)
        .limit(min(limit, 200))
        .all()
    )
    return rows, int(total)


@logfire.instrument("audit_get_settings")
def get_audit_settings(db: Session) -> "AuditSettings":
    """Fila singleton id=1; crea con retención 7 días si no existe."""
    from backend.models.audit_settings import AuditSettings

    row = db.query(AuditSettings).filter(AuditSettings.id == 1).first()
    if not row:
        row = AuditSettings(
            id=1,
            retention_days=7,
            prune_enabled=True,
            prune_interval_seconds=3600,
        )
        db.add(row)
        db.commit()
        db.refresh(row)
    return row


@logfire.instrument("audit_update_settings")
def update_audit_settings(
    db: Session,
    retention_days: int | None = None,
    prune_enabled: bool | None = None,
    prune_interval_seconds: int | None = None,
) -> "AuditSettings":
    row = get_audit_settings(db)
    if retention_days is not None:
        row.retention_days = retention_days
    if prune_enabled is not None:
        row.prune_enabled = prune_enabled
    if prune_interval_seconds is not None:
        row.prune_interval_seconds = max(60, min(prune_interval_seconds, 7 * 24 * 3600))
    db.commit()
    db.refresh(row)
    return row


@logfire.instrument("audit_prune_by_retention")
def prune_audit_events_by_retention(db: Session, retention_days: int) -> int:
    """
    Elimina eventos con `created_at` anterior a ahora − retention_days (UTC naive).
    Devuelve el número de filas borradas.
    """
    cutoff = utc_now_naive() - timedelta(days=retention_days)
    deleted = db.query(AuditEvent).filter(AuditEvent.created_at < cutoff).delete()
    db.commit()
    return int(deleted or 0)
