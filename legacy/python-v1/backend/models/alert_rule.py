"""
Reglas de alerta (email): condición + umbrales + routing.

Diseño: reglas pequeñas con `type` + `config_json` (para extensibilidad).
"""

from __future__ import annotations

from datetime import datetime

from sqlalchemy import Boolean, DateTime, Integer, String, Text, func
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class AlertRule(Base):
    __tablename__ = "alert_rules"

    id: Mapped[int] = mapped_column(Integer, primary_key=True, autoincrement=True)
    name: Mapped[str] = mapped_column(String(128), nullable=False)
    enabled: Mapped[bool] = mapped_column(Boolean, nullable=False, server_default="1")
    severity: Mapped[str] = mapped_column(
        String(16), nullable=False, server_default="warning"
    )  # info | warning | critical
    type: Mapped[str] = mapped_column(
        String(64), nullable=False
    )  # db_size_gb, readiness_check, ...

    # JSON con parámetros específicos de la regla (evita proliferación de columnas).
    config_json: Mapped[str] = mapped_column(Text, nullable=False, default="{}")

    # Periodicidad de evaluación por regla (segundos).
    schedule_seconds: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="60"
    )
    # Condición debe mantenerse N segundos antes de disparar (debounce).
    for_seconds: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="0"
    )
    # Mínimo entre notificaciones mientras siga firing.
    cooldown_seconds: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="3600"
    )

    to_emails_csv: Mapped[str] = mapped_column(Text, nullable=False, default="")
    cc_emails_csv: Mapped[str] = mapped_column(Text, nullable=False, default="")

    created_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now()
    )
    updated_at: Mapped[datetime | None] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )
