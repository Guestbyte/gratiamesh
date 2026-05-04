"""
Vector store por Knowledge: Chroma local/remoto, pgvector externo, Qdrant HTTP.

Reutiliza el protocolo VectorStore de `vector_store.py` con `collection` = `sofia_knowledge_{id}`.
"""

from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

import logfire
from sqlalchemy.orm import Session

from backend.services.app_settings_service import get_app_settings
from backend.services.knowledge_connection import decrypted_connection
from backend.services.vector_endpoint_kinds import endpoint_kind_to_vector_backend
from backend.services.vector_store import (
    ChromaVectorStore,
    QdrantVectorStore,
    VectorQueryHit,
    VectorStore,
)


def knowledge_collection_name(knowledge_id: int) -> str:
    return f"sofia_knowledge_{int(knowledge_id)}"


def _sanitize_table_suffix(knowledge_id: int) -> str:
    return f"kl_kv_{int(knowledge_id)}"


class ChromaHttpVectorStore:
    """Chroma vía HttpClient (servidor externo)."""

    def __init__(
        self, *, host: str, port: int, ssl: bool = False, api_key: str | None = None
    ):
        try:
            import chromadb  # type: ignore
        except Exception as e:
            raise RuntimeError("chromadb is not installed") from e
        self._chromadb = chromadb
        kwargs: dict[str, Any] = {"host": host, "port": int(port), "ssl": ssl}
        if api_key and str(api_key).strip():
            try:
                from chromadb.config import Settings  # type: ignore

                kwargs["settings"] = Settings(
                    chroma_client_auth_provider="chromadb.auth.token_authn.TokenAuthClientProvider",
                    chroma_client_auth_credentials=str(api_key).strip(),
                )
            except Exception:
                logfire.warning(
                    "Chroma token auth settings failed; trying without auth"
                )
        self._client = chromadb.HttpClient(**kwargs)

    def _col(self, name: str):
        return self._client.get_or_create_collection(name=name)

    def upsert_texts(
        self,
        collection: str,
        *,
        ids: list[str],
        texts: list[str],
        metadatas: list[dict[str, Any]] | None = None,
        embeddings: list[list[float]] | None = None,
    ) -> None:
        col = self._col(collection)
        col.upsert(ids=ids, documents=texts, metadatas=metadatas, embeddings=embeddings)

    def query(
        self,
        collection: str,
        *,
        query_embedding: list[float],
        top_k: int = 5,
        where: dict[str, Any] | None = None,
    ) -> list[VectorQueryHit]:
        col = self._col(collection)
        res = col.query(
            query_embeddings=[query_embedding],
            n_results=max(1, min(int(top_k), 50)),
            where=where,
            include=["metadatas", "documents", "distances"],
        )
        ids = (res.get("ids") or [[]])[0] or []
        docs = (res.get("documents") or [[]])[0] or []
        metas = (res.get("metadatas") or [[]])[0] or []
        dists = (res.get("distances") or [[]])[0] or []
        hits: list[VectorQueryHit] = []
        for i, _id in enumerate(ids):
            dist = float(dists[i]) if i < len(dists) else 0.0
            score = 1.0 / (1.0 + max(0.0, dist))
            hits.append(
                VectorQueryHit(
                    id=str(_id),
                    score=score,
                    document=str(docs[i])
                    if i < len(docs) and docs[i] is not None
                    else None,
                    metadata=dict(metas[i] or {})
                    if i < len(metas) and metas[i] is not None
                    else {},
                )
            )
        return hits

    def delete(
        self,
        collection: str,
        *,
        where: dict[str, Any] | None = None,
        ids: list[str] | None = None,
    ) -> None:
        col = self._col(collection)
        col.delete(where=where, ids=ids)


class PgVectorKnowledgeStore:
    """pgvector en un Postgres externo (DSN en conexión cifrada)."""

    def __init__(self, dsn: str):
        try:
            import psycopg2  # type: ignore
            from psycopg2 import sql  # type: ignore
        except Exception as e:
            raise RuntimeError("psycopg2 is not installed") from e
        self._dsn = dsn
        self._psycopg2 = __import__("psycopg2")
        self._sql = sql

    def _conn(self):
        return self._psycopg2.connect(self._dsn)

    def _table_ident(self, collection: str) -> Any:
        m = re.match(r"^sofia_knowledge_(\d+)$", collection)
        kid = int(m.group(1)) if m else 0
        return self._sql.Identifier(_sanitize_table_suffix(kid))

    def _ensure_table(self, cur, collection: str, dim: int) -> None:
        cur.execute("CREATE EXTENSION IF NOT EXISTS vector")
        tid = self._table_ident(collection)
        dim_s = str(int(dim))
        stmt = self._sql.SQL(
            "CREATE TABLE IF NOT EXISTS {} (chunk_id TEXT PRIMARY KEY, content TEXT, "
            "metadata JSONB, embedding vector(" + dim_s + "))"
        ).format(tid)
        cur.execute(stmt)

    def _vec_literal(self, vec: list[float]) -> str:
        return "[" + ",".join(str(float(x)) for x in vec) + "]"

    def upsert_texts(
        self,
        collection: str,
        *,
        ids: list[str],
        texts: list[str],
        metadatas: list[dict[str, Any]] | None = None,
        embeddings: list[list[float]] | None = None,
    ) -> None:
        if embeddings is None:
            raise ValueError("pgvector store requires embeddings")
        dim = len(embeddings[0]) if embeddings else 0
        if dim <= 0:
            raise ValueError("Invalid embedding dimension")
        from psycopg2.extras import Json  # type: ignore

        with self._conn() as conn:
            with conn.cursor() as cur:
                self._ensure_table(cur, collection, dim)
                tid = self._table_ident(collection)
                for i, cid in enumerate(ids):
                    meta = metadatas[i] if metadatas and i < len(metadatas) else {}
                    emb_lit = self._vec_literal(embeddings[i])
                    cur.execute(
                        self._sql.SQL(
                            "INSERT INTO {} (chunk_id, content, metadata, embedding) "
                            "VALUES (%s, %s, %s, %s::vector) "
                            "ON CONFLICT (chunk_id) DO UPDATE SET "
                            "content = EXCLUDED.content, metadata = EXCLUDED.metadata, "
                            "embedding = EXCLUDED.embedding"
                        ).format(tid),
                        (cid, texts[i], Json(meta or {}), emb_lit),
                    )
            conn.commit()

    def query(
        self,
        collection: str,
        *,
        query_embedding: list[float],
        top_k: int = 5,
        where: dict[str, Any] | None = None,
    ) -> list[VectorQueryHit]:
        if where:
            logfire.warning("pgvector knowledge query: metadata filter not implemented")
        lit = self._vec_literal(query_embedding)
        lim = max(1, min(int(top_k), 50))
        with self._conn() as conn:
            with conn.cursor() as cur:
                tid = self._table_ident(collection)
                try:
                    cur.execute(
                        self._sql.SQL(
                            "SELECT chunk_id, content, metadata, "
                            "1 - (embedding <=> %s::vector) AS score "
                            "FROM {} ORDER BY embedding <=> %s::vector LIMIT %s"
                        ).format(tid),
                        (lit, lit, lim),
                    )
                except Exception:
                    return []
                rows = cur.fetchall()
        hits: list[VectorQueryHit] = []
        for row in rows:
            cid, content, meta, score = row[0], row[1], row[2], float(row[3] or 0.0)
            md = dict(meta) if isinstance(meta, dict) else {}
            hits.append(
                VectorQueryHit(
                    id=str(cid),
                    score=max(0.0, min(1.0, score)),
                    document=str(content) if content is not None else None,
                    metadata=md,
                )
            )
        return hits

    def delete(
        self,
        collection: str,
        *,
        where: dict[str, Any] | None = None,
        ids: list[str] | None = None,
    ) -> None:
        from psycopg2.extras import Json  # type: ignore

        with self._conn() as conn:
            with conn.cursor() as cur:
                tid = self._table_ident(collection)
                if ids:
                    cur.execute(
                        self._sql.SQL("DELETE FROM {} WHERE chunk_id IN %s").format(
                            tid
                        ),
                        (tuple(str(i) for i in ids),),
                    )
                elif where and "document_id" in where:
                    cur.execute(
                        self._sql.SQL("DELETE FROM {} WHERE metadata @> %s").format(
                            tid
                        ),
                        (Json({"document_id": int(where["document_id"])}),),
                    )
                else:
                    cur.execute(self._sql.SQL("DELETE FROM {}").format(tid))
            conn.commit()


def wipe_knowledge_index(store: VectorStore, knowledge_id: int) -> None:
    """Elimina toda la colección / tabla de un Knowledge."""
    name = knowledge_collection_name(knowledge_id)
    if isinstance(store, ChromaVectorStore):
        try:
            store._client.delete_collection(name=name)  # noqa: SLF001
        except Exception:
            pass
        return
    if isinstance(store, ChromaHttpVectorStore):
        try:
            store._client.delete_collection(name=name)  # noqa: SLF001
        except Exception:
            pass
        return
    if isinstance(store, PgVectorKnowledgeStore):
        with store._conn() as conn:  # noqa: SLF001
            with conn.cursor() as cur:
                tid = store._table_ident(name)  # noqa: SLF001
                cur.execute(store._sql.SQL("DROP TABLE IF EXISTS {}").format(tid))  # noqa: SLF001
            conn.commit()
        return
    if isinstance(store, QdrantVectorStore):
        try:
            store.drop_collection(name)
        except Exception:
            pass
        return
    try:
        store.delete(collection=name, ids=None, where=None)
    except Exception:
        pass


def _build_vector_store_from_params(db: Session, vb: str, conn: dict) -> VectorStore:
    vb = (vb or "chroma_local").strip().lower()
    if vb == "chroma_local":
        persist = (
            conn.get("persist_path")
            if isinstance(conn.get("persist_path"), str)
            else None
        )
        if persist and str(persist).strip():
            path = str(persist).strip()
        else:
            row = get_app_settings(db)
            path = str(row.chroma_persist_dir or "").strip() or "./data/chroma"
        Path(path).mkdir(parents=True, exist_ok=True)
        return ChromaVectorStore(persist_dir=path)
    if vb == "chroma_remote":
        host = (conn.get("host") or "").strip()
        if not host:
            raise ValueError("chroma_remote requires host in connection")
        port = int(conn.get("port") or 8000)
        ssl = bool(conn.get("ssl"))
        api_key = (conn.get("api_key") or "").strip() or None
        return ChromaHttpVectorStore(host=host, port=port, ssl=ssl, api_key=api_key)
    if vb == "pgvector_external":
        dsn = (conn.get("dsn") or "").strip()
        if not dsn:
            raise ValueError("pgvector_external requires dsn in connection")
        return PgVectorKnowledgeStore(dsn=dsn)
    if vb == "qdrant_external":
        url = (conn.get("url") or "").strip()
        if not url:
            raise ValueError("qdrant_external requires url in connection")
        api_key = (conn.get("api_key") or "").strip() or None
        return QdrantVectorStore(url=url, api_key=api_key)
    raise ValueError(f"Unknown vector_backend: {vb}")


def build_vector_store_for_knowledge(db: Session, knowledge) -> VectorStore:
    eid = getattr(knowledge, "vector_endpoint_id", None)
    if eid:
        from backend.models.vector_endpoint import VectorEndpoint

        ep = db.get(VectorEndpoint, eid)
        if not ep:
            raise ValueError("vector_endpoint_id not found")
        vb = endpoint_kind_to_vector_backend(ep.kind)
        conn = decrypted_connection(ep.connection_encrypted)
        return _build_vector_store_from_params(db, vb, conn)
    vb = (knowledge.vector_backend or "chroma_local").strip().lower()
    conn = decrypted_connection(knowledge.vector_connection_encrypted)
    return _build_vector_store_from_params(db, vb, conn)
