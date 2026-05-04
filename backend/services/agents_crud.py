"""CRUD de agentes (SQLite / motor app)."""

from __future__ import annotations

import logfire
from sqlalchemy.orm import Session, joinedload

from backend.models.agent import Agent
from backend.models.llm import LLM
from backend.schemas.agent import AgentCreate, AgentUpdate
from backend.services.knowledge_crud import get_knowledge_row


def _finalize_knowledge_ids(db: Session, kids: list[int] | None) -> list[int]:
    if not kids:
        return []
    uniq: list[int] = []
    for x in kids:
        i = int(x)
        if i not in uniq:
            uniq.append(i)
    for i in uniq:
        if not get_knowledge_row(db, i):
            raise ValueError(f"knowledge_ids: id {i} not found")
    return uniq


def _public_avatar_path(agent_id: int) -> str:
    return f"/api/v1/agents/{agent_id}/avatar"


def agent_to_response(row: Agent, db: Session | None = None) -> dict:
    llm_name = None
    if row.llm_id is not None and row.llm:
        llm_name = row.llm.name
    elif row.llm_id is not None and db is not None:
        o = db.query(LLM).filter(LLM.id == row.llm_id).first()
        llm_name = o.name if o else None
    tool_ids = row.tool_ids if isinstance(row.tool_ids, list) else []
    roles = row.roles if isinstance(row.roles, list) else ["admin"]
    avatar_url = (
        _public_avatar_path(row.id) if (row.avatar_mime and row.avatar_blob) else None
    )
    ki_raw = getattr(row, "knowledge_ids", None)
    knowledge_ids: list[int] = []
    if isinstance(ki_raw, list):
        for x in ki_raw:
            try:
                knowledge_ids.append(int(x))
            except (TypeError, ValueError):
                continue
    return {
        "id": row.id,
        "indicator": row.indicator,
        "description": row.description or "",
        "agent_type": row.agent_type,
        "llm_id": row.llm_id,
        "llm_name": llm_name,
        "agent_prompt": row.agent_prompt,
        "tool_ids": tool_ids,
        "knowledge_ids": knowledge_ids,
        "roles": roles,
        "temperature": row.temperature,
        "enabled": row.enabled,
        "extra": row.extra,
        "avatar_url": avatar_url,
        "created_at": row.created_at,
        "updated_at": row.updated_at,
    }


@logfire.instrument("list_agents")
def list_agents(db: Session, skip: int = 0, limit: int = 200) -> list[Agent]:
    return (
        db.query(Agent)
        .options(joinedload(Agent.llm))
        .order_by(Agent.indicator.asc())
        .offset(skip)
        .limit(limit)
        .all()
    )


@logfire.instrument("get_agent")
def get_agent(db: Session, agent_id: int) -> Agent | None:
    return db.query(Agent).filter(Agent.id == agent_id).first()


@logfire.instrument("get_agent_by_indicator")
def get_agent_by_indicator(db: Session, indicator: str) -> Agent | None:
    s = (indicator or "").strip()
    if not s:
        return None
    return db.query(Agent).filter(Agent.indicator == s).first()


def count_agents_using_llm(db: Session, llm_id: int) -> int:
    return db.query(Agent).filter(Agent.llm_id == llm_id).count()


@logfire.instrument("list_agents_for_llm")
def list_agents_for_llm(db: Session, llm_id: int) -> list[Agent]:
    """Agentes con `llm_id` apuntando a este modelo (orden por indicador)."""
    return (
        db.query(Agent)
        .filter(Agent.llm_id == llm_id)
        .order_by(Agent.indicator.asc())
        .all()
    )


@logfire.instrument("list_enabled_agents_for_chat_models")
def list_enabled_agents_for_chat_models(db: Session) -> list[Agent]:
    """Agentes habilitados para exponer como `agent:{indicator}` en listados tipo OpenAI."""
    return (
        db.query(Agent)
        .filter(Agent.enabled.is_(True))
        .order_by(Agent.indicator.asc())
        .all()
    )


@logfire.instrument("create_agent")
def create_agent(db: Session, data: AgentCreate) -> Agent:
    roles = data.roles if data.roles is not None else ["admin"]
    tool_ids = data.tool_ids if data.tool_ids is not None else []
    knowledge_ids = _finalize_knowledge_ids(db, data.knowledge_ids)
    row = Agent(
        indicator=data.indicator,
        description=data.description or "",
        agent_type=data.agent_type,
        llm_id=data.llm_id,
        agent_prompt=data.agent_prompt,
        tool_ids=tool_ids,
        knowledge_ids=knowledge_ids,
        roles=roles,
        temperature=data.temperature,
        enabled=data.enabled,
        extra=data.extra,
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return row


@logfire.instrument("update_agent")
def update_agent(db: Session, agent_id: int, data: AgentUpdate) -> Agent | None:
    row = get_agent(db, agent_id)
    if not row:
        return None
    patch = data.model_dump(exclude_unset=True)
    if patch.get("agent_type") == "external_agent":
        patch["llm_id"] = None
        patch["tool_ids"] = []
        patch["knowledge_ids"] = []
    if "knowledge_ids" in patch and patch["knowledge_ids"] is not None:
        patch["knowledge_ids"] = _finalize_knowledge_ids(db, patch["knowledge_ids"])
    for k, v in patch.items():
        setattr(row, k, v)
    if row.agent_type == "external_agent":
        row.knowledge_ids = []
        row.llm_id = None
        row.tool_ids = []
    db.commit()
    db.refresh(row)
    return row


@logfire.instrument("delete_agent")
def delete_agent(db: Session, agent_id: int) -> bool:
    row = get_agent(db, agent_id)
    if not row:
        return False
    db.delete(row)
    db.commit()
    return True


def save_agent_avatar(db: Session, agent_id: int, raw: bytes) -> Agent | None:
    from backend.services.branding import detect_image_mime

    row = get_agent(db, agent_id)
    if not row:
        return None
    mime = detect_image_mime(raw)
    row.avatar_mime = mime
    row.avatar_blob = raw
    db.commit()
    db.refresh(row)
    return row


def read_agent_avatar_bytes(db: Session, agent_id: int) -> tuple[bytes, str] | None:
    row = get_agent(db, agent_id)
    if not row or not row.avatar_blob or not row.avatar_mime:
        return None
    return row.avatar_blob, row.avatar_mime


def clear_agent_avatar(db: Session, agent_id: int) -> Agent | None:
    row = get_agent(db, agent_id)
    if not row:
        return None
    row.avatar_mime = None
    row.avatar_blob = None
    db.commit()
    db.refresh(row)
    return row
