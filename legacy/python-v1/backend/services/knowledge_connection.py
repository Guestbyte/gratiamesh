"""Serialización cifrada de ajustes de conexión vectorial por Knowledge."""

from __future__ import annotations

import json
from typing import Any

from backend.core.crypto_secrets import decrypt_secret, encrypt_secret
from backend.schemas.knowledge import KnowledgeConnectionPublic


def connection_dict_to_encrypted(raw: dict[str, Any] | None) -> str | None:
    if not raw:
        return None
    if len(raw) == 0:
        return None
    return encrypt_secret(json.dumps(raw, separators=(",", ":")))


def decrypted_connection(encrypted: str | None) -> dict[str, Any]:
    if not encrypted:
        return {}
    plain = decrypt_secret(encrypted)
    if not plain:
        return {}
    try:
        out = json.loads(plain)
        return out if isinstance(out, dict) else {}
    except json.JSONDecodeError:
        return {}


def merge_connection_update(
    existing_encrypted: str | None,
    patch: dict[str, Any] | None,
) -> str | None:
    if patch is None:
        return existing_encrypted
    cur = decrypted_connection(existing_encrypted)
    for k, v in patch.items():
        if v is None:
            cur.pop(k, None)
        else:
            cur[k] = v
    if not cur:
        return None
    return connection_dict_to_encrypted(cur)


def public_connection_view(
    vector_backend: str,
    encrypted: str | None,
) -> KnowledgeConnectionPublic:
    d = decrypted_connection(encrypted)
    vb = (vector_backend or "").strip().lower()
    if vb == "chroma_local":
        return KnowledgeConnectionPublic(
            chroma_persist_path=(d.get("persist_path") or None)
            if isinstance(d.get("persist_path"), str)
            else None,
        )
    if vb == "chroma_remote":
        host = d.get("host")
        port = d.get("port")
        ssl_v = d.get("ssl")
        api_key = d.get("api_key")
        return KnowledgeConnectionPublic(
            chroma_remote_host=str(host) if host else None,
            chroma_remote_port=int(port) if isinstance(port, int) else None,
            chroma_remote_ssl=bool(ssl_v) if isinstance(ssl_v, bool) else None,
            chroma_remote_has_api_key=bool(api_key and str(api_key).strip()),
        )
    if vb == "pgvector_external":
        dsn = d.get("dsn")
        return KnowledgeConnectionPublic(
            pgvector_configured=bool(dsn and str(dsn).strip())
        )
    if vb == "qdrant_external":
        url = d.get("url")
        ak = d.get("api_key")
        return KnowledgeConnectionPublic(
            qdrant_url=str(url).strip()
            if isinstance(url, str) and str(url).strip()
            else None,
            qdrant_has_api_key=bool(ak and str(ak).strip()),
        )
    return KnowledgeConnectionPublic()
