"""Respuestas de liveness, readiness y versión (alineadas con OpenAPI / estilo SofIA)."""

from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field


class HealthResponse(BaseModel):
    """GET /api/v1/health — proceso vivo (no comprueba dependencias)."""

    status: Literal["ok"] = "ok"
    service: str = Field(description="Identificador del servicio (p. ej. sofia)")


class ReadyChecks(BaseModel):
    """Resultado de cada comprobación de readiness."""

    app_database: bool = Field(description="Motor principal de aplicación (SELECT 1)")
    catalog_database: bool = Field(
        description="SQLite de catálogo / topología (SELECT 1)"
    )
    postgresql: bool | None = Field(
        default=None,
        description="Si hay motor PostgreSQL configurado: conexión OK; null si no aplica",
    )


class ReadyResponse(BaseModel):
    """GET /api/v1/ready — listo para tráfico cuando las comprobaciones críticas pasan."""

    status: Literal["ready", "not_ready"]
    checks: ReadyChecks


class VersionResponse(BaseModel):
    """GET /api/v1/version — versión desplegada."""

    version: str
    service: str = Field(description="Identificador del servicio")
