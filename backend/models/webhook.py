"""
Modelo Webhook: receptacles HTTP para eventos del sistema.

Tabla webhooks: name, url, event_types (JSON), enabled, auth_type,
auth_secret_encrypted, custom_headers_json.
"""

from datetime import datetime

from sqlalchemy import Boolean, DateTime, Integer, String, Text, func
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class Webhook(Base):
    """Tabla webhooks."""

    __tablename__ = "webhooks"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(255), nullable=False, unique=True)
    url: Mapped[str] = mapped_column(Text, nullable=False)
    event_types: Mapped[str] = mapped_column(Text, nullable=False, default="[]")
    enabled: Mapped[bool] = mapped_column(Boolean, nullable=False, server_default="1")
    auth_type: Mapped[str] = mapped_column(
        String(16), nullable=False, server_default="none"
    )  # none | bearer | basic | custom
    auth_secret_encrypted: Mapped[str] = mapped_column(Text, nullable=False, default="")
    custom_headers_json: Mapped[str] = mapped_column(Text, nullable=False, default="{}")
    created_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now()
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )
