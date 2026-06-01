"""Sync pipeline: data retriever → datasource → knowledge documents → ingest."""

from __future__ import annotations

import json
import logging
from datetime import UTC, datetime
from typing import Any

import logfire
from sqlalchemy.orm import Session

from backend.models.data_retriever import DataRetriever
from backend.models.knowledge import Knowledge, KnowledgeDocument
from backend.schemas.data_retriever import DataRetrieverSyncResponse
from backend.services.connector import Connector
from backend.services.data_retriever_crud import get_data_retriever
from backend.services.knowledge_crud import delete_document
from backend.services.knowledge_ingest import ingest_knowledge_document
from backend.services.knowledge_storage import (
    normalize_file_storage_preference,
    persist_uploaded_bytes,
)
from backend.services.knowledge_text import extract_text_from_document

logger = logging.getLogger(__name__)

_MAX_ERRORS_BEFORE_DISABLE = 5
_SYNCABLE_SUFFIXES = (".txt", ".md", ".markdown", ".pdf", ".json")


@logfire.instrument("run_data_retriever_sync")
async def run_data_retriever_sync(
    db: Session,
    retriever_id: int,
    mode: str = "full",
) -> DataRetrieverSyncResponse:
    """Orquesta: retriever → conector → documento knowledge → ingest.

    Args:
        db: Sesión SQLAlchemy.
        retriever_id: ID del data retriever.
        mode: 'full' o 'incremental'.

    Returns:
        DataRetrieverSyncResponse con resultado.
    """
    retriever = get_data_retriever(db, retriever_id)
    if not retriever:
        raise ValueError(f"Data retriever {retriever_id} not found")

    if not retriever.enabled:
        raise ValueError(f"Data retriever {retriever_id} is disabled")

    if not retriever.datasource.enabled:
        raise ValueError(f"Datasource {retriever.datasource_id} is disabled")

    # Actualizar estado a 'pending'
    retriever.last_sync_status = "pending"
    retriever.last_execution = datetime.now(UTC)
    db.commit()
    db.refresh(retriever)

    try:
        if retriever.type == "sql":
            result = await _sync_sql(db, retriever)
        elif retriever.type == "file":
            result = await _sync_file(db, retriever)
        else:
            raise ValueError(f"Unknown retriever type: {retriever.type}")

        # Éxito
        retriever.last_sync_status = "success"
        retriever.error_count = 0
        retriever.last_error_message = None
        db.commit()
        return DataRetrieverSyncResponse(
            ok=True,
            documents_created=result.get("created", 0),
            documents_updated=result.get("updated", 0),
            documents_failed=result.get("failed", 0),
            message=result.get("message"),
        )

    except Exception as exc:
        logger.exception("Sync failed for data retriever %s", retriever_id)
        retriever.last_sync_status = "error"
        retriever.error_count = (retriever.error_count or 0) + 1
        retriever.last_error_message = str(exc)[:2000]
        db.commit()

        # Auto-disable tras N errores
        if retriever.error_count >= _MAX_ERRORS_BEFORE_DISABLE:
            retriever.enabled = False
            db.commit()
            logger.warning(
                "Auto-disabled data retriever %s after %s errors",
                retriever_id,
                retriever.error_count,
            )

        return DataRetrieverSyncResponse(
            ok=False,
            documents_created=0,
            documents_updated=0,
            documents_failed=0,
            message=str(exc)[:2000],
        )


async def _sync_sql(db: Session, retriever: DataRetriever) -> dict[str, Any]:
    """Sync SQL datasource: ejecuta query → crea un documento por fila."""
    connector = Connector.from_type("sql")
    assert isinstance(connector, type(Connector.from_type("sql")))
    from backend.services.connector import SqlConnector

    assert isinstance(connector, SqlConnector)

    rows = await connector.query(
        retriever.datasource,
        retriever.sql_query or "",
        retriever.content_columns,
    )

    knowledge = db.get(Knowledge, retriever.knowledge_id)
    if not knowledge:
        raise ValueError(f"Knowledge {retriever.knowledge_id} not found")

    created = 0
    updated = 0
    failed = 0
    errors: list[str] = []

    for i, row in enumerate(rows):
        try:
            # Montar contenido desde las columnas indicadas
            content_parts: list[str] = []
            if retriever.content_columns:
                for col in retriever.content_columns:
                    val = row.get(col)
                    if val is not None:
                        content_parts.append(str(val))
            else:
                # Todas las columnas excepto las que parecen metadatos
                for k, v in row.items():
                    if v is not None:
                        content_parts.append(f"{k}: {v}")

            content = "\n".join(content_parts)
            if not content.strip():
                continue

            # Construir un identificador único para dedup (si hay PK)
            pk_val = json.dumps(row, sort_keys=True, default=str)
            source_uri = f"sql-datasource:{retriever.datasource_id}:{pk_val}"

            # Buscar si ya existe por source_uri
            existing = (
                db.query(KnowledgeDocument)
                .filter(
                    KnowledgeDocument.knowledge_id == retriever.knowledge_id,
                    KnowledgeDocument.source_uri == source_uri,
                )
                .first()
            )

            if existing and not retriever.incremental:
                # Reemplazar en modo full
                delete_document(db, retriever.knowledge_id, existing.id)
                existing = None

            elif existing and retriever.incremental:
                # En incremental, no hacemos nada si ya existe
                continue

            doc = KnowledgeDocument(
                knowledge_id=retriever.knowledge_id,
                filename=f"row_{i + 1}.txt",
                content_type="text/plain",
                body=content.encode("utf-8"),
                status="pending",
                source_uri=source_uri,
            )
            db.add(doc)
            storage_pref = normalize_file_storage_preference(
                getattr(knowledge, "document_file_storage", None)
            )
            db.flush()
            persist_uploaded_bytes(db, doc, doc.body, preference=storage_pref)
            db.commit()
            db.refresh(doc)

            await ingest_knowledge_document(db, doc.id)
            db.refresh(doc)
            if doc.status == "ready":
                if existing:
                    updated += 1
                else:
                    created += 1
            else:
                failed += 1
                errors.append(f"row_{i + 1}: ingest status={doc.status}")

        except Exception as exc:
            failed += 1
            errors.append(f"row_{i + 1}: {exc}")
            continue

    return {
        "created": created,
        "updated": updated,
        "failed": failed,
        "message": "; ".join(errors) if errors else None,
    }


async def _sync_file(db: Session, retriever: DataRetriever) -> dict[str, Any]:
    """Sync file datasource: descarga ficheros → crea documentos knowledge."""
    connector = Connector.from_type(retriever.datasource.type)

    downloaded = await connector.download(
        retriever.datasource,
        retriever.folder_path or "",
        retriever.file_pattern or "*",
        retriever.recursive or False,
    )

    knowledge = db.get(Knowledge, retriever.knowledge_id)
    if not knowledge:
        raise ValueError(f"Knowledge {retriever.knowledge_id} not found")

    created = 0
    updated = 0
    failed = 0
    errors: list[str] = []

    for file in downloaded:
        fn = file.name
        try:
            # Validar que es procesable
            _validate_file_content(file.content, file.content_type, fn)
        except ValueError as e:
            failed += 1
            errors.append(f"{fn}: {e}")
            continue

        source_uri = file.source_uri or f"file-datasource:{retriever.datasource_id}:{fn}"

        existing = (
            db.query(KnowledgeDocument)
            .filter(
                KnowledgeDocument.knowledge_id == retriever.knowledge_id,
                KnowledgeDocument.source_uri == source_uri,
            )
            .first()
        )

        if existing and not retriever.incremental:
            delete_document(db, retriever.knowledge_id, existing.id)
            existing = None
        elif existing and retriever.incremental:
            continue

        doc = KnowledgeDocument(
            knowledge_id=retriever.knowledge_id,
            filename=fn,
            content_type=file.content_type or _guess_content_type(fn),
            body=file.content,
            status="pending",
            source_uri=source_uri,
        )
        db.add(doc)
        storage_pref = normalize_file_storage_preference(
            getattr(knowledge, "document_file_storage", None)
        )
        try:
            db.flush()
            persist_uploaded_bytes(db, doc, file.content, preference=storage_pref)
            db.commit()
            db.refresh(doc)

            await ingest_knowledge_document(db, doc.id)
            db.refresh(doc)
            if doc.status == "ready":
                if existing:
                    updated += 1
                else:
                    created += 1
            else:
                failed += 1
                errors.append(f"{fn}: ingest status={doc.status}")
        except ValueError as e:
            db.rollback()
            failed += 1
            errors.append(f"{fn}: persist failed — {e}")
            continue

    return {
        "created": created,
        "updated": updated,
        "failed": failed,
        "message": f"Synced {len(downloaded)} files" if not errors else "; ".join(errors),
    }


def _validate_file_content(raw: bytes, content_type: str | None, filename: str) -> None:
    """Valida que el archivo sea procesable."""
    if not raw or len(raw) <= 0:
        raise ValueError("Empty file")
    # Solo validar por sufijo
    name = filename.lower()
    if any(name.endswith(ext) for ext in _SYNCABLE_SUFFIXES):
        return
    # Intentar extraer texto para validar
    try:
        extract_text_from_document(raw, content_type, filename)
    except ValueError as e:
        raise ValueError(f"Unsupported file type: {e}") from e


def _guess_content_type(filename: str) -> str | None:
    name = filename.lower()
    if name.endswith(".pdf"):
        return "application/pdf"
    if name.endswith(".json"):
        return "application/json"
    if name.endswith((".md", ".markdown")):
        return "text/markdown"
    if name.endswith(".txt"):
        return "text/plain"
    return None
