"""
Middleware de autenticación/autorizaición para endpoints /api/v1/*.

Requisitos de la app empaquetada:
- La SPA (Astro) fuerza login + admin en todas las rutas salvo `/login` (cliente).
- En API: `/api/v1/auth/login` y `/api/v1/auth/logout` son públicos; health/ready/version
  sin auth; el resto de `/api/v1/*` requiere admin salvo `/api/v1/auth/me` (sesión, no exige
  admin — la UI usa la respuesta para redirigir).
- `/api/v1/audit-events` requiere admin (listado de auditoría).
"""

from __future__ import annotations

import re

from fastapi import Request
from starlette.middleware.base import BaseHTTPMiddleware
from starlette.responses import JSONResponse, Response

from backend.core.database import get_session_local
from backend.services.auth import COOKIE_NAME, get_user_from_session

_AGENT_AVATAR_GET = re.compile(r"^/api/v1/agents/\d+/avatar$")


def _json_error(status_code: int, detail: str) -> JSONResponse:
    """Respuesta de error compatible con FastAPI (`detail` en JSON)."""
    return JSONResponse(status_code=status_code, content={"detail": detail})


class AuthMiddleware(BaseHTTPMiddleware):
    async def dispatch(self, request: Request, call_next) -> Response:
        path = request.url.path

        if not path.startswith("/api/v1/"):
            return await call_next(request)

        # Exentos:
        if path in {"/api/v1/health", "/api/v1/ready", "/api/v1/version"}:
            return await call_next(request)

        if path in {"/api/v1/auth/login", "/api/v1/auth/logout"}:
            return await call_next(request)

        # Branding público (avatar en login / menú sin cookie).
        if path == "/api/v1/branding" or path.startswith("/api/v1/branding/"):
            return await call_next(request)

        # Avatar de agente (GET) — mismo patrón que branding para UIs de chat.
        if request.method == "GET" and _AGENT_AVATAR_GET.match(path):
            return await call_next(request)

        # /api/v1/auth/me: requiere sesión pero NO exige admin.
        requires_admin = path != "/api/v1/auth/me"

        session_id = request.cookies.get(COOKIE_NAME)
        if not session_id:
            # No usar HTTPException aquí: en BaseHTTPMiddleware no pasa bien por los
            # handlers de FastAPI y puede acabar en 500 (p. ej. GET /auth/me sin cookie).
            return _json_error(401, "Not authenticated")

        db = get_session_local()
        db_sess = None
        try:
            db_sess = db()
            user = get_user_from_session(db_sess, session_id)
            if not user:
                return _json_error(401, "Invalid session")
            request.state.user = user

            if requires_admin and not user.is_admin:
                return _json_error(403, "Admin only")

            if not user.enabled:
                # Aun si es admin, deshabilitado -> 403.
                return _json_error(403, "User disabled")

            return await call_next(request)
        finally:
            if db_sess is not None:
                try:
                    db_sess.close()
                except Exception:
                    pass

