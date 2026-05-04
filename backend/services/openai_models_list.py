"""Construye la lista OpenAI-style de modelos habilitados (chat)."""

from __future__ import annotations

from sqlalchemy.orm import Session

from backend.schemas.openai_models_list import OpenAIModelItem, OpenAIModelListResponse
from backend.services.agents_crud import list_enabled_agents_for_chat_models
from backend.services.llm_crud import list_enabled_llms

# Paridad con proxy SofIA (`owned_by` / `provider` en listados)
RAW_MODELS_OWNER = "sofia"
RAW_MODELS_PROVIDER = "sofia-raw"
RAW_AGENT_OWNER = "sofia-agent"
RAW_AGENT_PROVIDER = "gratiamesh-agents"


def build_openai_models_list_response(db: Session) -> OpenAIModelListResponse:
    """LLMs habilitados (`id` = `llms.name`) más agentes (`id` = `agent:{indicator}`)."""
    rows = list_enabled_llms(db)
    agents = list_enabled_agents_for_chat_models(db)
    data: list[OpenAIModelItem] = [
        OpenAIModelItem(
            id=llm.name,
            created=None,
            object="model",
            owned_by=RAW_MODELS_OWNER,
            provider=RAW_MODELS_PROVIDER,
        )
        for llm in rows
    ]
    for a in agents:
        data.append(
            OpenAIModelItem(
                id=f"agent:{a.indicator}",
                created=None,
                object="model",
                owned_by=RAW_AGENT_OWNER,
                provider=RAW_AGENT_PROVIDER,
                description=(a.description or "")[:512] or None,
            )
        )
    return OpenAIModelListResponse(data=data)
