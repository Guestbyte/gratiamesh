"""Mapeo kind de catálogo vectorial ↔ vector_backend de Knowledge."""

from __future__ import annotations

ENDPOINT_KIND_TO_VECTOR_BACKEND: dict[str, str] = {
    "qdrant": "qdrant_external",
    "chroma_remote": "chroma_remote",
    "pgvector": "pgvector_external",
}

ALLOWED_ENDPOINT_KINDS = frozenset(ENDPOINT_KIND_TO_VECTOR_BACKEND.keys())


def endpoint_kind_to_vector_backend(kind: str) -> str:
    k = (kind or "").strip().lower()
    if k not in ENDPOINT_KIND_TO_VECTOR_BACKEND:
        raise ValueError(
            f"vector endpoint kind must be one of: {sorted(ALLOWED_ENDPOINT_KINDS)}",
        )
    return ENDPOINT_KIND_TO_VECTOR_BACKEND[k]


def validate_inline_connection_for_backend(vb: str, connection: dict | None) -> None:
    """Credenciales mínimas para vector_backend cuando no hay vector_endpoint_id."""
    vb = (vb or "").strip().lower()
    if vb == "chroma_local":
        return
    raw = connection or {}
    if vb == "qdrant_external":
        url = ""
        if isinstance(raw.get("url"), str):
            url = raw.get("url", "").strip()
        if not url:
            raise ValueError("qdrant_external requires connection.url")
    if vb == "chroma_remote":
        host = (
            (raw.get("host") or "").strip() if isinstance(raw.get("host"), str) else ""
        )
        if not host:
            raise ValueError("chroma_remote requires connection.host")
    if vb == "pgvector_external":
        dsn = (raw.get("dsn") or "").strip() if isinstance(raw.get("dsn"), str) else ""
        if not dsn:
            raise ValueError("pgvector_external requires connection.dsn")


def validate_endpoint_connection_for_kind(kind: str, connection: dict | None) -> None:
    vb = endpoint_kind_to_vector_backend(kind)
    validate_inline_connection_for_backend(vb, connection)
