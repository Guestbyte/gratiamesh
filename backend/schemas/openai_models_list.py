"""Respuesta estilo OpenAI `GET /v1/models` (listado de modelos para clientes de chat)."""

from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field


class OpenAIModelItem(BaseModel):
    """Un modelo en `data[]` (paridad con proxy SofIA / OpenAI)."""

    id: str = Field(
        ...,
        description="Identificador lógico: `llms.name` (valor de `model` en chat completions).",
    )
    created: int | None = Field(None, description="Siempre null en esta API.")
    object: Literal["model"] = "model"
    owned_by: str = Field(..., description="Producto que expone el modelo.")
    provider: str = Field(..., description="Origen del registro (p. ej. sofia-raw).")
    description: str | None = Field(
        default=None,
        description="Texto opcional (p. ej. agentes con id `agent:{indicator}`).",
    )


class OpenAIModelListResponse(BaseModel):
    """Cuerpo de `GET .../models` estilo OpenAI."""

    data: list[OpenAIModelItem] = Field(default_factory=list)
