"""
Configuración singleton de auditoría (retención y bucle de purga).

Fila única `id = 1`.
"""

from __future__ import annotations

from datetime import datetime

from sqlalchemy import Boolean, DateTime, Integer, func
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class AuditSettings(Base):
    """Tabla audit_settings: una sola fila (id=1)."""

    __tablename__ = "audit_settings"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    retention_days: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="7"
    )
    prune_enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="1"
    )
    prune_interval_seconds: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="3600"
    )
    updated_at: Mapped[datetime | None] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )
