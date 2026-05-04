"""
Rutas `/raw` alineadas con el proxy SofIA: Chat Completions (OpenAI, MVP sin stream).
"""

from __future__ import annotations

import asyncio

import logfire
from fastapi import APIRouter, Depends, HTTPException
from openai import APIError
from sqlalchemy.orm import Session
from starlette.requests import Request
from starlette.responses import StreamingResponse

from backend.core.database import get_db, get_session_local
from backend.deps.raw_auth import require_raw_auth
from backend.services.app_settings_service import get_app_settings
from backend.services.chat_guardrails import (
    clamp_max_output_tokens,
    upstream_timeout_seconds,
)
from backend.services.langfuse_tracing import langfuse_config_from_app_row
from backend.services.langsmith_tracing import langsmith_config_from_app_row
from backend.schemas.openai_chat import (
    ChatCompletionRequest,
    chat_messages_to_openai_dicts,
    openai_create_extras_from_request,
)
from backend.services.langgraph_chat import run_chat_completion, stream_chat_completion
from backend.schemas.openai_models_list import OpenAIModelListResponse
from backend.domain.llm_providers import UnknownLlmProviderError, normalize_llm_provider
from backend.domain.llm_providers.openai_compat_base import (
    default_openai_compat_base_url_for_provider,
    normalize_openai_compat_base_url,
)
from backend.services.openai_models_list import build_openai_models_list_response
from backend.middlewares.rate_limit import (
    CHAT_SURFACE_RATE_LIMIT,
    chat_surface_key_raw,
    limiter,
)
from backend.services.token_budget import (
    approx_prompt_tokens_from_messages,
    bucket_day_utc,
    enforce_budget_precheck,
    estimate_projection_upper_bound,
    get_totals_map,
    record_usage,
)
from backend.services.raw_chat_agent import (
    effective_temperature,
    merge_agent_system_prompt,
    resolve_llm_and_agent_for_chat,
)

router = APIRouter(prefix="/raw", tags=["raw"])


@router.get("", summary="Metadatos API raw")
async def raw_root():
    """GET /raw — metadatos (público)."""
    return {
        "service": "sofia",
        "raw": True,
        "chat_completions": "/raw/v1/chat/completions",
        "models": "/raw/v1/models",
        "endpoints": {
            "chat": "/raw/v1/chat/completions",
            "models": "/raw/v1/models",
        },
    }


@router.get("/health", summary="Health raw")
async def raw_health():
    """GET /raw/health — liveness (público)."""
    return {"status": "ok"}


@router.get(
    "/v1/models",
    summary="List models (OpenAI-style)",
    response_model=OpenAIModelListResponse,
    response_model_exclude_none=False,
)
async def raw_list_models_v1(
    db: Session = Depends(get_db),
    _: None = Depends(require_raw_auth),
):
    """
    GET /raw/v1/models — modelos habilitados (mismo contrato que `GET /v1/models` del proxy SofIA).

    Cada ítem usa `id` = `llms.name` (el mismo valor que `model` en chat completions).
    """
    return build_openai_models_list_response(db)


@router.get(
    "/models",
    summary="List models (sin prefijo v1, paridad proxy)",
    response_model=OpenAIModelListResponse,
    response_model_exclude_none=False,
)
async def raw_list_models_no_v1(
    db: Session = Depends(get_db),
    _: None = Depends(require_raw_auth),
):
    """GET /raw/models — alias de `/raw/v1/models` (el proxy expone ambas rutas)."""
    return build_openai_models_list_response(db)


async def _raw_chat_completions_impl(
    request: Request,
    body: ChatCompletionRequest,
    db: Session,
):
    """Lógica compartida de chat completions. Retorna dict o StreamingResponse."""
    raw_uid = getattr(getattr(request, "state", None), "raw_user_id", None)

    llm, agent = resolve_llm_and_agent_for_chat(db, body)
    try:
        provider = normalize_llm_provider(llm.provider or "")
    except UnknownLlmProviderError:
        raise HTTPException(
            status_code=400,
            detail=(
                f"Unsupported provider {llm.provider!r}; must be one of the SofIA Light "
                "catalog (see GET /api/v1/llm/providers)."
            ),
        ) from None
    if not (llm.api_key or "").strip():
        raise HTTPException(
            status_code=400,
            detail="LLM has no api_key configured",
        )

    base_url = (
        llm.base_url or ""
    ).strip() or default_openai_compat_base_url_for_provider(
        provider_canonical=provider,
    )
    base_url = normalize_openai_compat_base_url(
        provider_canonical=provider,
        base_url=base_url,
    )
    merged = merge_agent_system_prompt(body, agent)
    messages = chat_messages_to_openai_dicts(merged)
    create_extras = openai_create_extras_from_request(body)

    temperature = effective_temperature(body, agent, llm)

    max_tokens = clamp_max_output_tokens(
        llm_max_output=llm.max_output_tokens, requested=body.max_tokens
    )

    settings_row = get_app_settings(db)
    day = bucket_day_utc()
    totals_map = get_totals_map(
        db,
        day=day,
        user_id=raw_uid,
        agent_id=agent.id if agent else None,
        llm_id=llm.id,
    )
    proj = estimate_projection_upper_bound(
        prompt_est=approx_prompt_tokens_from_messages(messages),
        completion_max=max_tokens,
    )
    enforce_budget_precheck(
        db,
        settings=settings_row,
        totals=totals_map,
        projected_additional=proj,
        user_id=raw_uid,
        agent_id=agent.id if agent else None,
        llm_id=llm.id,
    )

    langfuse_cfg = langfuse_config_from_app_row(settings_row)
    langsmith_cfg = langsmith_config_from_app_row(settings_row)

    async def _record_stream_usage(ud: dict) -> None:
        pt = int(ud.get("prompt_tokens") or 0)
        ct = int(ud.get("completion_tokens") or 0)
        sess = get_session_local()()
        try:
            record_usage(
                sess,
                prompt_tokens=pt,
                completion_tokens=ct,
                user_id=int(raw_uid) if raw_uid is not None else None,
                agent_id=agent.id if agent else None,
                llm_id=llm.id,
            )
            sess.commit()
        finally:
            sess.close()

    tout = upstream_timeout_seconds()
    try:
        if body.stream:
            return StreamingResponse(
                stream_chat_completion(
                    messages=messages,
                    api_key=llm.api_key,
                    base_url=base_url,
                    model_name=llm.model_name,
                    temperature=temperature,
                    max_tokens=max_tokens,
                    create_extras=create_extras,
                    langfuse=langfuse_cfg,
                    langsmith=langsmith_cfg,
                    on_usage_recorded=_record_stream_usage,
                ),
                media_type="text/event-stream",
                headers={
                    "Cache-Control": "no-cache",
                    "Connection": "keep-alive",
                    "X-Accel-Buffering": "no",
                },
            )
        out = await asyncio.wait_for(
            run_chat_completion(
                messages=messages,
                api_key=llm.api_key,
                base_url=base_url,
                model_name=llm.model_name,
                temperature=temperature,
                max_tokens=max_tokens,
                create_extras=create_extras,
                langfuse=langfuse_cfg,
                langsmith=langsmith_cfg,
            ),
            timeout=tout,
        )
        ud = out.get("usage") if isinstance(out, dict) else None
        ud = ud if isinstance(ud, dict) else {}
        record_usage(
            db,
            prompt_tokens=int(ud.get("prompt_tokens") or 0),
            completion_tokens=int(ud.get("completion_tokens") or 0),
            user_id=int(raw_uid) if raw_uid is not None else None,
            agent_id=agent.id if agent else None,
            llm_id=llm.id,
        )
        db.commit()
        return out
    except asyncio.TimeoutError as e:
        logfire.warning("upstream chat timeout guardrail", timeout_sec=tout)
        raise HTTPException(
            status_code=504,
            detail="Upstream chat timed out (platform guardrail)",
        ) from e
    except APIError as e:
        logfire.error("OpenAI API error", error_type=type(e).__name__)
        raise HTTPException(
            status_code=502,
            detail="Upstream provider error",
        ) from e


@router.post("/v1/chat/completions")
@limiter.limit(CHAT_SURFACE_RATE_LIMIT, key_func=chat_surface_key_raw)
async def raw_chat_completions_v1(
    request: Request,
    body: ChatCompletionRequest,
    db: Session = Depends(get_db),
    _: None = Depends(require_raw_auth),
):
    """
    POST /raw/v1/chat/completions — resuelve `model` (`llms.name` / `agent:{indicator}`)
    y opcionalmente `agent` (indicator); aplica `agent_prompt` como system.
    """
    return await _raw_chat_completions_impl(request, body, db)


@router.post("/chat/completions")
@limiter.limit(CHAT_SURFACE_RATE_LIMIT, key_func=chat_surface_key_raw)
async def raw_chat_completions_legacy(
    request: Request,
    body: ChatCompletionRequest,
    db: Session = Depends(get_db),
    _: None = Depends(require_raw_auth),
):
    """
    POST /raw/chat/completions — alias de /raw/v1/chat/completions (Roocode, etc.).
    """
    return await _raw_chat_completions_impl(request, body, db)
