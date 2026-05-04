"""
Esquemas Pydantic para configuración de instancias LiteLLM.
"""

from __future__ import annotations

from datetime import datetime

from pydantic import BaseModel, Field


class LiteLLMInstanceBase(BaseModel):
    name: str = Field(..., min_length=1, max_length=128)
    base_url: str = Field(..., min_length=1, max_length=2048)
    import_enabled: bool = Field(default=True)
    include_model_ids_csv: str = Field(default="", max_length=20000)
    exclude_model_ids_csv: str = Field(default="", max_length=20000)


class LiteLLMInstanceCreate(LiteLLMInstanceBase):
    api_key: str | None = Field(default=None, max_length=4096)


class LiteLLMInstanceUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=128)
    base_url: str | None = Field(default=None, min_length=1, max_length=2048)
    api_key: str | None = Field(default=None, max_length=4096)
    import_enabled: bool | None = None
    include_model_ids_csv: str | None = Field(default=None, max_length=20000)
    exclude_model_ids_csv: str | None = Field(default=None, max_length=20000)


class LiteLLMInstanceResponse(LiteLLMInstanceBase):
    id: int
    last_sync_at: datetime | None = None
    last_sync_message: str | None = None
    created_at: datetime

    api_key_masked: str | None = None

