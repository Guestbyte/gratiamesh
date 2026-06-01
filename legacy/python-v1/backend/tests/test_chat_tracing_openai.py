"""Fábrica de cliente OpenAI para chat /raw."""

from __future__ import annotations

import pytest

from backend.services.chat_tracing_openai import build_chat_tracing_openai_client
from backend.services.langfuse_tracing import LangfuseChatConfig
from backend.services.langsmith_tracing import LangSmithChatConfig


def test_build_rejects_both_configs() -> None:
    lf = LangfuseChatConfig(public_key="p", secret_key="s", host="http://h")
    ls = LangSmithChatConfig(
        api_key="k",
        api_url="https://api.smith.langchain.com",
        project="d",
        workspace_id=None,
    )
    with pytest.raises(RuntimeError, match="exclusión mutua"):
        build_chat_tracing_openai_client(
            api_key="ak",
            base_url="https://api.openai.com/v1",
            langfuse=lf,
            langsmith=ls,
        )
