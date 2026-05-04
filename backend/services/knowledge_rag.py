"""Consulta semántica y chat con contexto (RAG)."""

from __future__ import annotations

from typing import Any

import logfire
from fastapi import HTTPException
from sqlalchemy.orm import Session

from backend.core.sofia_metrics import observe_agent_kill_switch_block
from backend.domain.llm_providers import UnknownLlmProviderError, normalize_llm_provider
from backend.domain.llm_providers.openai_compat_base import (
    default_openai_compat_base_url_for_provider,
    normalize_openai_compat_base_url,
)
from backend.models.agent import Agent
from backend.models.knowledge import Knowledge
from backend.schemas.knowledge import (
    KnowledgeChatMessage,
    KnowledgeChatUsage,
    KnowledgeContextRejection,
    KnowledgeQueryHit,
)
from backend.services.agents_crud import get_agent
from backend.services.app_settings_service import get_app_settings
from backend.services.chat_guardrails import clamp_max_output_tokens
from backend.services.context_validation import validate_knowledge_retrieval_hits
from backend.services.knowledge_embeddings import embed_texts_for_llm
from backend.services.knowledge_vector_store import (
    build_vector_store_for_knowledge,
    knowledge_collection_name,
)
from backend.services.langgraph_chat import run_chat_completion
from backend.services.llm_crud import get_llm
from backend.services.token_budget import (
    approx_prompt_tokens_from_messages,
    bucket_day_utc,
    enforce_budget_precheck,
    estimate_projection_upper_bound,
    get_totals_map,
    record_usage,
)


def _hits_from_vector_store(raw, *, knowledge_id: int) -> list[KnowledgeQueryHit]:
    out: list[KnowledgeQueryHit] = []
    for h in raw:
        out.append(
            KnowledgeQueryHit(
                chunk_id=str(h.id),
                score=float(h.score),
                text=h.document,
                metadata=dict(h.metadata or {}),
                knowledge_id=knowledge_id,
            )
        )
    return out


async def search_knowledge(
    db: Session,
    *,
    knowledge_id: int,
    question: str,
    top_k: int = 5,
) -> tuple[list[KnowledgeQueryHit], list[KnowledgeContextRejection]]:
    k = db.get(Knowledge, knowledge_id)
    if not k:
        raise ValueError("Knowledge not found")
    embeddings = await embed_texts_for_llm(db, k.embedding_llm_id, [question])
    if not embeddings:
        return [], []
    store = build_vector_store_for_knowledge(db, k)
    col = knowledge_collection_name(k.id)
    raw = store.query(
        col,
        query_embedding=embeddings[0],
        top_k=top_k,
        where=None,
    )
    hits = _hits_from_vector_store(raw, knowledge_id=k.id)
    out = validate_knowledge_retrieval_hits(db, hits, {k.id: k})
    return out.accepted, out.rejections


def _embedding_llm_ids_consistent(rows: list[Knowledge]) -> bool:
    if not rows:
        return True
    first = rows[0].embedding_llm_id
    return all(r.embedding_llm_id == first for r in rows)


def _merge_agent_prompt_with_system(*, agent: Agent | None, system_text: str) -> str:
    p = (agent.agent_prompt or "").strip() if agent else ""
    s = (system_text or "").strip()
    if not p:
        return s
    if not s:
        return p
    return f"{p}\n\n{s}"


async def knowledge_chat_completion(
    db: Session,
    *,
    chat_llm_id: int,
    knowledge_ids: list[int],
    messages: list[KnowledgeChatMessage],
    top_k: int = 5,
    agent_id: int | None = None,
    budget_user_id: int | None = None,
) -> tuple[
    str,
    list[KnowledgeQueryHit],
    list[KnowledgeContextRejection],
    KnowledgeChatUsage | None,
]:
    if not messages:
        raise ValueError("messages required")
    chat_llm = get_llm(db, chat_llm_id)
    if not chat_llm:
        raise ValueError("Chat LLM not found")
    if not chat_llm.enabled:
        raise ValueError("Chat LLM is disabled")
    agent: Agent | None = None
    if agent_id is not None:
        row = get_agent(db, agent_id)
        if not row:
            raise ValueError("Agent not found")
        if not row.enabled:
            observe_agent_kill_switch_block("knowledge_chat")
            raise HTTPException(status_code=403, detail="Agent disabled")
        if row.agent_type == "external_agent":
            raise ValueError("external_agent is not supported in knowledge chat")
        agent = row
    api_key = (chat_llm.api_key or "").strip()
    if not api_key:
        raise ValueError("Chat LLM has no API key")
    try:
        provider = normalize_llm_provider(chat_llm.provider or "")
    except UnknownLlmProviderError as e:
        raise ValueError(str(e)) from e
    b_raw = (
        chat_llm.base_url or ""
    ).strip() or default_openai_compat_base_url_for_provider(
        provider_canonical=provider,
    )
    base = normalize_openai_compat_base_url(provider_canonical=provider, base_url=b_raw)

    question = ""
    for m in reversed(messages):
        if m.role == "user":
            question = m.content.strip()
            break
    if not question:
        raise ValueError("No user message found")

    all_hits: list[KnowledgeQueryHit] = []
    context_rejections: list[KnowledgeContextRejection] = []
    if knowledge_ids:
        krows = [db.get(Knowledge, kid) for kid in knowledge_ids]
        krows = [r for r in krows if r is not None]
        if len(krows) != len(set(knowledge_ids)):
            raise ValueError("One or more knowledge bases not found")
        if not _embedding_llm_ids_consistent(krows):
            raise ValueError(
                "All selected knowledge bases must use the same embedding LLM for this chat."
            )
        for k in krows:
            hits, rej = await search_knowledge(
                db, knowledge_id=k.id, question=question, top_k=top_k
            )
            all_hits.extend(hits)
            context_rejections.extend(rej)
        all_hits.sort(key=lambda z: (-float(z.score or 0.0), str(z.chunk_id)))
        limit_h = max(1, len(knowledge_ids)) * max(1, int(top_k))
        all_hits = all_hits[:limit_h]

    if not knowledge_ids:
        # Chat sin RAG: opcionalmente system por defecto; agent_prompt se fusiona con el system.
        parts: list[dict[str, Any]] = [
            {"role": m.role, "content": m.content} for m in messages
        ]
        if not any(m.role == "system" for m in messages):
            parts.insert(
                0,
                {
                    "role": "system",
                    "content": "You are a helpful assistant. Answer the user directly.",
                },
            )
        if agent and (agent.agent_prompt or "").strip():
            ap = (agent.agent_prompt or "").strip()
            if parts and parts[0]["role"] == "system":
                parts[0]["content"] = f"{ap}\n\n{parts[0]['content']}".strip()
            else:
                parts.insert(0, {"role": "system", "content": ap})
        openai_messages = parts
    else:
        context_blocks: list[str] = []
        for i, h in enumerate(all_hits):
            src = h.metadata.get("document_id", "")
            context_blocks.append(f"[{i + 1}] (doc {src}) {h.text or ''}")

        context_str = (
            "\n\n".join(context_blocks) if context_blocks else "(no context retrieved)"
        )

        system_rag = (
            "You are a helpful assistant. Use ONLY the following context snippets when they are relevant. "
            "If the answer is not in the context, say you do not have that information in the provided knowledge. "
            "Cite snippet numbers like [1] when appropriate.\n\nContext:\n"
            + context_str
        )
        system_rag = _merge_agent_prompt_with_system(
            agent=agent, system_text=system_rag
        )

        openai_messages = [{"role": "system", "content": system_rag}]
        for m in messages:
            openai_messages.append({"role": m.role, "content": m.content})

    if knowledge_ids:
        dids: list[int] = []
        for h in all_hits:
            raw = (dict(h.metadata or {})).get("document_id")
            if raw is None:
                continue
            try:
                dids.append(int(raw))
            except (TypeError, ValueError):
                pass
        logfire.info(
            "rag_context_dependency_map",
            knowledge_ids=sorted(set(int(k) for k in knowledge_ids)),
            document_ids=sorted(set(dids)),
            chunk_ids=[str(x.chunk_id) for x in all_hits][:200],
            n_chunks_accepted=len(all_hits),
            n_chunks_rejected=len(context_rejections),
        )

    capped_out = clamp_max_output_tokens(
        llm_max_output=chat_llm.max_output_tokens,
        requested=chat_llm.max_output_tokens,
    )
    settings_row = get_app_settings(db)
    day = bucket_day_utc()
    totals_map = get_totals_map(
        db,
        day=day,
        user_id=budget_user_id,
        agent_id=agent.id if agent else None,
        llm_id=chat_llm.id,
    )
    proj = estimate_projection_upper_bound(
        prompt_est=approx_prompt_tokens_from_messages(openai_messages),
        completion_max=capped_out,
    )
    enforce_budget_precheck(
        db,
        settings=settings_row,
        totals=totals_map,
        projected_additional=proj,
        user_id=budget_user_id,
        agent_id=agent.id if agent else None,
        llm_id=chat_llm.id,
    )
    result = await run_chat_completion(
        messages=openai_messages,
        api_key=api_key,
        base_url=base,
        model_name=(chat_llm.model_name or "").strip(),
        temperature=chat_llm.temperature if chat_llm.temperature is not None else 0.3,
        max_tokens=capped_out,
        create_extras={},
        langfuse=None,
        langsmith=None,
    )
    ud = result.get("usage") if isinstance(result, dict) else None
    ud = ud if isinstance(ud, dict) else {}
    pt = int(ud.get("prompt_tokens") or 0)
    ct = int(ud.get("completion_tokens") or 0)
    tt_raw = ud.get("total_tokens")
    total_opt = int(tt_raw) if tt_raw is not None else None
    usage_out: KnowledgeChatUsage | None = None
    if ud:
        if total_opt is None and (pt or ct):
            total_opt = pt + ct
        usage_out = KnowledgeChatUsage(
            prompt_tokens=pt,
            completion_tokens=ct,
            total_tokens=total_opt,
        )
    record_usage(
        db,
        prompt_tokens=pt,
        completion_tokens=ct,
        user_id=budget_user_id,
        agent_id=agent.id if agent else None,
        llm_id=chat_llm.id,
    )
    choices = result.get("choices") or []
    if not choices:
        raise ValueError("Empty completion response")
    msg = (choices[0].get("message") or {}).get("content") or ""
    return str(msg).strip(), all_hits, context_rejections, usage_out
