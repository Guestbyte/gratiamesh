"""
Prueba de conectividad contra el proveedor (OpenAI-compatible) sin guardar cambios.
"""

from __future__ import annotations

import logfire
from openai import APIError
from sqlalchemy.orm import Session

from backend.domain.llm_providers import (
    validate_llm_provider_configuration,
)
from backend.domain.llm_providers.openai_compat_base import (
    default_openai_compat_base_url_for_provider,
    normalize_openai_compat_base_url,
)
from backend.schemas.llm import LLMTestConnectionRequest, LLMTestConnectionResponse
from backend.services.knowledge_embeddings import (
    test_connection_openai_compat_embeddings,
)
from backend.services.langgraph_chat import run_chat_completion
from backend.services.llm_crud import get_llm
from backend.services.llm_usage import llm_uses_embedding_endpoint_for_test


def _merge_extra(stored_extra: object, body_extra: dict | None) -> dict | None:
    out: dict = {}
    if isinstance(stored_extra, dict):
        out.update(stored_extra)
    if isinstance(body_extra, dict):
        out.update(body_extra)
    return out or None


async def test_llm_connection(
    db: Session,
    body: LLMTestConnectionRequest,
) -> LLMTestConnectionResponse:
    stored = None
    if body.llm_id is not None:
        stored = get_llm(db, body.llm_id)
        if not stored:
            return LLMTestConnectionResponse(success=False, error="LLM no encontrado")

    provider = body.provider
    if not provider and stored is not None:
        provider = stored.provider

    model_name = (body.model_name or "").strip()
    if not model_name and stored is not None:
        model_name = (stored.model_name or "").strip()
    if not model_name:
        return LLMTestConnectionResponse(
            success=False,
            error="model_name es obligatorio",
        )

    if not provider:
        return LLMTestConnectionResponse(success=False, error="provider es obligatorio")

    api_key = (body.api_key or "").strip()
    if not api_key and stored is not None:
        api_key = (stored.api_key or "").strip()

    if not api_key:
        return LLMTestConnectionResponse(
            success=False,
            error="Indica una API key o prueba desde la edición de un LLM existente "
            "(se usará la clave guardada).",
        )

    base_raw = (body.base_url or "").strip()
    if not base_raw and stored is not None:
        base_raw = (stored.base_url or "").strip()
    base_for_policy = base_raw or None

    extra_eff = _merge_extra(
        stored.extra if stored else None,
        body.extra,
    )

    try:
        validate_llm_provider_configuration(
            provider_canonical=provider,
            base_url=base_for_policy,
            api_key=api_key,
            extra=extra_eff,
        )
    except ValueError as e:
        return LLMTestConnectionResponse(success=False, error=str(e))

    base_for_call = base_raw or default_openai_compat_base_url_for_provider(
        provider_canonical=provider,
    )
    base_for_call = normalize_openai_compat_base_url(
        provider_canonical=provider,
        base_url=base_for_call,
    )
    temperature = body.temperature
    if temperature is None:
        temperature = 1.0

    use_embeddings = llm_uses_embedding_endpoint_for_test(
        model_name=model_name, extra=extra_eff
    )

    try:
        if use_embeddings:
            await test_connection_openai_compat_embeddings(
                provider=provider,
                base_url=base_for_policy,
                api_key=api_key,
                model_name=model_name,
            )
        else:
            await run_chat_completion(
                messages=[{"role": "user", "content": "ping"}],
                api_key=api_key,
                base_url=base_for_call,
                model_name=model_name,
                temperature=temperature,
                max_tokens=5,
            )
        return LLMTestConnectionResponse(success=True)
    except APIError as e:
        logfire.warning(
            "LLM test connection: upstream API error",
            error_type=type(e).__name__,
        )
        msg = getattr(e, "message", None) or str(e)
        return LLMTestConnectionResponse(success=False, error=msg)
    except ValueError as e:
        return LLMTestConnectionResponse(success=False, error=str(e))
    except Exception as e:
        logfire.exception("LLM test connection failed")
        return LLMTestConnectionResponse(success=False, error=str(e))
