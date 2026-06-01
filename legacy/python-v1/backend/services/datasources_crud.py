"""CRUD datasources (SQLite / PostgreSQL app)."""

from __future__ import annotations

import logfire
from sqlalchemy.orm import Session

from backend.models.datasource import Datasource
from backend.schemas.datasource import DatasourceCreate, DatasourceUpdate
from backend.services.audit_service import append_audit_event
from backend.services.datasource_validation import validate_datasource_config


@logfire.instrument("list_datasources")
def list_datasources(db: Session, skip: int = 0, limit: int = 200) -> list[Datasource]:
    return (
        db.query(Datasource)
        .order_by(Datasource.name.asc())
        .offset(skip)
        .limit(limit)
        .all()
    )


@logfire.instrument("get_datasource")
def get_datasource(db: Session, ds_id: int) -> Datasource | None:
    return db.query(Datasource).filter(Datasource.id == ds_id).first()


@logfire.instrument("get_datasource_by_name")
def get_datasource_by_name(db: Session, name: str) -> Datasource | None:
    s = (name or "").strip()
    if not s:
        return None
    return db.query(Datasource).filter(Datasource.name == s).first()


def get_datasource_by_sofia_id(db: Session, sid: str) -> Datasource | None:
    s = (sid or "").strip()
    if not s:
        return None
    return db.query(Datasource).filter(Datasource.sofia_source_id == s).first()


@logfire.instrument("create_datasource")
def create_datasource(db: Session, data: DatasourceCreate) -> Datasource:
    validate_datasource_config(data.type, data.config)
    row = Datasource(
        name=data.name,
        type=data.type,
        config=dict(data.config),
        enabled=data.enabled,
        note=data.note,
        sofia_source_id=(data.sofia_source_id or "").strip() or None,
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    append_audit_event(
        db,
        event_kind="datasource",
        action="create",
        resource_type="datasource",
        resource_id=str(row.id),
        detail={"name": row.name, "type": row.type},
    )
    return row


@logfire.instrument("update_datasource")
def update_datasource(
    db: Session, ds_id: int, data: DatasourceUpdate
) -> Datasource | None:
    row = get_datasource(db, ds_id)
    if not row:
        return None
    patch = data.model_dump(exclude_unset=True)
    new_type = patch.get("type", row.type)
    if "config" in patch and patch["config"] is not None:
        merged_config = dict(patch["config"])
    else:
        merged_config = dict(row.config)
    if "type" in patch or "config" in patch:
        validate_datasource_config(new_type, merged_config)
    for k, v in patch.items():
        if k == "config":
            row.config = merged_config
        else:
            setattr(row, k, v)
    db.commit()
    db.refresh(row)
    append_audit_event(
        db,
        event_kind="datasource",
        action="update",
        resource_type="datasource",
        resource_id=str(row.id),
        detail={"name": row.name, "type": row.type},
    )
    return row


@logfire.instrument("delete_datasource")
def delete_datasource(db: Session, ds_id: int) -> bool:
    row = get_datasource(db, ds_id)
    if not row:
        return False
    detail = {"name": row.name, "type": row.type}
    db.delete(row)
    db.commit()
    append_audit_event(
        db,
        event_kind="datasource",
        action="delete",
        resource_type="datasource",
        resource_id=str(ds_id),
        detail=detail,
    )
    return True
