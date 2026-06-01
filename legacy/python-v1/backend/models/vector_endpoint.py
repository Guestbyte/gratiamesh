"""
Conexiones vectoriales reutilizables (Qdrant, Chroma HTTP, pgvector) — catálogo tipo Storage.
"""

from __future__ import annotations

import datetime as dt
from sqlalchemy import DateTime, Integer, String, Text
from sqlalchemy.orm import Mapped, mapped_column, relationship

from backend.core.database_bases import Base


class VectorEndpoint(Base):
    """Nombre único + tipo + JSON cifrado (misma forma que Knowledge inline)."""

    __tablename__ = "vector_endpoints"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(
        String(128), unique=True, nullable=False, index=True
    )
    # qdrant | chroma_remote | pgvector  → mapea a vector_backend de Knowledge
    kind: Mapped[str] = mapped_column(String(32), nullable=False)
    connection_encrypted: Mapped[str] = mapped_column(Text, nullable=False)
    created_at: Mapped[dt.datetime] = mapped_column(
        DateTime(timezone=True),
        nullable=False,
        default=lambda: dt.datetime.now(dt.UTC),
    )

    knowledges: Mapped[list["Knowledge"]] = relationship(  # noqa: F821
        "Knowledge",
        back_populates="vector_endpoint",
        foreign_keys="Knowledge.vector_endpoint_id",
    )
