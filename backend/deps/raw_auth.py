"""
Autenticación para rutas `/raw/*` (excepto health/metadata públicos).

1. Bearer token: `Authorization: Bearer <api_key>` — la api_key es única por usuario
   (tabla users.api_key). Cualquier usuario habilitado con api_key válida tiene acceso.

2. Cookie de sesión: fallback para la UI (admin habilitado, mismo flujo que /api/v1).
"""

from __future__ import annotations

from fastapi import HTTPException, Request

from backend.core.database import get_session_local
from backend.services.auth import COOKIE_NAME, get_user_from_session
from backend.services.user_api_key import get_user_by_api_key


def require_raw_auth(request: Request) -> None:
    """Dependency: valida acceso a endpoints /raw protegidos."""
    auth = (request.headers.get("Authorization") or "").strip()
    if auth.lower().startswith("bearer "):
        token = auth[7:].strip()
        if token:
            db = get_session_local()()
            try:
                user = get_user_by_api_key(db, token)
                if not user:
                    raise HTTPException(status_code=401, detail="Invalid API key")
                if not user.enabled:
                    raise HTTPException(status_code=403, detail="User disabled")
                request.state.raw_user_id = int(user.id)
                return
            finally:
                db.close()

    # Fallback: cookie de sesión (admin habilitado)
    session_id = request.cookies.get(COOKIE_NAME)
    if not session_id:
        raise HTTPException(status_code=401, detail="Not authenticated")

    db = get_session_local()()
    try:
        user = get_user_from_session(db, session_id)
        if not user:
            raise HTTPException(status_code=401, detail="Invalid session")
        if not user.is_admin:
            raise HTTPException(status_code=403, detail="Admin only")
        if not user.enabled:
            raise HTTPException(status_code=403, detail="User disabled")
        request.state.raw_user_id = int(user.id)
    finally:
        db.close()
