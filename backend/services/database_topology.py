"""Topología de BD y construcción de URL PostgreSQL."""

from __future__ import annotations

from urllib.parse import quote_plus

from sqlalchemy.orm import Session

from backend.models.catalog import DatabaseTopology


def get_or_create_topology(db: Session) -> DatabaseTopology:
    row = db.get(DatabaseTopology, 1)
    if row is None:
        row = DatabaseTopology(
            id=1,
            primary_kind="sqlite",
            external_connection_id=None,
            replication_enabled=False,
            replication_interval_seconds=3600,
        )
        db.add(row)
        db.commit()
        db.refresh(row)
    return row


def build_postgres_url(
    *,
    host: str,
    port: int,
    db_user: str,
    password: str,
    database: str,
    sslmode: str,
) -> str:
    return (
        f"postgresql+psycopg2://{quote_plus(db_user)}:{quote_plus(password)}"
        f"@{host}:{port}/{quote_plus(database)}?sslmode={quote_plus(sslmode)}"
    )
