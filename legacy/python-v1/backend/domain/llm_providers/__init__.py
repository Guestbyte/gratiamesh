"""Reglas y catálogo de proveedores LLM (paridad lista cerrada con SofIA completo)."""

from backend.domain.llm_providers.catalog import (
    LLMProviderCatalogEntry,
    ProviderFieldSpec,
    build_llm_provider_catalog,
)
from backend.domain.llm_providers.config_policy import (
    LlmProviderConfigError,
    validate_llm_provider_configuration,
)
from backend.domain.llm_providers.constants import (
    FULL_SOFIA_PROVIDERS,
    FULL_SOFIA_PROVIDERS_ORDERED,
)
from backend.domain.llm_providers.normalize import (
    UnknownLlmProviderError,
    normalize_llm_provider,
)

__all__ = [
    "FULL_SOFIA_PROVIDERS",
    "FULL_SOFIA_PROVIDERS_ORDERED",
    "LLMProviderCatalogEntry",
    "LlmProviderConfigError",
    "ProviderFieldSpec",
    "UnknownLlmProviderError",
    "build_llm_provider_catalog",
    "normalize_llm_provider",
    "validate_llm_provider_configuration",
]
