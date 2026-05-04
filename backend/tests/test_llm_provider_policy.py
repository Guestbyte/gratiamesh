"""Reglas por proveedor (config_policy)."""

from __future__ import annotations

import pytest

from backend.domain.llm_providers.config_policy import (
    LlmProviderConfigError,
    validate_llm_provider_configuration,
)


def test_azure_requires_base_and_api_version() -> None:
    with pytest.raises(LlmProviderConfigError, match="api_version"):
        validate_llm_provider_configuration(
            provider_canonical="azure",
            base_url="https://x.openai.azure.com/",
            api_key="k",
            extra={},
        )
    validate_llm_provider_configuration(
        provider_canonical="azure",
        base_url="https://x.openai.azure.com/",
        api_key="k",
        extra={"api_version": "2024-02-15-preview"},
    )


def test_ollama_requires_base_url() -> None:
    with pytest.raises(LlmProviderConfigError, match="base_url"):
        validate_llm_provider_configuration(
            provider_canonical="ollama",
            base_url=None,
            api_key=None,
            extra={},
        )


def test_openai_requires_api_key() -> None:
    with pytest.raises(LlmProviderConfigError, match="api_key"):
        validate_llm_provider_configuration(
            provider_canonical="openai",
            base_url=None,
            api_key=None,
            extra={},
        )


def test_litellm_proxy_requires_base_and_real_provider_or_sync() -> None:
    with pytest.raises(LlmProviderConfigError, match="base_url"):
        validate_llm_provider_configuration(
            provider_canonical="litellm_proxy",
            base_url=None,
            api_key="k",
            extra={},
        )
    with pytest.raises(LlmProviderConfigError, match="real_provider"):
        validate_llm_provider_configuration(
            provider_canonical="litellm_proxy",
            base_url="http://localhost:4000/v1",
            api_key="k",
            extra={},
        )
    validate_llm_provider_configuration(
        provider_canonical="litellm_proxy",
        base_url="http://localhost:4000/v1",
        api_key="k",
        extra={"real_provider": "openai"},
    )
    validate_llm_provider_configuration(
        provider_canonical="litellm_proxy",
        base_url="http://localhost:4000/v1",
        api_key="k",
        extra={"litellm_instance_id": 1},
    )
