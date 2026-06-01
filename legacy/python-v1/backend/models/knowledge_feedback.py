"""Feedback ligero tras interacciones con knowledge/chat (ARS test 25)."""

from __future__ import annotations

from typing import Any

from sqlalchemy import JSON, Boolean, DateTime, Integer, Text, func
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class KnowledgeChatFeedback(Base):
    """Thumbs u nota opcional asociados a uso de conocimiento (Outcome mínimo)."""

    __tablename__ = "knowledge_chat_feedback"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    created_at: Mapped[object] = mapped_column(DateTime, server_default=func.now())
    thumbs_up: Mapped[bool] = mapped_column(Boolean, nullable=False)
    note: Mapped[str | None] = mapped_column(Text, nullable=True)
    agent_id: Mapped[int | None] = mapped_column(Integer, nullable=True)
    knowledge_ids: Mapped[list[Any]] = mapped_column(JSON, nullable=False)
