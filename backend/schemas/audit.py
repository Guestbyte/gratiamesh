"""Esquemas API para listado de auditoría."""

from __future__ import annotations

from datetime import datetime

from pydantic import BaseModel, Field


class AuditEventResponse(BaseModel):
    id: int
    created_at: datetime
    actor_user_id: int | None = None
    actor_username: str | None = None
    event_kind: str
    action: str
    method: str | None = None
    path: str | None = None
    status_code: int | None = None
    resource_type: str | None = None
    resource_id: str | None = None
    ip: str | None = None
    user_agent: str | None = None
    detail_json: str | None = None

    model_config = {"from_attributes": True}


class AuditEventListResponse(BaseModel):
    items: list[AuditEventResponse]
    total: int
    skip: int
    limit: int
