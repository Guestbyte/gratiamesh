"""URL base OpenAI-compatible (raíz host:puerto → /v1)."""

from __future__ import annotations

from backend.domain.llm_providers.openai_compat_base import (
    normalize_openai_compat_base_url,
)


def test_normalize_adds_v1_for_openai_root_url() -> None:
    assert (
        normalize_openai_compat_base_url(
            provider_canonical="openai",
            base_url="http://127.0.0.1:4891",
        )
        == "http://127.0.0.1:4891/v1"
    )


def test_normalize_adds_v1_for_non_openai_providers() -> None:
    """Chat4All u otros proxies locales suelen configurarse con proveedor distinto por error."""
    assert (
        normalize_openai_compat_base_url(
            provider_canonical="groq",
            base_url="http://127.0.0.1:4891",
        )
        == "http://127.0.0.1:4891/v1"
    )


def test_normalize_skips_azure_deployment_url() -> None:
    u = "https://example.openai.azure.com/openai/deployments/d1"
    assert normalize_openai_compat_base_url(provider_canonical="azure", base_url=u) == u


def test_normalize_leaves_explicit_v1_unchanged() -> None:
    u = "http://host:4000/v1"
    assert (
        normalize_openai_compat_base_url(provider_canonical="openai", base_url=u) == u
    )
