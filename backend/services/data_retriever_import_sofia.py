"""Importar data retrievers desde export JSON SofIA Admin."""

from __future__ import annotations

import logging
from typing import Any

from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.models.datasource import Datasource
from backend.models.knowledge import Knowledge
from backend.schemas.data_retriever import DataRetrieverCreate
from backend.services.data_retriever_crud import create_data_retriever

logger = logging.getLogger(__name__)


def import_sofia_data_retrievers_export(
    db: Session, body: dict[str, Any]
) -> dict[str, Any]:
    """
    Importa data retrievers desde JSON exportado en SofIA Admin.
    Espera estructura: `_metadata` + `data_retrievers` (lista).
    Requiere que existan datasources y knowledges con los ids indicados.
    """
    rows = body.get("data_retrievers")
    if not isinstance(rows, list):
        raise ValueError("Invalid SofIA export: expected top-level 'data_retrievers' array.")

    created = 0
    skipped_duplicate_names: list[str] = []
    failed: list[str] = []

    for raw in rows:
        if not isinstance(raw, dict):
            continue
        name = (raw.get("name") or "").strip()
        dtype = (raw.get("type") or "").strip()
        datasource_id = raw.get("datasource_id")
        knowledge_id = raw.get("knowledge_id")

        if not name:
            failed.append("?: missing name")
            continue
        if dtype not in {"sql", "file"}:
            failed.append(f"{name}: unsupported type {dtype!r}")
            continue
        if not isinstance(datasource_id, int) or not isinstance(knowledge_id, int):
            failed.append(f"{name}: missing datasource_id or knowledge_id")
            continue

        # Verify references exist
        ds = db.query(Datasource).filter(Datasource.id == datasource_id).first()
        if not ds:
            failed.append(f"{name}: datasource_id={datasource_id} not found")
            continue
        kb = db.query(Knowledge).filter(Knowledge.id == knowledge_id).first()
        if not kb:
            failed.append(f"{name}: knowledge_id={knowledge_id} not found")
            continue

        try:
            payload = DataRetrieverCreate(
                name=name,
                type=dtype,
                datasource_id=datasource_id,
                knowledge_id=knowledge_id,
                content_columns=raw.get("content_columns"),
                incremental=bool(raw.get("incremental", False)),
                enabled=bool(raw.get("enabled", True)),
                sql_query=raw.get("sql_query") if dtype == "sql" else None,
                incremental_sql_query=raw.get("incremental_sql_query") if dtype == "sql" else None,
                folder_path=raw.get("folder_path") if dtype == "file" else None,
                file_pattern=raw.get("file_pattern") if dtype == "file" else None,
                recursive=bool(raw.get("recursive", False)) if dtype == "file" else False,
            )
            create_data_retriever(db, payload)
            created += 1
        except IntegrityError:
            db.rollback()
            skipped_duplicate_names.append(name)
        except Exception as e:
            db.rollback()
            logger.exception("SofIA data retriever import failed for %r", name)
            failed.append(f"{name}: {e}")

    return {
        "created": created,
        "skipped_duplicate_names": skipped_duplicate_names,
        "failed": failed,
    }
