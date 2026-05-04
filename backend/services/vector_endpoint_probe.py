"""Prueba de conectividad para conexiones vectoriales del catálogo."""

from __future__ import annotations

from typing import Any


def probe_qdrant(url: str, api_key: str | None) -> tuple[bool, str]:
    try:
        from qdrant_client import QdrantClient  # type: ignore
    except Exception as e:
        return False, f"qdrant-client not available: {e}"
    try:
        kw: dict[str, Any] = {"url": url.strip()}
        if api_key and str(api_key).strip():
            kw["api_key"] = str(api_key).strip()
        c = QdrantClient(**kw)
        c.get_collections()
        return True, "OK"
    except Exception as e:
        return False, str(e)[:800]


def probe_chroma_remote(
    host: str, port: int, ssl: bool, api_key: str | None
) -> tuple[bool, str]:
    try:
        import chromadb  # type: ignore
    except Exception as e:
        return False, f"chromadb not available: {e}"
    try:
        kwargs: dict[str, Any] = {"host": host.strip(), "port": int(port), "ssl": ssl}
        if api_key and str(api_key).strip():
            try:
                from chromadb.config import Settings  # type: ignore

                kwargs["settings"] = Settings(
                    chroma_client_auth_provider="chromadb.auth.token_authn.TokenAuthClientProvider",
                    chroma_client_auth_credentials=str(api_key).strip(),
                )
            except Exception:
                pass
        client = chromadb.HttpClient(**kwargs)
        client.heartbeat()
        return True, "OK"
    except Exception as e:
        return False, str(e)[:800]


def probe_pgvector(dsn: str) -> tuple[bool, str]:
    try:
        import psycopg2  # type: ignore
    except Exception as e:
        return False, f"psycopg2 not available: {e}"
    try:
        conn = psycopg2.connect(dsn.strip())
        conn.close()
        return True, "OK"
    except Exception as e:
        return False, str(e)[:800]
