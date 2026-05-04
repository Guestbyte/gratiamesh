"""
Litellm: instancias (endpoint + credenciales) configurables desde la UI.
"""

from __future__ import annotations

from datetime import datetime

from sqlalchemy import Boolean, DateTime, Integer, String, Text, func
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class LiteLLMInstance(Base):
    __tablename__ = "litellm_instances"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, nullable=False)
    base_url: Mapped[str] = mapped_column(
        Text, nullable=False
    )  # OpenAI-compatible base_url (e.g. http://host:4000/v1)
    api_key_encrypted: Mapped[str] = mapped_column(Text, nullable=False, default="")

    import_enabled: Mapped[bool] = mapped_column(Boolean, nullable=False, default=True)

    include_model_ids_csv: Mapped[str] = mapped_column(
        Text, nullable=False, default=""
    )  # lista exacta (comma-separated); vacío = todo
    exclude_model_ids_csv: Mapped[str] = mapped_column(
        Text, nullable=False, default=""
    )  # lista exacta (comma-separated)

    last_sync_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    last_sync_message: Mapped[str | None] = mapped_column(Text, nullable=True)
    created_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now()
    )
