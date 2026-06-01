"""
Normalización de la cadena `provider` hacia el identificador canónico de SofIA.
"""

from __future__ import annotations

from backend.domain.llm_providers.constants import (
    FULL_SOFIA_PROVIDERS,
    FULL_SOFIA_PROVIDERS_ORDERED,
    PROVIDER_ALIASES,
)


class UnknownLlmProviderError(ValueError):
    """Valor de proveedor no reconocido (lista cerrada opción B)."""


def normalize_llm_provider(raw: str) -> str:
    """
    Devuelve el identificador canónico (p. ej. `litellm_proxy`).
    Raises:
        UnknownLlmProviderError: si está vacío o no está en el catálogo.
    """
    s = (raw or "").strip().lower()
    if not s:
        raise UnknownLlmProviderError("El proveedor no puede estar vacío")
    canonical = PROVIDER_ALIASES.get(s, s)
    if canonical not in FULL_SOFIA_PROVIDERS:
        allowed = ", ".join(FULL_SOFIA_PROVIDERS_ORDERED)
        raise UnknownLlmProviderError(
            f"Proveedor no permitido: {raw!r}. Valores admitidos: {allowed}"
        )
    return canonical
