"""Respuestas públicas de branding (login, etc.)."""

from __future__ import annotations

from pydantic import BaseModel, Field


class BrandingPublicResponse(BaseModel):
    app_display_name: str = Field(
        default="SofIA",
        description="Nombre de la aplicación para login y UI sin sesión",
    )
    avatar_url: str | None = Field(
        default=None,
        description="Ruta relativa del avatar de sistema si existe; GET /api/v1/branding/avatar",
    )
