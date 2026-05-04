"""
Vector store abstraction for SofIA app runtime.

Default backend: ChromaDB persisted locally (CHROMA_PERSIST_DIR).
Optional backend: Qdrant (QDRANT_URL).
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any, Iterable, Protocol

import logfire

from backend.core.database import get_session_local
from backend.services.app_settings_service import get_app_settings


@dataclass(frozen=True)
class VectorQueryHit:
    id: str
    score: float
    document: str | None
    metadata: dict[str, Any]


class VectorStore(Protocol):
    def upsert_texts(
        self,
        collection: str,
        *,
        ids: list[str],
        texts: list[str],
        metadatas: list[dict[str, Any]] | None = None,
        embeddings: list[list[float]] | None = None,
    ) -> None: ...

    def query(
        self,
        collection: str,
        *,
        query_embedding: list[float],
        top_k: int = 5,
        where: dict[str, Any] | None = None,
    ) -> list[VectorQueryHit]: ...

    def delete(
        self,
        collection: str,
        *,
        where: dict[str, Any] | None = None,
        ids: list[str] | None = None,
    ) -> None: ...


def _ensure_dir(path: str) -> None:
    from pathlib import Path

    Path(path).mkdir(parents=True, exist_ok=True)


class ChromaVectorStore:
    def __init__(self, persist_dir: str):
        _ensure_dir(persist_dir)
        try:
            import chromadb  # type: ignore
        except Exception as e:
            raise RuntimeError("chromadb is not installed") from e
        self._client = chromadb.PersistentClient(path=persist_dir)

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
        col.upsert(
            ids=ids,
            documents=texts,
            metadatas=metadatas,
            embeddings=embeddings,
        )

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
        # Chroma returns lists-of-lists.
        ids = (res.get("ids") or [[]])[0] or []
        docs = (res.get("documents") or [[]])[0] or []
        metas = (res.get("metadatas") or [[]])[0] or []
        dists = (res.get("distances") or [[]])[0] or []
        hits: list[VectorQueryHit] = []
        for i, _id in enumerate(ids):
            dist = float(dists[i]) if i < len(dists) else 0.0
            # Convert distance to a "higher is better" score (bounded, monotonic).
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


class QdrantVectorStore:
    def __init__(self, url: str, api_key: str | None = None):
        try:
            from qdrant_client import QdrantClient  # type: ignore
            from qdrant_client.http import models as qm  # type: ignore
        except Exception as e:
            raise RuntimeError("qdrant-client is not installed") from e
        self._QdrantClient = QdrantClient
        self._qm = qm
        cli_kw: dict[str, Any] = {"url": url}
        if api_key and str(api_key).strip():
            cli_kw["api_key"] = str(api_key).strip()
        self._client = QdrantClient(**cli_kw)

    def drop_collection(self, collection_name: str) -> None:
        """Elimina la colección completa (p. ej. wipe de un Knowledge)."""
        if self._client.collection_exists(collection_name=collection_name):
            self._client.delete_collection(collection_name=collection_name)

    def _ensure_collection(self, name: str, dim: int) -> None:
        qm = self._qm
        if self._client.collection_exists(name):
            return
        self._client.create_collection(
            collection_name=name,
            vectors_config=qm.VectorParams(size=dim, distance=qm.Distance.COSINE),
        )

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
            raise ValueError(
                "QdrantVectorStore requires embeddings (no server-side embedding)."
            )
        dim = len(embeddings[0]) if embeddings and embeddings[0] else 0
        if dim <= 0:
            raise ValueError("Invalid embedding dimension.")
        self._ensure_collection(collection, dim)
        payloads: list[dict[str, Any]] = []
        for i in range(len(ids)):
            p: dict[str, Any] = {"text": texts[i]}
            if metadatas and i < len(metadatas) and metadatas[i]:
                p.update(metadatas[i])
            payloads.append(p)
        self._client.upsert(
            collection_name=collection,
            points=[
                self._qm.PointStruct(
                    id=str(ids[i]),
                    vector=embeddings[i],
                    payload=payloads[i],
                )
                for i in range(len(ids))
            ],
        )

    def query(
        self,
        collection: str,
        *,
        query_embedding: list[float],
        top_k: int = 5,
        where: dict[str, Any] | None = None,
    ) -> list[VectorQueryHit]:
        qm = self._qm
        flt = None
        if where:
            flt = qm.Filter(
                must=[
                    qm.FieldCondition(key=str(k), match=qm.MatchValue(value=v))
                    for k, v in where.items()
                ]
            )
        res = self._client.search(
            collection_name=collection,
            query_vector=query_embedding,
            limit=max(1, min(int(top_k), 50)),
            query_filter=flt,
            with_payload=True,
        )
        hits: list[VectorQueryHit] = []
        for p in res:
            payload = dict(p.payload or {})
            doc = payload.pop("text", None)
            hits.append(
                VectorQueryHit(
                    id=str(p.id),
                    score=float(p.score or 0.0),
                    document=str(doc) if doc is not None else None,
                    metadata=payload,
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
        qm = self._qm
        if ids:
            self._client.delete(
                collection_name=collection,
                points_selector=qm.PointIdsList(points=[str(i) for i in ids]),
            )
            return
        if where:
            flt = qm.Filter(
                must=[
                    qm.FieldCondition(key=str(k), match=qm.MatchValue(value=v))
                    for k, v in where.items()
                ]
            )
            self._client.delete(
                collection_name=collection,
                points_selector=qm.FilterSelector(filter=flt),
            )


def get_vector_store() -> VectorStore:
    """
    Obtiene el backend desde `app_settings` (configurable en UI).
    Fallback seguro a Chroma si hay error leyendo la BD.
    """
    try:
        SessionLocal = get_session_local()
        db = SessionLocal()
        try:
            row = get_app_settings(db)
            backend = (row.vector_store_backend or "chroma").strip().lower()
            if backend == "qdrant":
                logfire.info("vector store backend: qdrant")
                return QdrantVectorStore(
                    url=str(row.qdrant_url or "").strip() or "http://localhost:6333",
                    api_key=None,
                )
            logfire.info("vector store backend: chroma")
            return ChromaVectorStore(
                persist_dir=str(row.chroma_persist_dir or "").strip() or "./data/chroma"
            )
        finally:
            db.close()
    except Exception:
        logfire.warning(
            "vector store backend config unavailable; falling back to chroma"
        )
        return ChromaVectorStore(persist_dir="./data/chroma")
