"""
Catálogo de conexión PostgreSQL y topología primary/replica.

Estas tablas viven siempre en el SQLite configurado por DATABASE_URL (fichero local),
incluso cuando el motor principal de la aplicación es PostgreSQL.
"""

from __future__ import annotations

import datetime as dt

from sqlalchemy import Boolean, DateTime, ForeignKey, Integer, String, Text
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import BaseCatalog


class ExternalDatabaseConnection(BaseCatalog):
    """
    Conexión PostgreSQL externa (credenciales cifradas).
    """

    __tablename__ = "external_database_connections"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, nullable=False)
    host: Mapped[str] = mapped_column(String(512), nullable=False)
    port: Mapped[int] = mapped_column(Integer, nullable=False, default=5432)
    db_user: Mapped[str] = mapped_column("db_user", String(256), nullable=False)
    password_encrypted: Mapped[str] = mapped_column(Text, nullable=False, default="")
    database: Mapped[str] = mapped_column(String(256), nullable=False)
    sslmode: Mapped[str] = mapped_column(String(32), nullable=False, default="prefer")
    last_test_ok: Mapped[bool | None] = mapped_column(Boolean, nullable=True)
    last_test_message: Mapped[str | None] = mapped_column(Text, nullable=True)
    created_at: Mapped[dt.datetime] = mapped_column(
        DateTime(timezone=True),
        nullable=False,
        default=lambda: dt.datetime.now(dt.UTC),
    )


class DatabaseTopology(BaseCatalog):
    """
    Fila única (id=1): qué motor es primary y opciones de replicación.
    """

    __tablename__ = "database_topology"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)  # siempre 1
    # primary: sqlite = fichero local; postgresql = ExternalDatabaseConnection
    primary_kind: Mapped[str] = mapped_column(
        String(32), nullable=False, default="sqlite"
    )
    external_connection_id: Mapped[int | None] = mapped_column(
        Integer,
        ForeignKey("external_database_connections.id", ondelete="SET NULL"),
        nullable=True,
    )
    replication_enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, default=False
    )
    replication_interval_seconds: Mapped[int] = mapped_column(
        Integer, nullable=False, default=3600
    )
    last_replication_at: Mapped[dt.datetime | None] = mapped_column(
        DateTime(timezone=True), nullable=True
    )
    last_replication_message: Mapped[str | None] = mapped_column(Text, nullable=True)
    last_replication_rows: Mapped[int | None] = mapped_column(Integer, nullable=True)
    updated_at: Mapped[dt.datetime | None] = mapped_column(
        DateTime(timezone=True),
        nullable=True,
        onupdate=lambda: dt.datetime.now(dt.UTC),
    )


class SystemConfig(BaseCatalog):
    """Configuración de sistema (clave de cifrado, etc.). Fila única por key."""

    __tablename__ = "system_config"

    key: Mapped[str] = mapped_column(String(64), primary_key=True)
    value: Mapped[str] = mapped_column(Text, nullable=False, default="")
