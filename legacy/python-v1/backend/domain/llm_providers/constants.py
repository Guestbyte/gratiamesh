"""
Catálogo de proveedores LLM alineado con SofIA completo.

Fuente de verdad en el monorepo: `libraries/sofia-core/src/sofia_core/constants/llm.py`
(`LlmConstants`). Mantener el mismo conjunto y orden para tests de contrato.
"""

from __future__ import annotations

from typing import Final

# Mismos identificadores que `LlmConstants` (valores canónicos en API y BD).
PROVIDER_ANTHROPIC: Final = "anthropic"
PROVIDER_AZURE: Final = "azure"
PROVIDER_GROQ: Final = "groq"
PROVIDER_OLLAMA: Final = "ollama"
PROVIDER_OPENAI: Final = "openai"
PROVIDER_GEMINI: Final = "gemini"
PROVIDER_XAI: Final = "xai"
PROVIDER_BEDROCK: Final = "bedrock"
PROVIDER_LITELLM_PROXY: Final = "litellm_proxy"

FULL_SOFIA_PROVIDERS_ORDERED: Final[tuple[str, ...]] = (
    PROVIDER_ANTHROPIC,
    PROVIDER_AZURE,
    PROVIDER_GROQ,
    PROVIDER_OLLAMA,
    PROVIDER_OPENAI,
    PROVIDER_GEMINI,
    PROVIDER_XAI,
    PROVIDER_BEDROCK,
    PROVIDER_LITELLM_PROXY,
)

FULL_SOFIA_PROVIDERS: Final[frozenset[str]] = frozenset(FULL_SOFIA_PROVIDERS_ORDERED)

PROVIDER_DISPLAY_NAMES: Final[dict[str, str]] = {
    PROVIDER_ANTHROPIC: "Anthropic",
    PROVIDER_AZURE: "Azure OpenAI",
    PROVIDER_GROQ: "Groq",
    PROVIDER_OLLAMA: "Ollama",
    PROVIDER_OPENAI: "OpenAI",
    PROVIDER_GEMINI: "Gemini",
    PROVIDER_XAI: "xAI",
    PROVIDER_BEDROCK: "AWS Bedrock",
    PROVIDER_LITELLM_PROXY: "LiteLLM proxy",
}

# Compat: filas antiguas / sync previo usaban `litellm`.
PROVIDER_ALIASES: Final[dict[str, str]] = {
    "litellm": PROVIDER_LITELLM_PROXY,
}
