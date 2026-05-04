"""CRUD catálogo de conexiones vectoriales."""

from __future__ import annotations

from sqlalchemy import func, select
from sqlalchemy.orm import Session

from backend.models.knowledge import Knowledge
from backend.models.vector_endpoint import VectorEndpoint
from backend.schemas.vector_endpoint import (
    VectorEndpointCreate,
    VectorEndpointTestRequest,
    VectorEndpointUpdate,
)
from backend.services.knowledge_connection import connection_dict_to_encrypted
from backend.services.vector_endpoint_kinds import (
    endpoint_kind_to_vector_backend,
    validate_endpoint_connection_for_kind,
)
from backend.services.vector_endpoint_probe import (
    probe_chroma_remote,
    probe_pgvector,
    probe_qdrant,
)


def list_vector_endpoints(db: Session) -> list[VectorEndpoint]:
    return db.scalars(select(VectorEndpoint).order_by(VectorEndpoint.id.asc())).all()


def get_vector_endpoint(db: Session, endpoint_id: int) -> VectorEndpoint | None:
    return db.get(VectorEndpoint, endpoint_id)


def count_knowledge_using_endpoint(db: Session, endpoint_id: int) -> int:
    n = db.scalar(
        select(func.count())
        .select_from(Knowledge)
        .where(Knowledge.vector_endpoint_id == endpoint_id)
    )
    return int(n or 0)


def create_vector_endpoint(db: Session, body: VectorEndpointCreate) -> VectorEndpoint:
    validate_endpoint_connection_for_kind(body.kind, body.connection)
    enc = connection_dict_to_encrypted(body.connection)
    assert enc is not None
    row = VectorEndpoint(
        name=body.name.strip(),
        kind=body.kind.strip().lower(),
        connection_encrypted=enc,
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return row


def update_vector_endpoint(
    db: Session, endpoint_id: int, body: VectorEndpointUpdate
) -> VectorEndpoint | None:
    from backend.services.knowledge_connection import decrypted_connection

    row = db.get(VectorEndpoint, endpoint_id)
    if not row:
        return None
    if body.name is not None:
        row.name = body.name.strip()
    if body.kind is not None:
        row.kind = body.kind.strip().lower()
    if body.connection is not None:
        validate_endpoint_connection_for_kind(row.kind, body.connection)
        enc = connection_dict_to_encrypted(body.connection)
        assert enc is not None
        row.connection_encrypted = enc
    elif body.kind is not None:
        validate_endpoint_connection_for_kind(
            row.kind, decrypted_connection(row.connection_encrypted)
        )
    db.commit()
    db.refresh(row)
    return row


def delete_vector_endpoint(db: Session, endpoint_id: int) -> bool:
    row = db.get(VectorEndpoint, endpoint_id)
    if not row:
        return False
    if count_knowledge_using_endpoint(db, endpoint_id) > 0:
        raise ValueError(
            "Cannot delete vector endpoint still referenced by knowledge bases"
        )
    db.delete(row)
    db.commit()
    return True


def probe_vector_connection(req: VectorEndpointTestRequest) -> tuple[bool, str]:
    validate_endpoint_connection_for_kind(req.kind, req.connection)
    k = req.kind.strip().lower()
    c = req.connection or {}
    if k == "qdrant":
        url = str(c.get("url") or "").strip()
        ak = str(c.get("api_key") or "").strip() or None
        return probe_qdrant(url, ak)
    if k == "chroma_remote":
        host = str(c.get("host") or "").strip()
        port = int(c.get("port") or 8000)
        ssl = bool(c.get("ssl"))
        ak = str(c.get("api_key") or "").strip() or None
        return probe_chroma_remote(host, port, ssl, ak)
    if k == "pgvector":
        dsn = str(c.get("dsn") or "").strip()
        return probe_pgvector(dsn)
    return False, f"unsupported kind {k}"


def probe_saved_endpoint(db: Session, endpoint_id: int) -> tuple[bool, str]:
    row = db.get(VectorEndpoint, endpoint_id)
    if not row:
        raise ValueError("vector endpoint not found")
    from backend.services.knowledge_connection import decrypted_connection

    conn = decrypted_connection(row.connection_encrypted)
    vk = endpoint_kind_to_vector_backend(row.kind)
    req = VectorEndpointTestRequest(kind=row.kind, connection=conn)
    return probe_vector_connection(req)
