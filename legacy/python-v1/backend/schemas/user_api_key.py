"""
Esquemas Pydantic centralizados para la API key de usuario (acceso Bearer a `/raw`).

No confundir con `schemas.llm` (API keys de proveedores LLM).
"""

from __future__ import annotations

from pydantic import BaseModel, Field

USER_API_KEY_DESCRIPTION = (
    "API key del usuario para `Authorization: Bearer <token>` en rutas `/raw/*`."
)


class UserApiKeyRevealed(BaseModel):
    """Respuesta cuando se revela la clave (crear usuario o regenerar). Solo visible en esa respuesta."""

    api_key: str = Field(..., description=USER_API_KEY_DESCRIPTION)
