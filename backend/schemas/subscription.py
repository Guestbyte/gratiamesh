"""Esquemas Pydantic para Subscription + CronValidator."""

from datetime import datetime

from croniter import croniter
from pydantic import BaseModel, field_validator


def _validate_cron(cron_expr: str | None) -> str | None:
    """Valida expresión cron (5 campos: min hora día mes día_semana)."""
    if cron_expr is None:
        return None
    s = cron_expr.strip() if isinstance(cron_expr, str) else ""
    if not s:
        raise ValueError("Expresión cron vacía")
    if not croniter.is_valid(s):
        raise ValueError(f"Expresión cron inválida: {cron_expr!r}")
    return s


class SubscriptionBase(BaseModel):
    """Campos base para crear/actualizar."""

    name: str
    url: str
    cron: str
    user_ids: list[str]
    roles: list[str]
    enabled: bool = True

    _cron = field_validator("cron", mode="before")(_validate_cron)


class SubscriptionCreate(SubscriptionBase):
    """Payload para crear suscripción."""


class SubscriptionUpdate(BaseModel):
    """Payload para actualizar (campos opcionales). last_execution normalmente solo lectura."""

    name: str | None = None
    url: str | None = None
    cron: str | None = None
    user_ids: list[str] | None = None
    roles: list[str] | None = None
    enabled: bool | None = None
    last_execution: datetime | None = None

    _cron = field_validator("cron", mode="before")(_validate_cron)


class SubscriptionResponse(SubscriptionBase):
    """Respuesta con suscripción completa."""

    id: int
    last_execution: datetime | None = None
    created_at: datetime
    updated_at: datetime

    model_config = {"from_attributes": True}
