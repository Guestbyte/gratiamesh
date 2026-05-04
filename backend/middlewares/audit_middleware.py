"""
Registro HTTP de auditoría tras la respuesta.

El insert es síncrono en el mismo hilo que la petición: SQLite (sobre todo :memory:)
debe usar la conexión desde un solo hilo; `asyncio.to_thread` provocaba commits
invisibles para otras sesiones.
"""

from __future__ import annotations

import logging
from typing import Callable

from starlette.middleware.base import BaseHTTPMiddleware
from starlette.requests import Request
from starlette.responses import Response

from backend.core.database import get_session_local
from backend.services.audit_service import (
    append_audit_event,
    infer_resource_from_path,
    should_log_http_request,
)

logger = logging.getLogger(__name__)


def _client_ip(request: Request) -> str | None:
    if request.client and request.client.host:
        return request.client.host
    return None


def _persist_http_audit(request: Request, response: Response) -> None:
    path = request.url.path
    method = request.method.upper()
    if not should_log_http_request(path, method):
        return

    user = getattr(request.state, "user", None)
    actor_id = int(user.id) if user is not None else None
    actor_name = user.username if user is not None else None

    res_type, res_id = infer_resource_from_path(path)
    ua = request.headers.get("user-agent")
    if ua and len(ua) > 512:
        ua = ua[:512]

    action = f"{method} {path}"
    detail: dict = {"request_id": getattr(request.state, "request_id", None)}
    if path.startswith("/raw"):
        event_kind = "raw"
        if not res_type:
            res_type = "raw_chat"
    else:
        event_kind = "http"

    db = get_session_local()()
    try:
        append_audit_event(
            db,
            event_kind=event_kind,
            action=action,
            actor_user_id=actor_id,
            actor_username=actor_name,
            method=method,
            path=path,
            status_code=response.status_code,
            resource_type=res_type,
            resource_id=res_id,
            ip=_client_ip(request),
            user_agent=ua,
            detail=detail,
        )
    except Exception:
        logger.exception("audit persist failed for %s %s", method, path)
    finally:
        db.close()


class AuditMiddleware(BaseHTTPMiddleware):
    async def dispatch(self, request: Request, call_next: Callable) -> Response:
        response = await call_next(request)
        try:
            _persist_http_audit(request, response)
        except Exception:
            logger.exception("audit middleware persist failed")
        return response
