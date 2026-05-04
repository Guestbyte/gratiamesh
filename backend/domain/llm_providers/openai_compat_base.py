"""Helpers para URLs base compatibles con el cliente OpenAI (SofIA Light /raw)."""

from __future__ import annotations

from typing import Final

from urllib.parse import urlsplit, urlunsplit

from backend.domain.llm_providers.constants import PROVIDER_AZURE, PROVIDER_GEMINI

# Misma política que embeddings y LiteLLM hacia Google: ruta `…/v1beta/openai` (no termina en `/v1`).
DEFAULT_OPENAI_BASE: Final = "https://api.openai.com/v1"
DEFAULT_GEMINI_OPENAI_BASE: Final = (
    "https://generativelanguage.googleapis.com/v1beta/openai"
)


def default_openai_compat_base_url_for_provider(*, provider_canonical: str) -> str:
    """
    Base URL por defecto cuando el LLM no define ``base_url``.

    Google Gemini (clave ``AIza…``) debe usar el endpoint OpenAI-compatible oficial, no ``api.openai.com``.
    """
    p = (provider_canonical or "").strip().lower()
    return DEFAULT_GEMINI_OPENAI_BASE if p == PROVIDER_GEMINI else DEFAULT_OPENAI_BASE


def normalize_openai_compat_base_url(*, provider_canonical: str, base_url: str) -> str:
    """
    Si la URL es absoluta y el path está vacío (solo host[:puerto]), añade ``/v1``.

    Azure OpenAI lleva el deployment en el path; no se modifica.
    """
    if provider_canonical == PROVIDER_AZURE:
        return base_url
    raw = (base_url or "").strip()
    if not raw:
        return raw
    parsed = urlsplit(raw)
    if not parsed.scheme or not parsed.netloc:
        return raw
    if (parsed.path or "") not in ("", "/"):
        return raw
    return urlunsplit(
        (
            parsed.scheme,
            parsed.netloc,
            "/v1",
            parsed.query,
            parsed.fragment,
        )
    )
