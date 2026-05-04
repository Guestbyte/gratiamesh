"""Esquemas API: conexión PostgreSQL externa y topología primary/replica."""

from __future__ import annotations

from datetime import datetime
from typing import Literal

from pydantic import BaseModel, Field


class ExternalDatabaseConnectionCreate(BaseModel):
    name: str = Field(..., min_length=1, max_length=128)
    host: str = Field(..., min_length=1, max_length=512)
    port: int = Field(default=5432, ge=1, le=65535)
    db_user: str = Field(..., min_length=1, max_length=256)
    # Vacío permitido al importar snapshot (GET no devuelve contraseña); editar en UI después.
    password: str = Field(default="", max_length=512)
    database: str = Field(..., min_length=1, max_length=256)
    sslmode: str = Field(default="prefer", max_length=32)


class ExternalDatabaseConnectionUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=128)
    host: str | None = None
    port: int | None = Field(default=None, ge=1, le=65535)
    db_user: str | None = None
    password: str | None = None
    database: str | None = None
    sslmode: str | None = None


class ExternalDatabaseConnectionResponse(BaseModel):
    id: int
    name: str
    host: str
    port: int
    db_user: str
    database: str
    sslmode: str
    last_test_ok: bool | None
    last_test_message: str | None
    created_at: datetime
    kind: Literal["sqlite", "postgresql"] = "postgresql"
    is_builtin: bool = False

    model_config = {"from_attributes": True}


class DatabaseTopologyResponse(BaseModel):
    primary_kind: Literal["sqlite", "postgresql"]
    external_connection_id: int | None
    replication_enabled: bool
    replication_interval_seconds: int
    last_replication_at: datetime | None
    last_replication_message: str | None
    last_replication_rows: int | None

    model_config = {"from_attributes": True}


class DatabaseTopologyUpdate(BaseModel):
    primary_kind: Literal["sqlite", "postgresql"] | None = None
    external_connection_id: int | None = None
    replication_enabled: bool | None = None
    replication_interval_seconds: int | None = Field(
        default=None, ge=60, le=7 * 24 * 3600
    )


class PostgresTestRequest(BaseModel):
    """Probar conexión sin guardar (o por id de conexión guardada)."""

    connection_id: int | None = None
    host: str | None = None
    port: int | None = None
    db_user: str | None = None
    password: str | None = None
    database: str | None = None
    sslmode: str | None = "prefer"


class PostgresTestResponse(BaseModel):
    ok: bool
    message: str


class ReplicationRunResponse(BaseModel):
    ok: bool
    message: str
    rows_copied: int
