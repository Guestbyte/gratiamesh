"""Embeddings OpenAI-compatibles usando el registro LLM de embeddings."""

from __future__ import annotations

import os

import logfire
from openai import APIError, AsyncOpenAI
from sqlalchemy.orm import Session

from backend.core.concurrency import acquire_upstream_slot_worker
from backend.domain.llm_providers.constants import PROVIDER_GEMINI
from backend.domain.llm_providers.openai_compat_base import (
    DEFAULT_GEMINI_OPENAI_BASE,
    default_openai_compat_base_url_for_provider,
    normalize_openai_compat_base_url,
)
from backend.services.llm_crud import get_llm


def _resolve_embedding_openai_base_url(*, provider: str, base_url: str | None) -> str:
    """
    URL base para AsyncOpenAI.embeddings: misma política que /raw salvo default por proveedor.

    Si `base_url` está vacío y el proveedor es Gemini, usa el endpoint OpenAI-compatible
    oficial (paridad práctica con SofIA completo vía LiteLLM / sin obligar a rellenar URL).
    """
    raw = (base_url or "").strip()
    if not raw:
        if (provider or "").strip().lower() == PROVIDER_GEMINI:
            raw = DEFAULT_GEMINI_OPENAI_BASE
        else:
            raw = default_openai_compat_base_url_for_provider(
                provider_canonical=provider
            )
    return normalize_openai_compat_base_url(provider_canonical=provider, base_url=raw)


def _embedding_auth_hint(*, api_key: str, base_url: str) -> str:
    """
    Mensaje seguro (sin exponer la clave) cuando el proveedor responde 401.
    """
    key = (api_key or "").strip()
    b = (base_url or "").lower()
    looks_google = key.startswith("AIza")
    looks_openai_default = "api.openai.com" in b
    if looks_google and looks_openai_default:
        return (
            "Embeddings rejected the API key (401). The key looks like a Google API key (AIza…), "
            "but the base URL is OpenAI. Use an OpenAI secret key (sk-…) with https://api.openai.com/v1, "
            "or set base URL + model to an OpenAI-compatible embeddings endpoint that matches your key."
        )
    return (
        "Embeddings rejected the API key (401). Check the embedding LLM in Settings → LLMs: the key must "
        "match the provider and base URL (OpenAI sk-… for api.openai.com, or your proxy/vendor URL)."
    )


def _skip_embedding_validation() -> bool:
    v = (os.getenv("SOFIA_KNOWLEDGE_SKIP_EMBEDDING_VALIDATION") or "").strip().lower()
    return v in ("1", "true", "yes")


_EMBEDDING_PROBE_TEXT = "sofia"


async def test_connection_openai_compat_embeddings(
    *,
    provider: str,
    base_url: str | None,
    api_key: str,
    model_name: str,
) -> None:
    """
    Prueba mínima POST /embeddings (misma ruta de transporte que Knowledge) para
    "Test connection" de modelos solo-embed, p. ej. ``gemini-embedding-001`` (no soportan chat).
    """
    base = _resolve_embedding_openai_base_url(provider=provider, base_url=base_url)
    async with acquire_upstream_slot_worker():
        client = AsyncOpenAI(api_key=api_key, base_url=base)
        try:
            await client.embeddings.create(
                model=model_name, input=[_EMBEDDING_PROBE_TEXT]
            )
        except APIError as e:
            code = getattr(e, "status_code", None)
            if code == 401:
                logfire.warning(
                    "embeddings API authentication failed (test connection)",
                    status=401,
                    base_url=base,
                )
                raise ValueError(
                    _embedding_auth_hint(api_key=api_key, base_url=base)
                ) from e
            logfire.warning("embeddings API error (test connection)", error=str(e))
            raise


async def validate_embedding_llm_for_knowledge(db: Session, llm_id: int) -> None:
    """
    Una llamada de prueba al endpoint de embeddings: valida clave, URL y que el modelo devuelve vectores.
    Usar antes de crear knowledge, subir documentos, reindexar o cambiar embedding_llm_id.

    Desactivar solo en entornos de prueba automatizados: SOFIA_KNOWLEDGE_SKIP_EMBEDDING_VALIDATION=1
    """
    if _skip_embedding_validation():
        return
    try:
        vecs = await embed_texts_for_llm(db, llm_id, [_EMBEDDING_PROBE_TEXT])
    except ValueError:
        raise
    except APIError as e:
        code = getattr(e, "status_code", None)
        msg = str(e)
        if len(msg) > 480:
            msg = msg[:480] + "…"
        raise ValueError(f"Embeddings provider error ({code}): {msg}") from e
    if not vecs or len(vecs) != 1:
        raise ValueError(
            "Embedding provider returned an unexpected response (missing vectors)"
        )
    row = vecs[0]
    if not row or not isinstance(row[0], (int, float)):
        raise ValueError("Embedding provider returned invalid vector components")


async def embed_texts_for_llm(
    db: Session, llm_id: int, texts: list[str]
) -> list[list[float]]:
    """
    Llama POST .../embeddings con el modelo configurado en `llms`.
    """
    if not texts:
        return []
    llm = get_llm(db, llm_id)
    if not llm:
        raise ValueError("Embedding LLM not found")
    if not llm.enabled:
        raise ValueError("Embedding LLM is disabled")
    api_key = (llm.api_key or "").strip()
    if not api_key:
        raise ValueError("Embedding LLM has no API key")
    base = _resolve_embedding_openai_base_url(
        provider=llm.provider, base_url=llm.base_url
    )
    model = (llm.model_name or "").strip()
    if not model:
        raise ValueError("Embedding LLM has empty model_name")

    async with acquire_upstream_slot_worker():
        client = AsyncOpenAI(api_key=api_key, base_url=base)
        try:
            resp = await client.embeddings.create(model=model, input=texts)
        except APIError as e:
            code = getattr(e, "status_code", None)
            if code == 401:
                logfire.warning(
                    "embeddings API authentication failed",
                    status=401,
                    base_url=base,
                )
                raise ValueError(
                    _embedding_auth_hint(api_key=api_key, base_url=base)
                ) from e
            logfire.warning("embeddings API error", error=str(e))
            raise
    out: list[list[float]] = []
    data = getattr(resp, "data", None) or []
    # Orden estable por índice
    sorted_items = sorted(data, key=lambda x: getattr(x, "index", 0) or 0)
    for item in sorted_items:
        vec = getattr(item, "embedding", None)
        if vec is None:
            raise ValueError("Missing embedding in provider response")
        out.append(list(vec))
    if len(out) != len(texts):
        raise ValueError("Embedding count mismatch")
    return out
