"""
Rate limit con SlowAPI.

Limite global por actor (user si existe; si no, por IP).
Excluir rutas con @limiter.exempt.

Desactivar (p. ej. E2E): SOFIA_APP_RATE_LIMIT_ENABLED=false (legacy: SOFIA_LIGHT_RATE_LIMIT_ENABLED).
Cuota global: SOFIA_APP_APPLICATION_RATE_LIMIT (default 100/minute).
"""

from __future__ import annotations

import os

from slowapi import Limiter
from slowapi.util import get_remote_address

# Límite global por actor (ver _rate_limit_key). Override: SOFIA_APP_APPLICATION_RATE_LIMIT (p. ej. "250/minute").
_default_app_limit = (
    os.getenv("SOFIA_APP_APPLICATION_RATE_LIMIT") or "100/minute"
).strip()
APPLICATION_LIMITS = _default_app_limit or "100/minute"

# Inferencia cara: chat completions (ARS 20-A). Distinto bucket del límite global.
_default_chat_surface = (
    os.getenv("SOFIA_APP_CHAT_SURFACE_RATE_LIMIT") or "45/minute"
).strip()
CHAT_SURFACE_RATE_LIMIT = _default_chat_surface or "45/minute"


def _rate_limit_enabled() -> bool:
    v = (
        (
            os.getenv("SOFIA_APP_RATE_LIMIT_ENABLED")
            or os.getenv("SOFIA_LIGHT_RATE_LIMIT_ENABLED")
            or "true"
        )
        .strip()
        .lower()
    )
    return v not in {"0", "false", "no", "off"}


def _rate_limit_key(request) -> str:
    """
    Clave del rate limiter:
    - Si hay sesión autenticada (AuthMiddleware ya corrió), usar user.id
    - Si no, caer a IP remota (por ejemplo, /auth/login)
    """
    user = getattr(getattr(request, "state", None), "user", None)
    if user is not None and getattr(user, "id", None) is not None:
        return f"user:{int(user.id)}"
    return get_remote_address(request)


def chat_surface_key_api(request) -> str:
    """Clave para POST /api/v1/knowledge/chat/completions (tras AuthMiddleware)."""
    user = getattr(getattr(request, "state", None), "user", None)
    if user is not None and getattr(user, "id", None) is not None:
        return f"expchat:user:{int(user.id)}"
    return f"expchat:{get_remote_address(request)}"


def chat_surface_key_raw(request) -> str:
    """Clave para /raw/.../chat/completions (sin depender de Depends ejecutado antes que el hit)."""
    rid = getattr(getattr(request, "state", None), "raw_user_id", None)
    if rid is not None:
        return f"expchat_raw:uid:{int(rid)}"
    ip = get_remote_address(request)
    auth = (request.headers.get("Authorization") or "").strip()
    h = hash(auth) % (10**9)
    return f"expchat_raw:{ip}:{h}"


limiter = Limiter(
    key_func=_rate_limit_key,
    application_limits=[APPLICATION_LIMITS],
    enabled=_rate_limit_enabled(),
)
