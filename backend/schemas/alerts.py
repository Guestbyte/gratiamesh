"""
Schemas para sistema de alertas.
"""

from __future__ import annotations

from datetime import datetime
from typing import Any, Literal

from pydantic import BaseModel, Field

AlertSeverity = Literal["info", "warning", "critical"]
AlertState = Literal["OK", "PENDING", "FIRING"]


class AlertRuleBase(BaseModel):
    name: str = Field(min_length=1, max_length=128)
    enabled: bool = True
    severity: AlertSeverity = "warning"
    type: str = Field(min_length=1, max_length=64)
    config: dict[str, Any] = Field(default_factory=dict)
    schedule_seconds: int = Field(default=60, ge=10, le=24 * 3600)
    for_seconds: int = Field(default=0, ge=0, le=24 * 3600)
    cooldown_seconds: int = Field(default=3600, ge=0, le=7 * 24 * 3600)
    to_emails: list[str] = Field(default_factory=list)
    cc_emails: list[str] = Field(default_factory=list)


class AlertRuleCreate(AlertRuleBase):
    pass


class AlertRuleUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=128)
    enabled: bool | None = None
    severity: AlertSeverity | None = None
    type: str | None = Field(default=None, min_length=1, max_length=64)
    config: dict[str, Any] | None = None
    schedule_seconds: int | None = Field(default=None, ge=10, le=24 * 3600)
    for_seconds: int | None = Field(default=None, ge=0, le=24 * 3600)
    cooldown_seconds: int | None = Field(default=None, ge=0, le=7 * 24 * 3600)
    to_emails: list[str] | None = None
    cc_emails: list[str] | None = None


class AlertRuleResponse(AlertRuleBase):
    id: int
    created_at: datetime
    updated_at: datetime | None = None

    model_config = {"from_attributes": True}


class AlertRuleStateResponse(BaseModel):
    rule_id: int
    state: AlertState
    first_met_at: datetime | None = None
    last_eval_at: datetime | None = None
    last_triggered_at: datetime | None = None
    last_notified_at: datetime | None = None
    mute_until: datetime | None = None
    last_error: str | None = None
    last_context: dict[str, Any] | None = None

    model_config = {"from_attributes": True}


class AlertRuleWithStateResponse(BaseModel):
    rule: AlertRuleResponse
    state: AlertRuleStateResponse | None = None


class AlertsListResponse(BaseModel):
    items: list[AlertRuleWithStateResponse]


class AlertMuteRequest(BaseModel):
    mute_seconds: int = Field(ge=0, le=30 * 24 * 3600)


class AlertTestEmailRequest(BaseModel):
    to_email: str = Field(min_length=3, max_length=320)


class AlertTestEmailResponse(BaseModel):
    success: bool
    error: str | None = None

