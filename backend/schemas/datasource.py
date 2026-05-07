"""Esquemas REST para datasources unificados."""

from __future__ import annotations

from datetime import datetime
from typing import Any

from pydantic import BaseModel, Field, field_serializer, field_validator

from backend.domain.datasource_types import DATASOURCE_TYPE_SET

_SENSITIVE_KEYS: frozenset[str] = frozenset({
    "password",
    "user_pat",
    "client_secret",
    "aws_secret_access_key",
    "private_key",
    "api_key",
    "smtp_password",
    "sendgrid_api_key",
    "resend_api_key",
})


def _mask_sensitive(value: Any) -> Any:
    if isinstance(value, dict):
        return {
            k: "***" if k in _SENSITIVE_KEYS else _mask_sensitive(v)
            for k, v in value.items()
        }
    if isinstance(value, list):
        return [_mask_sensitive(v) for v in value]
    return value


class DatasourceBase(BaseModel):
    name: str = Field(..., min_length=1, max_length=255)
    type: str = Field(..., max_length=32)
    config: dict[str, Any] = Field(default_factory=dict)
    enabled: bool = True
    note: str | None = Field(default=None, max_length=4000)

    @field_validator("name", mode="before")
    @classmethod
    def strip_name(cls, v: object) -> str:
        s = str(v or "").strip()
        if not s:
            raise ValueError("name is required")
        return s

    @field_validator("type")
    @classmethod
    def validate_type(cls, v: str) -> str:
        t = (v or "").strip()
        if t not in DATASOURCE_TYPE_SET:
            raise ValueError(
                f"type must be one of: {', '.join(sorted(DATASOURCE_TYPE_SET))}"
            )
        return t


class DatasourceCreate(DatasourceBase):
    sofia_source_id: str | None = Field(default=None, max_length=64)


class DatasourceUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=255)
    type: str | None = Field(default=None, max_length=32)
    config: dict[str, Any] | None = None
    enabled: bool | None = None
    note: str | None = Field(default=None, max_length=4000)

    @field_validator("type")
    @classmethod
    def validate_type(cls, v: str | None) -> str | None:
        if v is None:
            return None
        t = v.strip()
        if t not in DATASOURCE_TYPE_SET:
            raise ValueError(
                f"type must be one of: {', '.join(sorted(DATASOURCE_TYPE_SET))}"
            )
        return t


class DatasourceResponse(BaseModel):
    model_config = {"from_attributes": True}

    id: int
    name: str
    type: str
    config: dict[str, Any]
    sofia_source_id: str | None
    enabled: bool
    note: str | None
    created_at: datetime
    updated_at: datetime

    @field_serializer("config")
    def mask_config(self, value: dict[str, Any]) -> dict[str, Any]:
        return _mask_sensitive(value)


class DatasourceProbeRequest(BaseModel):
    type: str
    config: dict[str, Any] = Field(default_factory=dict)

    @field_validator("type")
    @classmethod
    def validate_type(cls, v: str) -> str:
        t = (v or "").strip()
        if t not in DATASOURCE_TYPE_SET:
            raise ValueError(
                f"type must be one of: {', '.join(sorted(DATASOURCE_TYPE_SET))}"
            )
        return t


class DatasourceProbeResponse(BaseModel):
    ok: bool
    message: str | None = None
    sample: dict[str, Any] | None = None


class DatasourceImportSofiaResponse(BaseModel):
    created: int = Field(ge=0)
    skipped_duplicate_names: list[str] = Field(default_factory=list)
    skipped_duplicate_sofia_ids: list[str] = Field(default_factory=list)
    failed: list[str] = Field(default_factory=list)
