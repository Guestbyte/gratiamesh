"""Schemas API para catálogo vectorial."""

from __future__ import annotations

from datetime import datetime
from typing import Literal

from pydantic import BaseModel, Field


class VectorEndpointCreate(BaseModel):
    name: str = Field(..., min_length=1, max_length=128)
    kind: Literal["qdrant", "chroma_remote", "pgvector"]
    connection: dict = Field(
        default_factory=dict,
        description="Credenciales (misma forma que Knowledge inline)",
    )


class VectorEndpointUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=128)
    kind: Literal["qdrant", "chroma_remote", "pgvector"] | None = None
    connection: dict | None = None


class VectorEndpointResponse(BaseModel):
    id: int
    name: str
    kind: str
    vector_backend: str = Field(
        description="Valor derivado para Knowledge.vector_backend"
    )
    created_at: datetime

    model_config = {"from_attributes": True}


class VectorEndpointTestRequest(BaseModel):
    kind: Literal["qdrant", "chroma_remote", "pgvector"]
    connection: dict = Field(default_factory=dict)


class VectorEndpointTestResponse(BaseModel):
    ok: bool
    message: str
