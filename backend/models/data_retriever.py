"""Data retrievers: vinculan knowledge con datasource para sync automatizado."""

from __future__ import annotations

from datetime import datetime
from typing import TYPE_CHECKING

from sqlalchemy import (
    Boolean,
    DateTime,
    ForeignKey,
    Integer,
    JSON,
    String,
    Text,
    func,
)
from sqlalchemy.orm import Mapped, mapped_column, relationship

from backend.core.database_bases import Base

if TYPE_CHECKING:
    from backend.models.datasource import Datasource
    from backend.models.knowledge import Knowledge


class DataRetriever(Base):
    """Conector knowledge ↔ datasource con configuración de sync."""

    __tablename__ = "dataretrievers"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(255), nullable=False)
    type: Mapped[str] = mapped_column(String(32), nullable=False)  # "sql" | "file"

    datasource_id: Mapped[int] = mapped_column(
        Integer, ForeignKey("datasources.id", ondelete="CASCADE"), nullable=False
    )
    knowledge_id: Mapped[int] = mapped_column(
        Integer, ForeignKey("knowledges.id", ondelete="CASCADE"), nullable=False
    )

    content_columns: Mapped[list[str] | None] = mapped_column(JSON, nullable=True)
    incremental: Mapped[bool] = mapped_column(
        Boolean, nullable=False, default=False, server_default="0"
    )
    enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, default=True, server_default="1"
    )

    # Type-specific fields (nullable depending on type)
    sql_query: Mapped[str | None] = mapped_column(Text, nullable=True)
    incremental_sql_query: Mapped[str | None] = mapped_column(Text, nullable=True)
    folder_path: Mapped[str | None] = mapped_column(String(512), nullable=True)
    file_pattern: Mapped[str | None] = mapped_column(String(255), nullable=True)
    recursive: Mapped[bool] = mapped_column(
        Boolean, nullable=False, default=False, server_default="0"
    )

    # Sync state
    last_execution: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    last_sync_status: Mapped[str | None] = mapped_column(String(32), nullable=True)
    last_error_message: Mapped[str | None] = mapped_column(Text, nullable=True)
    error_count: Mapped[int] = mapped_column(
        Integer, nullable=False, default=0, server_default="0"
    )

    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )

    datasource: Mapped["Datasource"] = relationship("Datasource")
    knowledge: Mapped["Knowledge"] = relationship(
        "Knowledge", back_populates="data_retrievers"
    )
