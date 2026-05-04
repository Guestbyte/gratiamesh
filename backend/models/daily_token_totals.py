"""
Agregados diarios de tokens (UTC) por ámbito: global, usuario, agente, LLM.

ARS test 19: presupuestos duros y telemetría de consumo.
"""

from __future__ import annotations

from datetime import datetime

from sqlalchemy import (
    BigInteger,
    Date,
    DateTime,
    Integer,
    String,
    UniqueConstraint,
    func,
)
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class DailyTokenTotals(Base):
    """
    Una fila por (día UTC, ámbito, id de referencia).
    `scope` ∈ {global,user,agent,llm}. Para global usar scope_id = 0.
    """

    __tablename__ = "daily_token_totals"
    __table_args__ = (
        UniqueConstraint(
            "bucket_day", "scope", "scope_id", name="uq_daily_token_scope"
        ),
    )

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    bucket_day: Mapped[object] = mapped_column(Date, nullable=False)
    scope: Mapped[str] = mapped_column(String(16), nullable=False)
    scope_id: Mapped[int] = mapped_column(
        Integer, nullable=False, default=0, server_default="0"
    )
    prompt_tokens: Mapped[int] = mapped_column(
        BigInteger, nullable=False, default=0, server_default="0"
    )
    completion_tokens: Mapped[int] = mapped_column(
        BigInteger, nullable=False, default=0, server_default="0"
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime,
        nullable=False,
        server_default=func.now(),
        onupdate=func.now(),
    )
