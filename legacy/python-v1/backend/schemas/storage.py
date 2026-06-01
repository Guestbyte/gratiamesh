"""Esquemas API para fuentes S3 y bindings por propósito."""

from __future__ import annotations

from datetime import datetime
from typing import Literal

from pydantic import BaseModel, Field

STORAGE_PURPOSES = ("chat_context", "avatars", "scripts", "knowledge")
StoragePurposeLiteral = Literal["chat_context", "avatars", "scripts", "knowledge"]


class StorageSourceCreate(BaseModel):
    name: str = Field(..., min_length=1, max_length=128)
    endpoint_url: str = Field(..., min_length=1, max_length=512)
    region: str = Field(default="us-east-1", max_length=64)
    use_ssl: bool = True
    addressing_style: Literal["path", "virtual"] = "path"
    # Vacíos permiten importar un snapshot sin secretos (el GET nunca devuelve claves).
    access_key: str = Field(default="", max_length=512)
    secret_key: str = Field(default="", max_length=512)


class StorageSourceUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=128)
    endpoint_url: str | None = Field(default=None, min_length=1, max_length=512)
    region: str | None = Field(default=None, max_length=64)
    use_ssl: bool | None = None
    addressing_style: Literal["path", "virtual"] | None = None
    # Si vienen vacíos o None, se conservan los secretos existentes.
    access_key: str | None = None
    secret_key: str | None = None


class StorageSourceResponse(BaseModel):
    id: int
    name: str
    endpoint_url: str
    region: str
    use_ssl: bool
    addressing_style: str
    has_credentials: bool
    created_at: datetime

    model_config = {"from_attributes": True}


class StoragePurposeBindingItem(BaseModel):
    purpose: StoragePurposeLiteral
    storage_source_id: int
    bucket_name: str = Field(..., min_length=1, max_length=256)
    object_prefix: str = Field(default="", max_length=512)


class StoragePurposeBindingResponse(BaseModel):
    purpose: str
    storage_source_id: int
    bucket_name: str
    object_prefix: str

    model_config = {"from_attributes": True}


class StorageBindingsUpdate(BaseModel):
    """Reemplaza todas las asignaciones: solo los propósitos enviados quedan configurados."""

    bindings: list[StoragePurposeBindingItem]


class StorageTestConnectionRequest(BaseModel):
    """Probar S3 sin persistir (formulario previo a guardar)."""

    endpoint_url: str = Field(..., min_length=1)
    region: str = Field(default="us-east-1")
    use_ssl: bool = True
    addressing_style: Literal["path", "virtual"] = "path"
    access_key: str = Field(..., min_length=1)
    secret_key: str = Field(..., min_length=1)
    bucket_name: str | None = Field(
        default=None,
        description="Si se indica, se hace HeadBucket; si no, ListBuckets",
    )


class StorageTestConnectionResponse(BaseModel):
    ok: bool
    message: str
    buckets_sample: list[str] = Field(default_factory=list)


class ResolvedStoragePurpose(BaseModel):
    """Resolución para uso interno / futuros endpoints de upload."""

    purpose: str
    storage_source_id: int
    endpoint_url: str
    region: str
    use_ssl: bool
    addressing_style: str
    bucket_name: str
    object_prefix: str
