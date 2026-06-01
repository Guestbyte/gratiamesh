"""Tareas programadas en proceso (información de observabilidad; no son subscriptions)."""

from __future__ import annotations

from datetime import datetime
from typing import Literal

from pydantic import BaseModel, Field


class ScheduledTaskResponse(BaseModel):
    """Una tarea periódica gestionada por el servidor (p. ej. bucle asyncio)."""

    id: str = Field(
        description="Identificador estable (p. ej. audit_log_retention_prune)"
    )
    name: str
    description: str
    schedule_kind: Literal["interval"] = "interval"
    interval_seconds: int = Field(ge=0, description="0 si no aplica intervalo fijo")
    interval_label: str = Field(description="Texto legible, p. ej. every 1 h")
    enabled: bool = Field(
        description="Si la tarea está habilitada por configuración (no incluye pausa manual)"
    )
    paused: bool = Field(
        default=False,
        description="Pausada desde Settings; el bucle no ejecuta trabajo hasta reanudar",
    )
    last_run_at: datetime | None = None
    last_run_ok: bool | None = Field(
        default=None,
        description="Si la última ejecución (o intento) terminó bien; None si aún no hubo",
    )
    last_run_detail: str | None = Field(
        default=None, description="Resumen de la última ejecución exitosa"
    )
    last_error: str | None = Field(
        default=None, description="Último error corto si last_run_ok es false"
    )

    model_config = {"from_attributes": True}


class ScheduledTaskPauseUpdate(BaseModel):
    paused: bool
