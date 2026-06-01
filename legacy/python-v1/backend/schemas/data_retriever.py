"""Esquemas REST para data retrievers (knowledge ↔ datasource sync)."""

from __future__ import annotations

from datetime import datetime
from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator


class DataRetrieverBase(BaseModel):
    """Campos comunes a todos los data retrievers."""

    name: str = Field(..., min_length=1, max_length=255)
    type: Literal["sql", "file"]
    datasource_id: int = Field(..., gt=0)
    knowledge_id: int = Field(..., gt=0)
    content_columns: list[str] | None = Field(default=None)
    incremental: bool = False
    enabled: bool = True

    @field_validator("name", mode="before")
    @classmethod
    def strip_name(cls, v: object) -> str:
        s = str(v or "").strip()
        if not s:
            raise ValueError("name is required")
        return s


class DataRetrieverSQLBase(DataRetrieverBase):
    """Data retriever para queries SQL."""

    type: Literal["sql"] = "sql"
    sql_query: str = Field(..., min_length=1)
    incremental_sql_query: str | None = Field(default=None)


class DataRetrieverFileBase(DataRetrieverBase):
    """Data retriever para ficheros desde datasource."""

    type: Literal["file"] = "file"
    folder_path: str = Field(..., min_length=1, max_length=512)
    file_pattern: str = Field(default="*", max_length=255)
    recursive: bool = False


class DataRetrieverCreate(BaseModel):
    """Payload para crear un data retriever (discriminado por type)."""

    name: str = Field(..., min_length=1, max_length=255)
    type: Literal["sql", "file"]
    datasource_id: int = Field(..., gt=0)
    knowledge_id: int = Field(..., gt=0)
    content_columns: list[str] | None = Field(default=None)
    incremental: bool = False
    enabled: bool = True

    # Type-specific fields (all optional at BaseModel level; validated by model_validator)
    sql_query: str | None = Field(default=None)
    incremental_sql_query: str | None = Field(default=None)
    folder_path: str | None = Field(default=None)
    file_pattern: str | None = Field(default=None)
    recursive: bool = False

    @field_validator("name", mode="before")
    @classmethod
    def strip_name(cls, v: object) -> str:
        s = str(v or "").strip()
        if not s:
            raise ValueError("name is required")
        return s

    @model_validator(mode="after")
    def validate_type_specific_fields(self) -> "DataRetrieverCreate":
        if self.type == "sql":
            if not self.sql_query or not str(self.sql_query).strip():
                raise ValueError("sql_query is required for type='sql'")
            return self
        if self.type == "file":
            if not self.folder_path or not str(self.folder_path).strip():
                raise ValueError("folder_path is required for type='file'")
            return self
        return self


class DataRetrieverUpdate(BaseModel):
    """Payload parcial para actualizar un data retriever."""

    name: str | None = Field(default=None, min_length=1, max_length=255)
    content_columns: list[str] | None = Field(default=None)
    incremental: bool | None = None
    enabled: bool | None = None
    sql_query: str | None = Field(default=None)
    incremental_sql_query: str | None = Field(default=None)
    folder_path: str | None = Field(default=None)
    file_pattern: str | None = Field(default=None)
    recursive: bool | None = None

    @field_validator("name", mode="before")
    @classmethod
    def strip_name(cls, v: object) -> str | None:
        if v is None:
            return None
        s = str(v).strip()
        if not s:
            raise ValueError("name cannot be empty")
        return s


class DataRetrieverResponse(BaseModel):
    """Respuesta completa de un data retriever."""

    model_config = ConfigDict(from_attributes=True)

    id: int
    name: str
    type: str
    datasource_id: int
    knowledge_id: int
    content_columns: list[str] | None
    incremental: bool
    enabled: bool
    sql_query: str | None
    incremental_sql_query: str | None
    folder_path: str | None
    file_pattern: str | None
    recursive: bool
    last_execution: datetime | None
    last_sync_status: str | None
    last_error_message: str | None
    error_count: int
    created_at: datetime
    updated_at: datetime


class DataRetrieverSyncResponse(BaseModel):
    """Respuesta tras ejecutar sync manual de un data retriever."""

    ok: bool
    documents_created: int = 0
    documents_updated: int = 0
    documents_failed: int = 0
    message: str | None = None


class DataRetrieverImportSofiaResponse(BaseModel):
    """Respuesta tras importar data retrievers desde SofIA Admin."""

    created: int = Field(ge=0)
    skipped_duplicate_names: list[str] = Field(default_factory=list)
    failed: list[str] = Field(default_factory=list)
