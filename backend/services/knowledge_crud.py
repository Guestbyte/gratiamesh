"""CRUD Knowledge + respuestas API."""

from __future__ import annotations

from sqlalchemy import func, select
from sqlalchemy.orm import Session

from backend.models.knowledge import Knowledge, KnowledgeDocument
from backend.models.llm import LLM
from backend.models.vector_endpoint import VectorEndpoint
from backend.schemas.knowledge import (
    KnowledgeCreate,
    KnowledgeResponse,
    KnowledgeUpdate,
)
from backend.services.knowledge_connection import (
    connection_dict_to_encrypted,
    decrypted_connection,
    merge_connection_update,
    public_connection_view,
)
from backend.services.llm_usage import llm_is_embedding_candidate
from backend.services.knowledge_storage import (
    delete_document_storage,
    normalize_file_storage_preference,
)
from backend.services.vector_endpoint_kinds import (
    endpoint_kind_to_vector_backend,
    validate_inline_connection_for_backend,
)
from backend.services.knowledge_vector_store import (
    build_vector_store_for_knowledge,
    knowledge_collection_name,
    wipe_knowledge_index,
)

_VECTOR_BACKENDS = frozenset(
    {"chroma_local", "chroma_remote", "pgvector_external", "qdrant_external"}
)


def count_knowledge_using_embedding_llm(db: Session, llm_id: int) -> int:
    n = db.scalar(
        select(func.count())
        .select_from(Knowledge)
        .where(Knowledge.embedding_llm_id == llm_id)
    )
    return int(n or 0)


def _normalize_backend(v: str) -> str:
    s = (v or "chroma_local").strip().lower()
    if s not in _VECTOR_BACKENDS:
        raise ValueError(f"vector_backend must be one of: {sorted(_VECTOR_BACKENDS)}")
    return s


def knowledge_to_response(row: Knowledge, db: Session) -> KnowledgeResponse:
    ep_id = getattr(row, "vector_endpoint_id", None)
    ep_name = None
    if ep_id:
        ep = db.get(VectorEndpoint, ep_id)
        if ep:
            ep_name = ep.name
            vb_eff = endpoint_kind_to_vector_backend(ep.kind)
            pub = public_connection_view(vb_eff, ep.connection_encrypted)
        else:
            pub = public_connection_view(
                row.vector_backend, row.vector_connection_encrypted
            )
    else:
        pub = public_connection_view(
            row.vector_backend, row.vector_connection_encrypted
        )
    return KnowledgeResponse(
        id=row.id,
        name=row.name,
        description=row.description,
        embedding_llm_id=row.embedding_llm_id,
        vector_endpoint_id=ep_id,
        vector_endpoint_name=ep_name,
        vector_backend=row.vector_backend,
        connection_public=pub,
        chunk_size=row.chunk_size,
        chunk_overlap=row.chunk_overlap,
        embedding_dimension=row.embedding_dimension,
        rerank_enabled=bool(row.rerank_enabled),
        context_validation_enabled=bool(
            getattr(row, "context_validation_enabled", True)
        ),
        context_min_score=getattr(row, "context_min_score", None),
        context_max_chunk_chars=getattr(row, "context_max_chunk_chars", None),
        context_max_age_hours=getattr(row, "context_max_age_hours", None),
        document_file_storage=normalize_file_storage_preference(
            getattr(row, "document_file_storage", None)
        ),
    )


def list_knowledge(
    db: Session, *, skip: int = 0, limit: int = 100
) -> list[KnowledgeResponse]:
    rows = (
        db.execute(select(Knowledge).order_by(Knowledge.id).offset(skip).limit(limit))
        .scalars()
        .all()
    )
    return [knowledge_to_response(r, db) for r in rows]


def get_knowledge_row(db: Session, knowledge_id: int) -> Knowledge | None:
    return db.get(Knowledge, knowledge_id)


def get_knowledge(db: Session, knowledge_id: int) -> KnowledgeResponse | None:
    row = get_knowledge_row(db, knowledge_id)
    if not row:
        return None
    return knowledge_to_response(row, db)


def create_knowledge(db: Session, body: KnowledgeCreate) -> KnowledgeResponse:
    llm = db.get(LLM, body.embedding_llm_id)
    if not llm:
        raise ValueError("embedding_llm_id not found")
    if not llm_is_embedding_candidate(llm):
        raise ValueError(
            "embedding_llm_id must be an embeddings model: use SofIA import type=embeddings, "
            "set extra.sofia.type to 'embeddings', or a model name like text-embedding-*"
        )
    if body.vector_endpoint_id is not None:
        ep = db.get(VectorEndpoint, body.vector_endpoint_id)
        if not ep:
            raise ValueError("vector_endpoint_id not found")
        vb = endpoint_kind_to_vector_backend(ep.kind)
        enc = None
        vid = ep.id
    else:
        vb = _normalize_backend(body.vector_backend)
        validate_inline_connection_for_backend(vb, body.connection)
        enc = connection_dict_to_encrypted(body.connection) if body.connection else None
        vid = None
    row = Knowledge(
        name=body.name.strip(),
        description=body.description,
        embedding_llm_id=body.embedding_llm_id,
        vector_endpoint_id=vid,
        vector_backend=vb,
        vector_connection_encrypted=enc,
        chunk_size=body.chunk_size,
        chunk_overlap=body.chunk_overlap,
        rerank_enabled=body.rerank_enabled,
        context_validation_enabled=body.context_validation_enabled,
        context_min_score=body.context_min_score,
        context_max_chunk_chars=body.context_max_chunk_chars,
        context_max_age_hours=body.context_max_age_hours,
        document_file_storage=normalize_file_storage_preference(
            body.document_file_storage
        ),
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return knowledge_to_response(row, db)


def update_knowledge(
    db: Session, knowledge_id: int, body: KnowledgeUpdate
) -> KnowledgeResponse | None:
    row = db.get(Knowledge, knowledge_id)
    if not row:
        return None
    upd = body.model_dump(exclude_unset=True)
    needs_wipe = False
    if (
        body.embedding_llm_id is not None
        and body.embedding_llm_id != row.embedding_llm_id
    ):
        needs_wipe = True
    if (
        body.vector_backend is not None
        and _normalize_backend(body.vector_backend) != row.vector_backend
    ):
        needs_wipe = True
    if body.connection is not None:
        needs_wipe = True
    if (
        "vector_endpoint_id" in upd
        and upd.get("vector_endpoint_id") != row.vector_endpoint_id
    ):
        needs_wipe = True
    if needs_wipe:
        try:
            store = build_vector_store_for_knowledge(db, row)
            wipe_knowledge_index(store, row.id)
        except Exception:
            pass
        row.embedding_dimension = None

    if body.name is not None:
        row.name = body.name.strip()
    if body.description is not None:
        row.description = body.description
    if body.embedding_llm_id is not None:
        llm = db.get(LLM, body.embedding_llm_id)
        if not llm:
            raise ValueError("embedding_llm_id not found")
        if not llm_is_embedding_candidate(llm):
            raise ValueError(
                "embedding_llm_id must be an embeddings model: use SofIA import type=embeddings, "
                "set extra.sofia.type to 'embeddings', or a model name like text-embedding-*"
            )
        row.embedding_llm_id = body.embedding_llm_id

    if "vector_endpoint_id" in upd:
        eid = upd["vector_endpoint_id"]
        if eid is not None:
            ep = db.get(VectorEndpoint, eid)
            if not ep:
                db.rollback()
                raise ValueError("vector_endpoint_id not found")
            row.vector_endpoint_id = ep.id
            row.vector_backend = endpoint_kind_to_vector_backend(ep.kind)
            row.vector_connection_encrypted = None
        else:
            row.vector_endpoint_id = None

    if row.vector_endpoint_id is None:
        if body.vector_backend is not None:
            row.vector_backend = _normalize_backend(body.vector_backend)
        if body.connection is not None:
            row.vector_connection_encrypted = merge_connection_update(
                row.vector_connection_encrypted, body.connection
            )
    if body.chunk_size is not None:
        row.chunk_size = body.chunk_size
    if body.chunk_overlap is not None:
        row.chunk_overlap = body.chunk_overlap
    if body.rerank_enabled is not None:
        row.rerank_enabled = body.rerank_enabled
    if "document_file_storage" in upd and upd["document_file_storage"] is not None:
        row.document_file_storage = normalize_file_storage_preference(
            upd["document_file_storage"]
        )
    for fld in (
        "context_validation_enabled",
        "context_min_score",
        "context_max_chunk_chars",
        "context_max_age_hours",
    ):
        if fld in upd:
            setattr(row, fld, upd[fld])

    if row.vector_endpoint_id is None:
        try:
            validate_inline_connection_for_backend(
                row.vector_backend,
                decrypted_connection(row.vector_connection_encrypted),
            )
        except ValueError as e:
            db.rollback()
            raise ValueError(str(e)) from e

    db.commit()
    db.refresh(row)
    return knowledge_to_response(row, db)


def delete_knowledge(db: Session, knowledge_id: int) -> bool:
    row = db.get(Knowledge, knowledge_id)
    if not row:
        return False
    for d in list_documents(db, knowledge_id):
        delete_document_storage(db, d)
    try:
        store = build_vector_store_for_knowledge(db, row)
        wipe_knowledge_index(store, row.id)
    except Exception:
        pass
    db.delete(row)
    db.commit()
    return True


def list_documents(db: Session, knowledge_id: int) -> list[KnowledgeDocument]:
    return (
        db.execute(
            select(KnowledgeDocument)
            .where(KnowledgeDocument.knowledge_id == knowledge_id)
            .order_by(KnowledgeDocument.id)
        )
        .scalars()
        .all()
    )


def get_document(
    db: Session, knowledge_id: int, document_id: int
) -> KnowledgeDocument | None:
    d = db.get(KnowledgeDocument, document_id)
    if not d or d.knowledge_id != knowledge_id:
        return None
    return d


def delete_document(db: Session, knowledge_id: int, document_id: int) -> bool:
    d = get_document(db, knowledge_id, document_id)
    if not d:
        return False
    k = db.get(Knowledge, knowledge_id)
    if k:
        try:
            store = build_vector_store_for_knowledge(db, k)
            col = knowledge_collection_name(knowledge_id)
            store.delete(collection=col, where={"document_id": int(document_id)})
        except Exception:
            pass
    delete_document_storage(db, d)
    db.delete(d)
    db.commit()
    return True
