"""CRUD data retrievers (knowledge ↔ datasource sync)."""

from __future__ import annotations

import logfire
from sqlalchemy.orm import Session

from backend.models.data_retriever import DataRetriever
from backend.models.datasource import Datasource
from backend.models.knowledge import Knowledge
from backend.schemas.data_retriever import DataRetrieverCreate, DataRetrieverUpdate
from backend.services.audit_service import append_audit_event


# Mapping: retriever type → compatible datasource types
_RETRIEVER_DS_COMPAT = {
    "sql": {"sql"},
    "file": {"git", "sharepoint", "sharepoint-graph", "drive", "s3", "smb"},
}


class DataRetrieverValidationError(ValueError):
    """Raised when business rules for data retrievers are violated."""


@logfire.instrument("list_data_retrievers")
def list_data_retrievers(
    db: Session,
    knowledge_id: int | None = None,
    datasource_id: int | None = None,
    skip: int = 0,
    limit: int = 200,
) -> list[DataRetriever]:
    query = db.query(DataRetriever)
    if knowledge_id is not None:
        query = query.filter(DataRetriever.knowledge_id == knowledge_id)
    if datasource_id is not None:
        query = query.filter(DataRetriever.datasource_id == datasource_id)
    return (
        query.order_by(DataRetriever.name.asc())
        .offset(skip)
        .limit(limit)
        .all()
    )


@logfire.instrument("get_data_retriever")
def get_data_retriever(db: Session, retriever_id: int) -> DataRetriever | None:
    return db.query(DataRetriever).filter(DataRetriever.id == retriever_id).first()


def _validate_create(db: Session, data: DataRetrieverCreate) -> None:
    """Business-rule validation before create."""
    datasource = db.query(Datasource).filter(Datasource.id == data.datasource_id).first()
    if not datasource:
        raise DataRetrieverValidationError(
            f"Datasource with id={data.datasource_id} not found"
        )

    knowledge = db.query(Knowledge).filter(Knowledge.id == data.knowledge_id).first()
    if not knowledge:
        raise DataRetrieverValidationError(
            f"Knowledge with id={data.knowledge_id} not found"
        )

    allowed = _RETRIEVER_DS_COMPAT.get(data.type, set())
    if datasource.type not in allowed:
        raise DataRetrieverValidationError(
            f"Retriever type '{data.type}' is not compatible with datasource type "
            f"'{datasource.type}'. Allowed: {allowed}"
        )


@logfire.instrument("create_data_retriever")
def create_data_retriever(db: Session, data: DataRetrieverCreate) -> DataRetriever:
    _validate_create(db, data)

    row = DataRetriever(
        name=data.name,
        type=data.type,
        datasource_id=data.datasource_id,
        knowledge_id=data.knowledge_id,
        content_columns=data.content_columns,
        incremental=data.incremental,
        enabled=data.enabled,
        sql_query=data.sql_query if data.type == "sql" else None,
        incremental_sql_query=data.incremental_sql_query if data.type == "sql" else None,
        folder_path=data.folder_path if data.type == "file" else None,
        file_pattern=data.file_pattern if data.type == "file" else None,
        recursive=data.recursive if data.type == "file" else False,
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    append_audit_event(
        db,
        event_kind="data_retriever",
        action="create",
        resource_type="data_retriever",
        resource_id=str(row.id),
        detail={"name": row.name, "type": row.type, "datasource_id": row.datasource_id, "knowledge_id": row.knowledge_id},
    )
    return row


@logfire.instrument("update_data_retriever")
def update_data_retriever(
    db: Session, retriever_id: int, data: DataRetrieverUpdate
) -> DataRetriever | None:
    row = get_data_retriever(db, retriever_id)
    if not row:
        return None

    patch = data.model_dump(exclude_unset=True)

    # Reject changes to type, datasource_id, knowledge_id
    for forbidden in ("type", "datasource_id", "knowledge_id"):
        if forbidden in patch:
            raise DataRetrieverValidationError(
                f"Cannot change {forbidden} on an existing data retriever"
            )

    for k, v in patch.items():
        setattr(row, k, v)

    db.commit()
    db.refresh(row)
    append_audit_event(
        db,
        event_kind="data_retriever",
        action="update",
        resource_type="data_retriever",
        resource_id=str(row.id),
        detail={"name": row.name, "type": row.type},
    )
    return row


def get_data_retriever_count_for_knowledge(db: Session, knowledge_id: int) -> int:
    return (
        db.query(DataRetriever)
        .filter(DataRetriever.knowledge_id == knowledge_id)
        .count()
    )


@logfire.instrument("delete_data_retriever")
def delete_data_retriever(db: Session, retriever_id: int) -> bool:
    row = get_data_retriever(db, retriever_id)
    if not row:
        return False

    count = get_data_retriever_count_for_knowledge(db, row.knowledge_id)
    if count <= 1:
        raise DataRetrieverValidationError(
            "Cannot delete the last data retriever associated with a knowledge base"
        )

    detail = {"name": row.name, "type": row.type}
    db.delete(row)
    db.commit()
    append_audit_event(
        db,
        event_kind="data_retriever",
        action="delete",
        resource_type="data_retriever",
        resource_id=str(retriever_id),
        detail=detail,
    )
    return True
