"""
Construcción del AsyncOpenAI para chat /raw: Langfuse XOR LangSmith XOR ninguno.
"""

from __future__ import annotations

import os
from typing import Any

from backend.services.langfuse_tracing import (
    LangfuseChatConfig,
    langfuse_create_extras,
    make_async_openai_client,
)
from backend.services.langsmith_tracing import (
    LangSmithChatConfig,
    make_langsmith_async_openai_client,
)


def build_chat_tracing_openai_client(
    *,
    api_key: str,
    base_url: str,
    langfuse: LangfuseChatConfig | None,
    langsmith: LangSmithChatConfig | None,
    timeout_seconds: float | None = None,
) -> tuple[Any, dict[str, Any]]:
    """
    Devuelve (cliente, kwargs extra para ``chat.completions.create``).
    Invariante: como máximo uno de langfuse/langsmith; si ambos vinieran, es error de programación.
    """
    if os.getenv("SOFIA_LOAD_TEST_MOCK_LLM") == "1":
        from backend.services.mock_llm_client import MockAsyncOpenAI

        return MockAsyncOpenAI(), {}
    if langfuse is not None and langsmith is not None:
        raise RuntimeError("Langfuse y LangSmith activos: violación de exclusión mutua")
    if langfuse is not None:
        c = make_async_openai_client(
            api_key=api_key,
            base_url=base_url,
            langfuse=langfuse,
            timeout=timeout_seconds,
        )
        return c, langfuse_create_extras(langfuse)
    if langsmith is not None:
        c = make_langsmith_async_openai_client(
            api_key=api_key,
            base_url=base_url,
            config=langsmith,
            timeout=timeout_seconds,
        )
        return c, {}
    c = make_async_openai_client(
        api_key=api_key, base_url=base_url, langfuse=None, timeout=timeout_seconds
    )
    return c, {}
