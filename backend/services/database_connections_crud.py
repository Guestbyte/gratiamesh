"""CRUD para conexiones PostgreSQL externas (tablas de catálogo)."""

from __future__ import annotations

from sqlalchemy.orm import Session

from backend.core.crypto_secrets import decrypt_secret, encrypt_secret
from backend.models.catalog import DatabaseTopology, ExternalDatabaseConnection
from backend.schemas.database_cluster import (
    ExternalDatabaseConnectionCreate,
    ExternalDatabaseConnectionUpdate,
)
from backend.services.database_topology import (
    build_postgres_url,
    get_or_create_topology,
)
from backend.services.db_replication import test_postgres_url


def list_connections(db: Session) -> list[ExternalDatabaseConnection]:
    return (
        db.query(ExternalDatabaseConnection)
        .order_by(ExternalDatabaseConnection.id.asc())
        .all()
    )


def get_connection(db: Session, cid: int) -> ExternalDatabaseConnection | None:
    return db.get(ExternalDatabaseConnection, cid)


def create_connection(
    db: Session, body: ExternalDatabaseConnectionCreate
) -> ExternalDatabaseConnection:
    row = ExternalDatabaseConnection(
        name=body.name.strip(),
        host=body.host.strip(),
        port=body.port,
        db_user=body.db_user.strip(),
        password_encrypted=encrypt_secret(body.password),
        database=body.database.strip(),
        sslmode=(body.sslmode or "prefer").strip(),
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return row


def update_connection(
    db: Session, cid: int, body: ExternalDatabaseConnectionUpdate
) -> ExternalDatabaseConnection | None:
    row = get_connection(db, cid)
    if not row:
        return None
    if body.name is not None:
        row.name = body.name.strip()
    if body.host is not None:
        row.host = body.host.strip()
    if body.port is not None:
        row.port = body.port
    if body.db_user is not None:
        row.db_user = body.db_user.strip()
    if body.password is not None and body.password.strip():
        row.password_encrypted = encrypt_secret(body.password.strip())
    if body.database is not None:
        row.database = body.database.strip()
    if body.sslmode is not None:
        row.sslmode = body.sslmode.strip()
    db.commit()
    db.refresh(row)
    return row


def delete_connection(db: Session, cid: int) -> bool:
    row = get_connection(db, cid)
    if not row:
        return False
    topo = get_or_create_topology(db)
    if topo.external_connection_id == cid:
        topo.external_connection_id = None
    db.delete(row)
    db.commit()
    return True


def test_saved_connection(db: Session, cid: int) -> tuple[bool, str]:
    row = get_connection(db, cid)
    if not row:
        return False, "Connection not found"
    pwd = decrypt_secret(row.password_encrypted or "")
    if not pwd:
        return False, "Password not set"
    url = build_postgres_url(
        host=row.host,
        port=row.port,
        db_user=row.db_user,
        password=pwd,
        database=row.database,
        sslmode=row.sslmode or "prefer",
    )
    ok, msg = test_postgres_url(url)
    row.last_test_ok = ok
    row.last_test_message = msg[:2000] if msg else None
    db.commit()
    return ok, msg


def validate_topology_references(
    db: Session, external_connection_id: int | None
) -> bool:
    if external_connection_id is None:
        return True
    return get_connection(db, external_connection_id) is not None
