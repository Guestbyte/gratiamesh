"""
Agentes (paridad conceptual con CopilotPath / admin copilots en SofIA completo).

`indicator` es el identificador estable (equivalente al id lógico del router/copilot).
"""

from __future__ import annotations

from datetime import datetime
from typing import TYPE_CHECKING

from sqlalchemy import (
    JSON,
    Boolean,
    DateTime,
    Float,
    ForeignKey,
    Integer,
    LargeBinary,
    String,
    Text,
    func,
)
from sqlalchemy.orm import Mapped, mapped_column, relationship

from backend.core.database_bases import Base

if TYPE_CHECKING:
    from backend.models.llm import LLM


class Agent(Base):
    __tablename__ = "agents"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    indicator: Mapped[str] = mapped_column(String(255), nullable=False, unique=True)
    description: Mapped[str] = mapped_column(
        Text, nullable=False, default="", server_default=""
    )
    # Tipos alineados con CopilotPath.type en SofIA Admin
    agent_type: Mapped[str] = mapped_column(
        String(32), nullable=False, default="agent", server_default="agent"
    )
    llm_id: Mapped[int | None] = mapped_column(
        Integer,
        ForeignKey("llms.id", ondelete="SET NULL"),
        nullable=True,
    )
    agent_prompt: Mapped[str | None] = mapped_column(Text, nullable=True)
    tool_ids: Mapped[list | None] = mapped_column(JSON, nullable=True)
    # Knowledge bases enlazadas (RAG vía `/knowledge/chat`); lista de IDs de `knowledges`.
    knowledge_ids: Mapped[list | None] = mapped_column(JSON, nullable=True)
    roles: Mapped[list] = mapped_column(JSON, nullable=False, default=lambda: ["admin"])
    temperature: Mapped[float | None] = mapped_column(Float, nullable=True)
    enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, default=True, server_default="1"
    )
    extra: Mapped[dict | None] = mapped_column(JSON, nullable=True)
    avatar_mime: Mapped[str | None] = mapped_column(String(64), nullable=True)
    avatar_blob: Mapped[bytes | None] = mapped_column(LargeBinary, nullable=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )

    llm: Mapped[LLM | None] = relationship(
        "LLM", back_populates="agents", foreign_keys=[llm_id]
    )
