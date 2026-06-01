"""Esquema Chat Completions compatible con clientes OpenAI (RooCode, proxy SofIA, etc.)."""

from __future__ import annotations

from typing import Any

from pydantic import BaseModel, ConfigDict, Field, field_validator


def _normalize_content(v: Any) -> Any:
    """Normaliza content: str, list (multipart), None; no fuerza string si es solo tool_calls."""
    if v is None:
        return None
    if isinstance(v, str):
        return v
    if isinstance(v, list):
        parts = []
        for item in v:
            if isinstance(item, dict):
                if item.get("type") == "text" and "text" in item:
                    parts.append(str(item["text"]))
                elif "content" in item:
                    parts.append(str(item.get("content", "")))
            elif isinstance(item, str):
                parts.append(item)
        return "\n".join(parts) if parts else None
    return str(v)


class ChatMessage(BaseModel):
    """
    Mensaje OpenAI; incluye tool_calls / tool_call_id para herramientas.

    `extra="allow"` conserva campos futuros del API.
    """

    model_config = ConfigDict(extra="allow")

    role: str = Field(..., description="system | user | assistant | tool | developer")
    content: Any | None = Field(
        default=None,
        description="Texto, multipart o null (p. ej. assistant solo con tool_calls)",
    )
    name: str | None = None
    tool_calls: list[Any] | None = None
    tool_call_id: str | None = None

    @field_validator("content", mode="before")
    @classmethod
    def coerce_content(cls, v: Any) -> Any:
        return _normalize_content(v)


class ChatCompletionRequest(BaseModel):
    """Cuerpo compatible con Chat Completions (incluye tools, paridad proxy SofIA)."""

    model_config = ConfigDict(extra="ignore")

    model: str = Field(
        ...,
        description="Nombre lógico (`llms.name`), id proveedor (`llms.model_name`), o `agent:{indicator}`",
    )
    messages: list[ChatMessage] = Field(...)
    agent: str | None = Field(
        default=None,
        description="Indicator del agente (tabla `agents`); alternativa a `model=agent:...`",
    )

    @field_validator("model", mode="before")
    @classmethod
    def coerce_model(cls, v: Any) -> str:
        if v is None or (isinstance(v, str) and not v.strip()):
            raise ValueError("model is required")
        return str(v).strip()

    temperature: float | None = Field(
        default=None,
        description="Si no viene, se usa llms.temperature o 1.0",
    )
    max_tokens: int | None = Field(
        default=None,
        description="Límite de tokens de salida; acotado por llms.max_output_tokens",
    )
    stream: bool = Field(default=False, description="true = SSE")

    tools: list[Any] | None = Field(
        default=None,
        description="Definiciones de herramientas (OpenAI function tools)",
    )
    tool_choice: Any | None = Field(
        default=None,
        description="auto | none | required | objeto {type, function}",
    )
    parallel_tool_calls: bool | None = Field(
        default=None,
        description="Si el modelo puede invocar varias tools en paralelo",
    )
    response_format: Any | None = Field(
        default=None, description="JSON mode / structured outputs"
    )
    frequency_penalty: float | None = None
    presence_penalty: float | None = None
    top_p: float | None = None
    stop: Any | None = None
    seed: int | None = None
    user: str | None = None


def chat_messages_to_openai_dicts(messages: list[ChatMessage]) -> list[dict[str, Any]]:
    """Serializa mensajes al formato que espera el SDK OpenAI (sin perder tool_calls)."""
    out: list[dict[str, Any]] = []
    for m in messages:
        d = m.model_dump(exclude_none=True, mode="json")
        out.append(d)
    return out


def openai_create_extras_from_request(body: ChatCompletionRequest) -> dict[str, Any]:
    """Parámetros opcionales para `chat.completions.create` (tools, penalties, etc.)."""
    extras: dict[str, Any] = {}
    if body.tools is not None:
        extras["tools"] = body.tools
    if body.tool_choice is not None:
        extras["tool_choice"] = body.tool_choice
    if body.parallel_tool_calls is not None:
        extras["parallel_tool_calls"] = body.parallel_tool_calls
    if body.response_format is not None:
        extras["response_format"] = body.response_format
    if body.frequency_penalty is not None:
        extras["frequency_penalty"] = body.frequency_penalty
    if body.presence_penalty is not None:
        extras["presence_penalty"] = body.presence_penalty
    if body.top_p is not None:
        extras["top_p"] = body.top_p
    if body.stop is not None:
        extras["stop"] = body.stop
    if body.seed is not None:
        extras["seed"] = body.seed
    if body.user is not None:
        extras["user"] = body.user
    return extras
