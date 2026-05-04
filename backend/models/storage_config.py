"""Configuración de almacenamiento S3-compatible y asignación por propósito."""

from __future__ import annotations

import datetime as dt

from sqlalchemy import (
    Boolean,
    DateTime,
    ForeignKey,
    Integer,
    String,
    Text,
    UniqueConstraint,
)
from sqlalchemy.orm import Mapped, mapped_column, relationship

from backend.core.database_bases import Base


class StorageSource(Base):
    """
    Conexión a un endpoint S3-compatible (MinIO, AWS S3, etc.).
    Credenciales cifradas (Fernet) en access_key_encrypted / secret_key_encrypted.
    """

    __tablename__ = "storage_sources"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(
        String(128), unique=True, nullable=False, index=True
    )
    endpoint_url: Mapped[str] = mapped_column(String(512), nullable=False)
    region: Mapped[str] = mapped_column(String(64), nullable=False, default="us-east-1")
    use_ssl: Mapped[bool] = mapped_column(Boolean, nullable=False, default=True)
    addressing_style: Mapped[str] = mapped_column(
        String(16), nullable=False, default="path"
    )
    access_key_encrypted: Mapped[str] = mapped_column(Text, nullable=False, default="")
    secret_key_encrypted: Mapped[str] = mapped_column(Text, nullable=False, default="")
    created_at: Mapped[dt.datetime] = mapped_column(
        DateTime(timezone=True),
        nullable=False,
        default=lambda: dt.datetime.now(dt.UTC),
    )

    bindings: Mapped[list[StoragePurposeBinding]] = relationship(
        "StoragePurposeBinding",
        back_populates="source",
        cascade="all, delete-orphan",
    )


class StoragePurposeBinding(Base):
    """
    Qué bucket (y prefijo) usar para cada propósito de la aplicación.
    Un propósito solo puede estar asignado una vez (p. ej. avatars → un bucket).
    """

    __tablename__ = "storage_purpose_bindings"
    __table_args__ = (
        UniqueConstraint("purpose", name="uq_storage_purpose_bindings_purpose"),
    )

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    purpose: Mapped[str] = mapped_column(String(32), nullable=False, index=True)
    storage_source_id: Mapped[int] = mapped_column(
        Integer,
        ForeignKey("storage_sources.id", ondelete="CASCADE"),
        nullable=False,
        index=True,
    )
    bucket_name: Mapped[str] = mapped_column(String(256), nullable=False)
    object_prefix: Mapped[str] = mapped_column(String(512), nullable=False, default="")

    source: Mapped[StorageSource] = relationship(
        "StorageSource", back_populates="bindings"
    )
