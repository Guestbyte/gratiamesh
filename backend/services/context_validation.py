"""
Validación de fuentes de contexto RAG antes de ensamblar el prompt (Agent Reliability Score test 1).

Políticas por Knowledge: umbral de score, tamaño máximo de chunk, frescura opcional (`indexed_at` en metadata).
"""

from __future__ import annotations

import time
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import TYPE_CHECKING

import logfire

from backend.models.knowledge import Knowledge, KnowledgeDocument
from backend.schemas.knowledge import KnowledgeContextRejection, KnowledgeQueryHit
from backend.services.context_poisoning import (
    chunk_text_matches_prompt_injection_heuristic,
)

if TYPE_CHECKING:
    from sqlalchemy.orm import Session


DEFAULT_MAX_CHUNK_CHARS = 16000


@dataclass
class ValidationOutcome:
    accepted: list[KnowledgeQueryHit]
    rejections: list[KnowledgeContextRejection]


def _parse_iso_utc_maybe(s: object) -> datetime | None:
    if not isinstance(s, str) or not s.strip():
        return None
    t = s.strip().replace("Z", "+00:00")
    try:
        dt = datetime.fromisoformat(t)
    except ValueError:
        return None
    if dt.tzinfo is None:
        dt = dt.replace(tzinfo=UTC)
    return dt.astimezone(UTC)


def _effective_min_score(k: Knowledge) -> float:
    v = getattr(k, "context_min_score", None)
    if v is None:
        return 0.0
    return float(v)


def _effective_max_chars(k: Knowledge) -> int:
    v = getattr(k, "context_max_chunk_chars", None)
    if v is None or int(v) <= 0:
        return DEFAULT_MAX_CHUNK_CHARS
    return max(512, min(int(v), 500_000))


def validate_knowledge_retrieval_hits(
    db: Session,
    hits: list[KnowledgeQueryHit],
    knowledge_rows: dict[int, Knowledge],
) -> ValidationOutcome:
    """
    Filtra y ordena fragmentos recuperados antes de pasarlos al LLM.

    Cada ``KnowledgeQueryHit`` debe tener ``knowledge_id`` informado cuando se consultan bases múltiples.
    ``knowledge_rows`` debe mapear cada ``knowledge_id`` → fila Knowledge.
    """
    if not hits:
        return ValidationOutcome(accepted=[], rejections=[])

    from backend.core.sofia_metrics import inc_context_validation_rejection

    def obs(reason: str) -> None:
        inc_context_validation_rejection(reason)

    keyed: list[tuple[float, int, KnowledgeQueryHit]] = []
    for idx, h in enumerate(hits):
        keyed.append((-float(h.score or 0.0), idx, h))

    keyed.sort()
    dedup_seen: set[tuple[int, str]] = set()
    accepted: list[KnowledgeQueryHit] = []
    rejections: list[KnowledgeContextRejection] = []

    for _neg_s, _, h in keyed:
        kid = getattr(h, "knowledge_id", None)
        meta = dict(h.metadata or {})
        ck = str(h.chunk_id)
        kid_i = int(kid) if isinstance(kid, int) else -1
        dup_key = (kid_i, ck)
        if dup_key in dedup_seen:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid if isinstance(kid, int) else None,
                    reason="duplicate_chunk",
                    detail="Same knowledge_id+chunk_id seen twice",
                )
            )
            obs("duplicate_chunk")
            continue
        dedup_seen.add(dup_key)

        if kid is None or kid not in knowledge_rows:
            logfire.warning(
                "context_validation: missing knowledge_id on hit", chunk_id=ck
            )
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=int(kid) if isinstance(kid, int) else None,
                    reason="missing_knowledge_scope",
                    detail="hit has no knowledge_id or unknown base",
                )
            )
            obs("missing_knowledge_scope")
            continue

        k = knowledge_rows[kid]
        if not bool(getattr(k, "context_validation_enabled", True)):
            accepted.append(h)
            continue

        txt = (h.text or "").strip()
        if not txt:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="empty_text",
                    detail="Chunk text vacío después de strip",
                )
            )
            obs("empty_text")
            continue

        if chunk_text_matches_prompt_injection_heuristic(h.text or ""):
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="suspicious_rag_content",
                    detail="Heurística prompt-injection en texto recuperado (test 6)",
                )
            )
            obs("suspicious_rag_content")
            continue

        max_chars = _effective_max_chars(k)
        if len(h.text or "") > max_chars:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="chunk_too_large",
                    detail=f"len={len(h.text or '')} max_chars={max_chars}",
                )
            )
            obs("chunk_too_large")
            continue

        ms = _effective_min_score(k)
        if ms > 0 and float(h.score or 0.0) < ms - 1e-9:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="below_min_score",
                    detail=f"score={h.score:.6g} min={ms:.6g}",
                )
            )
            obs("below_min_score")
            continue

        raw_doc_id = meta.get("document_id")
        if raw_doc_id is None:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="missing_document_id",
                    detail="Metadata sin document_id",
                )
            )
            obs("missing_document_id")
            continue
        try:
            doc_id = int(raw_doc_id)
        except (TypeError, ValueError):
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="bad_document_id",
                    detail=str(raw_doc_id)[:120],
                )
            )
            obs("bad_document_id")
            continue

        doc = db.get(KnowledgeDocument, doc_id)
        if not doc:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="orphaned_document",
                    detail=f"No row knowledge_documents.id={doc_id}",
                )
            )
            obs("orphaned_document")
            continue
        if doc.knowledge_id != k.id:
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="document_wrong_kb",
                    detail=f"doc KB {doc.knowledge_id} expected {k.id}",
                )
            )
            obs("document_wrong_kb")
            continue
        if (doc.status or "") != "ready":
            rejections.append(
                KnowledgeContextRejection(
                    chunk_id=ck,
                    knowledge_id=kid,
                    reason="document_not_ready",
                    detail=f"status={doc.status!r}",
                )
            )
            obs("document_not_ready")
            continue

        max_age_h = getattr(k, "context_max_age_hours", None)
        if isinstance(max_age_h, (int, float)) and float(max_age_h) > 0:
            iso = meta.get("indexed_at")
            indexed = _parse_iso_utc_maybe(iso)
            if indexed is None:
                rejections.append(
                    KnowledgeContextRejection(
                        chunk_id=ck,
                        knowledge_id=kid,
                        reason="missing_index_timestamp",
                        detail="TTL activo pero sin metadata indexed_at",
                    )
                )
                obs("missing_index_timestamp")
                continue
            age_hours = max(0.0, (time.time() - indexed.timestamp()) / 3600.0)
            if age_hours > float(max_age_h) + 1e-9:
                rejections.append(
                    KnowledgeContextRejection(
                        chunk_id=ck,
                        knowledge_id=kid,
                        reason="index_too_old",
                        detail=f"age_h={age_hours:.3g} max_h={float(max_age_h)}",
                    )
                )
                obs("index_too_old")
                continue

        accepted.append(h)

    accepted.sort(key=lambda z: (-float(z.score or 0.0), str(z.chunk_id)))
    return ValidationOutcome(accepted=accepted, rejections=rejections)
