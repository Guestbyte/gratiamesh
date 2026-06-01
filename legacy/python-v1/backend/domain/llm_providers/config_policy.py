"""
Reglas de configuración por proveedor (opción B — lista cerrada + validación explícita).

SofIA Light solo ejecuta chat vía cliente OpenAI-compatible; esta capa valida que los
campos mínimos existan según el tipo de proveedor (paridad de formulario con SofIA Admin).
"""

from __future__ import annotations

from typing import Any

from backend.domain.llm_providers.constants import (
    PROVIDER_AZURE,
    PROVIDER_LITELLM_PROXY,
    PROVIDER_OLLAMA,
    PROVIDER_OPENAI,
)


class LlmProviderConfigError(ValueError):
    """Configuración incompleta o inválida para el proveedor indicado."""


def _nonempty_str(v: Any) -> bool:
    return isinstance(v, str) and bool(v.strip())


def _extra_dict(extra: dict[str, Any] | None) -> dict[str, Any]:
    if extra is None:
        return {}
    if not isinstance(extra, dict):
        return {}
    return extra


def validate_llm_provider_configuration(
    *,
    provider_canonical: str,
    base_url: str | None,
    api_key: str | None,
    extra: dict[str, Any] | None,
) -> None:
    """
    Valida campos requeridos para persistir un LLM (crear o estado fusionado en update).

    Raises:
        LlmProviderConfigError: si falta algún campo obligatorio para ese proveedor.
    """
    key_ok = _nonempty_str(api_key)
    base_ok = _nonempty_str(base_url)
    ex = _extra_dict(extra)

    if provider_canonical == PROVIDER_OLLAMA:
        if not base_ok:
            raise LlmProviderConfigError(
                "Ollama: indica base_url del endpoint compatible OpenAI "
                "(p. ej. http://localhost:11434/v1)."
            )
        return

    if not key_ok:
        raise LlmProviderConfigError(
            f"El proveedor {provider_canonical!r} requiere api_key (o conserva la clave "
            "al editar sin enviar el campo)."
        )

    if provider_canonical == PROVIDER_AZURE:
        if not base_ok:
            raise LlmProviderConfigError("Azure OpenAI: base_url es obligatoria.")
        ver = ex.get("api_version")
        if not _nonempty_str(ver):
            raise LlmProviderConfigError(
                "Azure OpenAI: define extra.api_version (p. ej. 2024-02-15-preview)."
            )
        return

    if provider_canonical == PROVIDER_OPENAI:
        return

    if provider_canonical == PROVIDER_LITELLM_PROXY:
        if not base_ok:
            raise LlmProviderConfigError(
                "LiteLLM proxy: indica base_url del proxy (OpenAI-compatible, p. ej. "
                "http://host:4000/v1)."
            )
        if ex.get("litellm_instance_id") is not None:
            return
        rp = ex.get("real_provider")
        if not _nonempty_str(rp):
            raise LlmProviderConfigError(
                "LiteLLM proxy: define extra.real_provider con el proveedor de backend "
                "(p. ej. openai, azure) o sincroniza desde una instancia LiteLLM."
            )
        return

    # anthropic, groq, gemini, xai, bedrock: api_key obligatoria; base_url opcional
    # (proxy / gateway compatible OpenAI).
    return
