"""Esquemas Pydantic para LLM."""

from __future__ import annotations

from datetime import datetime

from pydantic import BaseModel, Field, field_validator, model_validator

from backend.domain.llm_providers import (
    UnknownLlmProviderError,
    normalize_llm_provider,
    validate_llm_provider_configuration,
)


class LLMBase(BaseModel):
    """Campos base para crear/actualizar un LLM."""

    name: str = Field(..., description="Nombre amigable del modelo")
    provider: str = Field(
        ...,
        description="Proveedor canónico SofIA (lista cerrada), p. ej. openai, azure",
    )
    model_name: str = Field(..., description="Identificador del modelo en el proveedor")
    base_url: str | None = Field(
        default=None, description="URL base del endpoint del proveedor (opcional)"
    )
    api_key: str | None = Field(
        default=None, description="API key o token del proveedor (opcional)"
    )
    enabled: bool = Field(default=True, description="Si el modelo está habilitado")
    max_input_tokens: int | None = Field(
        default=None, description="Límite de tokens de entrada (opcional)"
    )
    max_output_tokens: int | None = Field(
        default=None, description="Límite de tokens de salida (opcional)"
    )
    temperature: float | None = Field(
        default=None, description="Temperatura por defecto para el modelo (opcional)"
    )
    extra: dict | None = Field(
        default=None,
        description="Configuración extra libre en JSON",
    )

    @field_validator("provider", mode="before")
    @classmethod
    def _canonicalize_provider(cls, v: object) -> str:
        if not isinstance(v, str):
            raise ValueError("provider debe ser texto")
        try:
            return normalize_llm_provider(v)
        except UnknownLlmProviderError as e:
            raise ValueError(str(e)) from e


class LLMCreate(LLMBase):
    """Payload para crear un LLM."""

    @model_validator(mode="after")
    def _validate_provider_fields(self) -> LLMCreate:
        try:
            validate_llm_provider_configuration(
                provider_canonical=self.provider,
                base_url=self.base_url,
                api_key=self.api_key,
                extra=self.extra,
            )
        except ValueError as e:
            raise ValueError(str(e)) from e
        return self


class LLMUpdate(BaseModel):
    """Payload para actualizar un LLM (todos los campos opcionales)."""

    name: str | None = None
    provider: str | None = None
    model_name: str | None = None
    base_url: str | None = None
    api_key: str | None = None
    enabled: bool | None = None
    max_input_tokens: int | None = None
    max_output_tokens: int | None = None
    temperature: float | None = None
    extra: dict | None = None

    @field_validator("provider", mode="before")
    @classmethod
    def _canonicalize_provider_optional(cls, v: object) -> str | None:
        if v is None:
            return None
        if not isinstance(v, str):
            raise ValueError("provider debe ser texto")
        try:
            return normalize_llm_provider(v)
        except UnknownLlmProviderError as e:
            raise ValueError(str(e)) from e


class LLMSetEnabled(BaseModel):
    """Payload específico para activar/desactivar un LLM."""

    enabled: bool


class LLMResponse(LLMBase):
    """Respuesta con un LLM completo."""

    id: int
    created_at: datetime
    updated_at: datetime
    model_config = {"from_attributes": True}


class LLMTestConnectionRequest(BaseModel):
    """Prueba de conectividad sin persistir (similar a SofIA admin `test-connectivity`)."""

    provider: str | None = Field(
        default=None,
        description="Proveedor canónico SofIA; con llm_id puede omitirse (se toma de BD)",
    )
    model_name: str | None = Field(
        default=None,
        description="Id del modelo en el proveedor; con llm_id puede omitirse (se toma de BD)",
    )
    base_url: str | None = Field(default=None, description="URL base opcional")
    api_key: str | None = Field(
        default=None,
        description="Clave; si vacío y hay llm_id, se usa la guardada en BD",
    )
    temperature: float | None = Field(
        default=None,
        description="Opcional; por defecto 1.0 en la prueba",
    )
    llm_id: int | None = Field(
        default=None,
        description="Si se envía solo llm_id, se usan provider/model/clave de ese LLM (p. ej. botón en listado).",
    )
    extra: dict | None = Field(
        default=None,
        description="Claves extra para validar el proveedor (p. ej. api_version en Azure)",
    )

    @field_validator("provider", mode="before")
    @classmethod
    def _canonicalize_test_provider(cls, v: object) -> str | None:
        if v is None:
            return None
        if not isinstance(v, str):
            raise ValueError("provider debe ser texto")
        s = v.strip()
        if not s:
            return None
        try:
            return normalize_llm_provider(s)
        except UnknownLlmProviderError as e:
            raise ValueError(str(e)) from e

    @model_validator(mode="after")
    def _llm_id_or_provider_and_model(self) -> LLMTestConnectionRequest:
        if self.llm_id is not None:
            if self.llm_id <= 0:
                raise ValueError("llm_id debe ser positivo")
            return self
        if not self.provider or not (self.model_name or "").strip():
            raise ValueError(
                "Se requiere llm_id, o bien provider y model_name no vacíos"
            )
        return self


class LLMTestConnectionResponse(BaseModel):
    """Resultado de la prueba (HTTP 200 con success true/false)."""

    success: bool
    error: str | None = None


class LLMImportSofiaResponse(BaseModel):
    """Resultado de POST /llm/import-sofia (export JSON SofIA Admin)."""

    created: int = Field(ge=0, description="Filas nuevas insertadas")
    skipped_duplicate_names: list[str] = Field(
        default_factory=list,
        description="Nombres que ya existían en SofIA Light",
    )
    skipped_unsupported: list[str] = Field(
        default_factory=list,
        description="Entradas omitidas (p. ej. type=stt)",
    )
    failed: list[str] = Field(
        default_factory=list,
        description="Errores por fila (nombre + motivo)",
    )


class LLMTopologyAgentRef(BaseModel):
    """Agente que referencia un LLM (`llm_id`)."""

    id: int
    indicator: str
    agent_type: str
    enabled: bool


class LLMTopologyResponse(BaseModel):
    """Grafo LLM → agentes para la UI de edición."""

    llm_id: int
    llm_name: str
    agents: list[LLMTopologyAgentRef] = Field(default_factory=list)
