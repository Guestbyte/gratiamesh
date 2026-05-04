"""
Catálogo expuesto por API para que el frontend y los tests de contrato compartan la misma
definición de proveedores y campos esperados.
"""

from __future__ import annotations

from pydantic import BaseModel, Field

from backend.domain.llm_providers.constants import (
    FULL_SOFIA_PROVIDERS_ORDERED,
    PROVIDER_DISPLAY_NAMES,
    PROVIDER_LITELLM_PROXY,
)


class ProviderFieldSpec(BaseModel):
    """Campo de configuración (columna LLM o clave en `extra`)."""

    key: str
    name: str
    type: str = Field(description="text | password")
    required: bool
    in_extra: bool = Field(description="True si vive en el JSON extra")


class LLMProviderCatalogEntry(BaseModel):
    key: str
    name: str
    fields: list[ProviderFieldSpec]
    note: str | None = Field(
        default=None,
        description="SofIA Light usa un único cliente OpenAI-compatible; la URL debe "
        "exponer chat completions en ese formato salvo que uses un proxy.",
    )


def build_llm_provider_catalog() -> list[LLMProviderCatalogEntry]:
    """Construye el catálogo servido por GET /api/v1/llm/providers."""
    common_api_key = ProviderFieldSpec(
        key="api_key",
        name="API key",
        type="password",
        required=True,
        in_extra=False,
    )
    common_base = ProviderFieldSpec(
        key="base_url",
        name="Base URL",
        type="text",
        required=False,
        in_extra=False,
    )

    def entry(
        key: str,
        *,
        fields: list[ProviderFieldSpec],
        note: str | None = None,
    ) -> LLMProviderCatalogEntry:
        return LLMProviderCatalogEntry(
            key=key,
            name=PROVIDER_DISPLAY_NAMES.get(key, key),
            fields=fields,
            note=note,
        )

    rows: list[LLMProviderCatalogEntry] = []
    for k in FULL_SOFIA_PROVIDERS_ORDERED:
        if k == "anthropic":
            rows.append(entry(k, fields=[common_api_key]))
        elif k == "azure":
            rows.append(
                entry(
                    k,
                    fields=[
                        ProviderFieldSpec(
                            key="base_url",
                            name="Base URL (recurso Azure)",
                            type="text",
                            required=True,
                            in_extra=False,
                        ),
                        common_api_key,
                        ProviderFieldSpec(
                            key="api_version",
                            name="API version",
                            type="text",
                            required=True,
                            in_extra=True,
                        ),
                    ],
                )
            )
        elif k == "groq":
            rows.append(entry(k, fields=[common_api_key, common_base]))
        elif k == "ollama":
            rows.append(
                entry(
                    k,
                    fields=[
                        ProviderFieldSpec(
                            key="base_url",
                            name="Base URL (compat OpenAI)",
                            type="text",
                            required=True,
                            in_extra=False,
                        ),
                        ProviderFieldSpec(
                            key="api_key",
                            name="API key",
                            type="password",
                            required=False,
                            in_extra=False,
                        ),
                    ],
                )
            )
        elif k == "openai":
            rows.append(entry(k, fields=[common_api_key, common_base]))
        elif k == "gemini":
            rows.append(entry(k, fields=[common_api_key, common_base]))
        elif k == "xai":
            rows.append(entry(k, fields=[common_api_key, common_base]))
        elif k == "bedrock":
            rows.append(entry(k, fields=[common_api_key, common_base]))
        elif k == PROVIDER_LITELLM_PROXY:
            rows.append(
                entry(
                    k,
                    fields=[
                        ProviderFieldSpec(
                            key="base_url",
                            name="Base URL del proxy",
                            type="text",
                            required=True,
                            in_extra=False,
                        ),
                        common_api_key,
                        ProviderFieldSpec(
                            key="real_provider",
                            name="Proveedor real (metadata, extra)",
                            type="text",
                            required=False,
                            in_extra=True,
                        ),
                    ],
                    note="Manual: define extra.real_provider. Sincronización LiteLLM: "
                    "se omite si extra.litellm_instance_id está presente.",
                )
            )
    return rows
