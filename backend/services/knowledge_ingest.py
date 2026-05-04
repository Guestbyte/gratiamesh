"""Ingesta: texto → chunks → embeddings → vector store."""

from __future__ import annotations

from datetime import UTC, datetime

import logfire
from sqlalchemy.orm import Session

from backend.models.knowledge import Knowledge, KnowledgeDocument
from backend.services.knowledge_chunking import chunk_text
from backend.services.knowledge_embeddings import embed_texts_for_llm
from backend.services.knowledge_storage import load_document_bytes
from backend.services.knowledge_text import extract_text_from_document
from backend.services.knowledge_vector_store import (
    build_vector_store_for_knowledge,
    knowledge_collection_name,
)


async def ingest_knowledge_document(db: Session, document_id: int) -> None:
    doc = db.get(KnowledgeDocument, document_id)
    if not doc:
        return
    k = db.get(Knowledge, doc.knowledge_id)
    if not k:
        return

    doc.status = "indexing"
    doc.error_message = None
    db.commit()

    try:
        raw = load_document_bytes(db, doc)
        text = extract_text_from_document(raw, doc.content_type, doc.filename)
        chunks = chunk_text(text, k.chunk_size, k.chunk_overlap)
        if not chunks:
            doc.status = "ready"
            db.commit()
            return

        store = build_vector_store_for_knowledge(db, k)
        col = knowledge_collection_name(k.id)
        batch_size = 24
        first_dim: int | None = None
        for i in range(0, len(chunks), batch_size):
            sub = chunks[i : i + batch_size]
            embeddings = await embed_texts_for_llm(db, k.embedding_llm_id, sub)
            if first_dim is None and embeddings:
                first_dim = len(embeddings[0])
            ids = [f"{document_id}_{i + j}" for j in range(len(sub))]
            iso_ts = datetime.now(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")
            metadatas = [
                {
                    "knowledge_id": k.id,
                    "document_id": document_id,
                    "chunk_index": i + j,
                    "indexed_at": iso_ts,
                }
                for j in range(len(sub))
            ]
            store.upsert_texts(
                col,
                ids=ids,
                texts=sub,
                metadatas=metadatas,
                embeddings=embeddings,
            )

        if first_dim is not None:
            k.embedding_dimension = first_dim
        doc.status = "ready"
        doc.error_message = None
        db.commit()
    except Exception as e:
        logfire.warning(
            "knowledge ingest failed", document_id=document_id, error=str(e)
        )
        doc.status = "error"
        doc.error_message = str(e)[:2000]
        db.commit()


async def reindex_all_documents(db: Session, knowledge_id: int) -> None:
    """Borra índice vectorial y reindexa todos los documentos listos."""
    k = db.get(Knowledge, knowledge_id)
    if not k:
        return
    from backend.services.knowledge_vector_store import (
        build_vector_store_for_knowledge,
        wipe_knowledge_index,
    )

    try:
        store = build_vector_store_for_knowledge(db, k)
        wipe_knowledge_index(store, knowledge_id)
    except Exception:
        pass
    k.embedding_dimension = None
    db.commit()

    docs = (
        db.query(KnowledgeDocument)
        .filter(KnowledgeDocument.knowledge_id == knowledge_id)
        .order_by(KnowledgeDocument.id)
        .all()
    )
    for d in docs:
        d.status = "pending"
    db.commit()
    for d in docs:
        await ingest_knowledge_document(db, d.id)
