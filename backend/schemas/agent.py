"""Esquemas Pydantic para agentes (paridad con CopilotPath en SofIA Admin)."""

from __future__ import annotations

from datetime import datetime
from typing import Any

from pydantic import BaseModel, Field, field_validator, model_validator

AGENT_PATH_TYPES = frozenset(
    {"supervisor", "chain", "agent", "custom_agent", "external_agent"}
)


class AgentBase(BaseModel):
    indicator: str = Field(..., min_length=1, max_length=255)
    description: str = ""
    agent_type: str = Field(default="agent", max_length=32)
    llm_id: int | None = None
    agent_prompt: str | None = None
    tool_ids: list[str] | None = None
    knowledge_ids: list[int] | None = Field(
        default=None,
        description="IDs de bases Knowledge para RAG (chat /knowledge/chat); máx. 20.",
    )
    roles: list[str] | None = None
    temperature: float | None = Field(default=None, ge=0, le=1)
    enabled: bool = True
    extra: dict[str, Any] | None = None

    @field_validator("indicator", mode="before")
    @classmethod
    def strip_indicator(cls, v: Any) -> str:
        s = str(v or "").strip()
        if not s:
            raise ValueError("indicator is required")
        return s

    @field_validator("agent_type")
    @classmethod
    def validate_agent_type(cls, v: str) -> str:
        if v not in AGENT_PATH_TYPES:
            raise ValueError(
                f"agent_type must be one of: {', '.join(sorted(AGENT_PATH_TYPES))}"
            )
        return v

    @field_validator("tool_ids", mode="before")
    @classmethod
    def empty_tool_ids(cls, v: Any) -> list[str] | None:
        if v is None:
            return None
        if not isinstance(v, list):
            raise ValueError("tool_ids must be a list of strings")
        return [str(x) for x in v]

    @field_validator("knowledge_ids", mode="before")
    @classmethod
    def norm_knowledge_ids_create(cls, v: Any) -> list[int] | None:
        if v is None:
            return None
        if not isinstance(v, list):
            raise ValueError("knowledge_ids must be a list of integers")
        out = [int(x) for x in v]
        if len(out) > 20:
            raise ValueError("knowledge_ids supports at most 20 entries")
        return out

    @field_validator("roles", mode="before")
    @classmethod
    def default_roles(cls, v: Any) -> list[str] | None:
        if v is None:
            return None
        if not isinstance(v, list):
            raise ValueError("roles must be a list of strings")
        return [str(x) for x in v]


class AgentCreate(AgentBase):
    @model_validator(mode="after")
    def external_rules(self) -> AgentCreate:
        if self.agent_type == "external_agent":
            if self.llm_id is not None:
                raise ValueError("external_agent must not set llm_id")
            if self.tool_ids and len(self.tool_ids) > 0:
                raise ValueError("external_agent must not set tool_ids")
            if self.knowledge_ids and len(self.knowledge_ids) > 0:
                raise ValueError("external_agent must not set knowledge_ids")
            ex = self.extra
            if not isinstance(ex, dict) or "api_config" not in ex:
                raise ValueError(
                    "external_agent requires extra.api_config (JSON object)"
                )
        return self


class AgentUpdate(BaseModel):
    description: str | None = None
    agent_type: str | None = Field(default=None, max_length=32)
    llm_id: int | None = None
    agent_prompt: str | None = None
    tool_ids: list[str] | None = None
    knowledge_ids: list[int] | None = Field(
        default=None,
        description="Sustituye la lista de bases Knowledge vinculadas (o [] para limpiar).",
    )
    roles: list[str] | None = None
    temperature: float | None = Field(default=None, ge=0, le=1)
    enabled: bool | None = None
    extra: dict[str, Any] | None = None

    @field_validator("agent_type")
    @classmethod
    def validate_agent_type(cls, v: str | None) -> str | None:
        if v is None:
            return None
        if v not in AGENT_PATH_TYPES:
            raise ValueError(
                f"agent_type must be one of: {', '.join(sorted(AGENT_PATH_TYPES))}"
            )
        return v

    @field_validator("tool_ids", mode="before")
    @classmethod
    def empty_tool_ids(cls, v: Any) -> list[str] | None:
        if v is None:
            return None
        if not isinstance(v, list):
            raise ValueError("tool_ids must be a list of strings")
        return [str(x) for x in v]

    @field_validator("knowledge_ids", mode="before")
    @classmethod
    def norm_knowledge_ids_patch(cls, v: Any) -> list[int] | None:
        if v is None:
            return None
        if not isinstance(v, list):
            raise ValueError("knowledge_ids must be a list of integers")
        out = [int(x) for x in v]
        if len(out) > 20:
            raise ValueError("knowledge_ids supports at most 20 entries")
        return out

    @field_validator("roles", mode="before")
    @classmethod
    def roles_list(cls, v: Any) -> list[str] | None:
        if v is None:
            return None
        if not isinstance(v, list):
            raise ValueError("roles must be a list of strings")
        return [str(x) for x in v]


class AgentResponse(BaseModel):
    model_config = {"from_attributes": True}

    id: int
    indicator: str
    description: str
    agent_type: str
    llm_id: int | None
    llm_name: str | None = None
    agent_prompt: str | None
    tool_ids: list[str]
    knowledge_ids: list[int] = Field(default_factory=list)
    roles: list[str]
    temperature: float | None
    enabled: bool
    extra: dict[str, Any] | None
    avatar_url: str | None = None
    created_at: datetime
    updated_at: datetime


class AgentSetEnabled(BaseModel):
    enabled: bool


class AgentTopologyResponse(BaseModel):
    """Grafo agente → LLM vinculado para la UI de edición."""

    agent_id: int
    indicator: str
    agent_type: str
    enabled: bool
    llm_id: int | None = None
    llm_name: str | None = None


class AgentImportSofiaResponse(BaseModel):
    """Resultado de POST /agents/import-sofia (export JSON SofIA Admin, chunk `copilots`)."""

    created: int = Field(ge=0, description="Agentes nuevos insertados")
    skipped_duplicate_indicators: list[str] = Field(
        default_factory=list,
        description="Indicadores que ya existían en SofIA Light",
    )
    failed: list[str] = Field(
        default_factory=list,
        description="Errores por fila (indicador + motivo)",
    )
