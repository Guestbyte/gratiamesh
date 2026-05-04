"""
Resolución de LLM + agente para POST /raw/v1/chat/completions.

- `model` puede ser `llms.name` / `llms.model_name`, o `agent:{indicator}`.
- Campo opcional `agent` (indicator) — misma semántica que prefijo `agent:`.
"""

from __future__ import annotations

from fastapi import HTTPException
from sqlalchemy.orm import Session

from backend.core.sofia_metrics import observe_agent_kill_switch_block
from backend.models.agent import Agent
from backend.models.llm import LLM
from backend.schemas.openai_chat import ChatCompletionRequest, ChatMessage
from backend.services.agents_crud import get_agent_by_indicator
from backend.services.llm_crud import get_llm, get_llm_for_chat_model


def _agent_ref_from_request(body: ChatCompletionRequest) -> str | None:
    ref = (body.agent or "").strip() or None
    m = body.model.strip()
    if not ref and m.startswith("agent:"):
        ref = m[6:].strip() or None
    return ref


def resolve_llm_and_agent_for_chat(
    db: Session,
    body: ChatCompletionRequest,
) -> tuple[LLM, Agent | None]:
    """
    Devuelve el LLM efectivo y el agente (si aplica).
    """
    agent_ref = _agent_ref_from_request(body)
    model_str = body.model.strip()

    if not agent_ref:
        llm = get_llm_for_chat_model(db, model_str)
        if not llm:
            raise HTTPException(status_code=404, detail="Model not found")
        if not llm.enabled:
            raise HTTPException(status_code=403, detail="Model disabled")
        return llm, None

    agent = get_agent_by_indicator(db, agent_ref)
    if not agent:
        raise HTTPException(status_code=404, detail="Agent not found")
    if not agent.enabled:
        observe_agent_kill_switch_block("raw_chat")
        raise HTTPException(status_code=403, detail="Agent disabled")
    if agent.agent_type == "external_agent":
        raise HTTPException(
            status_code=501,
            detail="external_agent is not executed in SofIA Light (configure api_config in full SofIA)",
        )

    if agent.llm_id is not None:
        llm = get_llm(db, agent.llm_id)
        if not llm:
            raise HTTPException(status_code=400, detail="Agent references missing LLM")
    else:
        if model_str.startswith("agent:"):
            raise HTTPException(
                status_code=400,
                detail="Agent has no llm_id; set model to a configured LLM name",
            )
        llm = get_llm_for_chat_model(db, model_str)
        if not llm:
            raise HTTPException(status_code=404, detail="Model not found")

    if not llm.enabled:
        raise HTTPException(status_code=403, detail="Model disabled")
    return llm, agent


def merge_agent_system_prompt(
    body: ChatCompletionRequest,
    agent: Agent | None,
) -> list[ChatMessage]:
    """Antepone system con agent_prompt si hay agente."""
    msgs = list(body.messages)
    if agent and (agent.agent_prompt or "").strip():
        prompt = (agent.agent_prompt or "").strip()
        if msgs and msgs[0].role == "system":
            first = msgs[0]
            existing = (first.content or "").strip() if first.content else ""
            combined = f"{prompt}\n\n{existing}".strip() if existing else prompt
            rest = msgs[1:]
            return [ChatMessage(role="system", content=combined), *rest]
        return [ChatMessage(role="system", content=prompt), *msgs]
    return msgs


def effective_temperature(
    body: ChatCompletionRequest, agent: Agent | None, llm: LLM
) -> float:
    t = body.temperature
    if t is None and agent is not None and agent.temperature is not None:
        t = float(agent.temperature)
    if t is None and llm.temperature is not None:
        t = float(llm.temperature)
    if t is None:
        return 1.0
    return float(t)
