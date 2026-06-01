from datetime import datetime

from pydantic import BaseModel, ConfigDict, Field, field_validator


class WebhookCreate(BaseModel):
    name: str
    url: str
    event_types: list[str]
    enabled: bool = True
    auth_type: str = "none"
    auth_secret: str = ""
    custom_headers: dict[str, str] = Field(default_factory=dict)

    @field_validator("auth_type")
    @classmethod
    def validate_auth_type(cls, v: str) -> str:
        allowed = {"none", "bearer", "basic", "custom"}
        if v not in allowed:
            raise ValueError(f"auth_type must be one of {sorted(allowed)}")
        return v

    @field_validator("url")
    @classmethod
    def validate_url(cls, v: str) -> str:
        if not v.startswith(("http://", "https://")):
            raise ValueError("url must start with http:// or https://")
        return v


class WebhookUpdate(BaseModel):
    name: str | None = None
    url: str | None = None
    event_types: list[str] | None = None
    enabled: bool | None = None
    auth_type: str | None = None
    auth_secret: str | None = None
    custom_headers: dict[str, str] | None = None

    @field_validator("auth_type")
    @classmethod
    def validate_auth_type(cls, v: str | None) -> str | None:
        if v is None:
            return None
        allowed = {"none", "bearer", "basic", "custom"}
        if v not in allowed:
            raise ValueError(f"auth_type must be one of {sorted(allowed)}")
        return v

    @field_validator("url")
    @classmethod
    def validate_url(cls, v: str | None) -> str | None:
        if v is None:
            return None
        if not v.startswith(("http://", "https://")):
            raise ValueError("url must start with http:// or https://")
        return v


class WebhookResponse(BaseModel):
    id: int
    name: str
    url: str
    event_types: list[str]
    enabled: bool
    auth_type: str
    custom_headers: dict[str, str]
    created_at: datetime
    updated_at: datetime

    model_config = ConfigDict(from_attributes=True)


class WebhookDeliveryResponse(BaseModel):
    id: int
    webhook_id: int
    event_type: str
    payload_json: str
    status_code: int | None
    response_body: str | None
    attempted_at: datetime
    retry_count: int
    success: bool

    model_config = ConfigDict(from_attributes=True)


class WebhookTestResponse(BaseModel):
    success: bool
    status_code: int | None = None
    response_body: str | None = None
    latency_ms: float | None = None
    error: str | None = None

    model_config = ConfigDict(from_attributes=True)


class WebhookTestRequest(BaseModel):
    payload: dict = Field(default_factory=dict)
