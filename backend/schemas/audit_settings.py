"""API para configuración de retención de auditoría."""

from __future__ import annotations

from datetime import datetime

from pydantic import BaseModel, Field


class AuditSettingsResponse(BaseModel):
    retention_days: int = Field(ge=1, le=3650, description="Días de retención (1–3650)")
    prune_enabled: bool = True
    prune_interval_seconds: int = Field(ge=60, le=7 * 24 * 3600)
    updated_at: datetime | None = None

    model_config = {"from_attributes": True}


class AuditSettingsUpdate(BaseModel):
    retention_days: int | None = Field(default=None, ge=1, le=3650)
    prune_enabled: bool | None = None
    prune_interval_seconds: int | None = Field(default=None, ge=60, le=7 * 24 * 3600)


class AuditPurgeResult(BaseModel):
    deleted_count: int
    retention_days: int
