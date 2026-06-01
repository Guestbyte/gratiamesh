"""
Modelo Subscription: suscripciones con cron, URL y autorización.

Tabla subscriptions: name, url, cron, user_ids (JSON), roles (JSON), last_execution.
"""

from datetime import datetime

from sqlalchemy import JSON, Boolean, DateTime, Integer, String, Text, func
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class Subscription(Base):
    """Tabla subscriptions."""

    __tablename__ = "subscriptions"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(255), nullable=False, unique=True)
    url: Mapped[str] = mapped_column(Text, nullable=False)
    cron: Mapped[str] = mapped_column(String(255), nullable=False)
    user_ids: Mapped[list[str]] = mapped_column(JSON, nullable=False)  # ["id1", "id2"]
    roles: Mapped[list[str]] = mapped_column(JSON, nullable=False)  # ["role1", "role2"]
    enabled: Mapped[bool] = mapped_column(Boolean, nullable=False, server_default="1")
    last_execution: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )
