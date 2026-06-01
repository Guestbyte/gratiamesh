"""
Knowledge bases: metadatos, documentos y referencia al LLM de embeddings.
"""

from __future__ import annotations

from datetime import datetime
from typing import TYPE_CHECKING

from sqlalchemy import (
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
    from backend.models.data_retriever import DataRetriever
    from backend.models.llm import LLM
    from backend.models.vector_endpoint import VectorEndpoint


class Knowledge(Base):
    """Colección de documentos vectorizados (un backend vectorial por fila)."""

    __tablename__ = "knowledges"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(255), nullable=False, unique=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)
    embedding_llm_id: Mapped[int] = mapped_column(
        Integer, ForeignKey("llms.id", ondelete="RESTRICT"), nullable=False
    )
    # chroma_local | chroma_remote | pgvector_external | qdrant_external
    vector_backend: Mapped[str] = mapped_column(
        String(32), nullable=False, server_default="chroma_local"
    )
    # Catálogo: si está, la conexión viene de vector_endpoints (no duplicar credenciales abajo).
    vector_endpoint_id: Mapped[int | None] = mapped_column(
        Integer, ForeignKey("vector_endpoints.id", ondelete="RESTRICT"), nullable=True
    )
    # JSON cifrado (Fernet): persist_path?, host, port, ssl, api_key, dsn, etc. (vacío si vector_endpoint_id).
    vector_connection_encrypted: Mapped[str | None] = mapped_column(Text, nullable=True)
    chunk_size: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="800"
    )
    chunk_overlap: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="100"
    )
    embedding_dimension: Mapped[int | None] = mapped_column(Integer, nullable=True)
    rerank_enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="0"
    )
    # Validación de contexto RAG antes de ensamblar prompt (ARS test 1).
    context_validation_enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="1"
    )
    # None → sin umbral por score (0.0 efectivo).
    context_min_score: Mapped[float | None] = mapped_column(Float, nullable=True)
    # None → se usa máximo por defecto en código (p. ej. 16000).
    context_max_chunk_chars: Mapped[int | None] = mapped_column(Integer, nullable=True)
    # None → no se aplica TTL por antigüedad de índice (metadata indexed_at).
    context_max_age_hours: Mapped[float | None] = mapped_column(Float, nullable=True)
    # Dónde guardar los ficheros fuente de documentos: auto (S3 si hay binding, si no disco) | s3 | local
    document_file_storage: Mapped[str] = mapped_column(
        String(16), nullable=False, server_default="auto"
    )
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )

    embedding_llm: Mapped[LLM] = relationship("LLM", foreign_keys=[embedding_llm_id])
    vector_endpoint: Mapped["VectorEndpoint | None"] = relationship(
        "VectorEndpoint", back_populates="knowledges", foreign_keys=[vector_endpoint_id]
    )
    documents: Mapped[list[KnowledgeDocument]] = relationship(
        "KnowledgeDocument", back_populates="knowledge", cascade="all, delete-orphan"
    )
    data_retrievers: Mapped[list["DataRetriever"]] = relationship(
        "DataRetriever", back_populates="knowledge", cascade="all, delete-orphan"
    )


class KnowledgeDocument(Base):
    """Documento fuente almacenado en BD (binario o texto)."""

    __tablename__ = "knowledge_documents"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    knowledge_id: Mapped[int] = mapped_column(
        Integer, ForeignKey("knowledges.id", ondelete="CASCADE"), nullable=False
    )
    filename: Mapped[str] = mapped_column(String(512), nullable=False)
    content_type: Mapped[str | None] = mapped_column(String(128), nullable=True)
    # inline: bytes en BD; local: fichero bajo data/knowledge_files/...; s3: purpose knowledge
    storage_kind: Mapped[str] = mapped_column(
        String(16), nullable=False, server_default="inline"
    )
    storage_ref: Mapped[str | None] = mapped_column(String(1024), nullable=True)
    # Origen externo (p. ej. sync S3 datasource) para deduplicar updates: `s3-datasource:<id>:<object_key>`
    source_uri: Mapped[str | None] = mapped_column(String(2048), nullable=True)
    body: Mapped[bytes] = mapped_column(LargeBinary, nullable=False)
    # pending | indexing | ready | error
    status: Mapped[str] = mapped_column(
        String(32), nullable=False, server_default="pending"
    )
    error_message: Mapped[str | None] = mapped_column(Text, nullable=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())

    knowledge: Mapped[Knowledge] = relationship("Knowledge", back_populates="documents")
