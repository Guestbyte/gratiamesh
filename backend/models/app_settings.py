"""
Configuración de aplicación (sesión, cookies, etc.). Fila única id=1.
"""

from __future__ import annotations

from datetime import datetime

from sqlalchemy import Boolean, DateTime, Integer, LargeBinary, String, Text, func, text
from sqlalchemy.orm import Mapped, mapped_column

from backend.core.database_bases import Base


class AppSettings(Base):
    """Tabla app_settings: una sola fila (id=1)."""

    __tablename__ = "app_settings"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    # Nombre mostrado en login, pie y títulos (p. ej. "SofIA", "SofIA Light").
    app_display_name: Mapped[str] = mapped_column(
        String(128),
        nullable=False,
        server_default=text("'SofIA'"),
        default="SofIA",
    )
    auth_session_ttl_hours: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="24"
    )
    auth_cookie_secure: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="0"
    )
    vector_store_backend: Mapped[str] = mapped_column(
        String(16), nullable=False, server_default="chroma"
    )
    chroma_persist_dir: Mapped[str] = mapped_column(
        String(255), nullable=False, server_default="./data/chroma"
    )
    qdrant_url: Mapped[str] = mapped_column(
        String(255), nullable=False, server_default="http://localhost:6333"
    )
    # JSON: {"audit_log_retention_prune": true, ...} — true = pausado por el usuario
    scheduled_tasks_pause_json: Mapped[str | None] = mapped_column(Text, nullable=True)
    # Imagen de marca (login + menú): MinIO (purpose avatars), BLOB en BD, o legado en disco
    system_avatar_mime: Mapped[str | None] = mapped_column(String(64), nullable=True)
    system_avatar_backend: Mapped[str | None] = mapped_column(String(16), nullable=True)
    system_avatar_blob: Mapped[bytes | None] = mapped_column(LargeBinary, nullable=True)
    # JSON: defaults globales por proveedor LLM (base_url, api_key, extra) — ver GET /llm/providers.
    llm_provider_defaults_json: Mapped[str | None] = mapped_column(Text, nullable=True)
    # Langfuse (observabilidad): trazas, tokens y coste en el proveedor LLM (POST /raw/.../chat/completions).
    langfuse_enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="0"
    )
    langfuse_host: Mapped[str] = mapped_column(
        String(512),
        nullable=False,
        server_default=text("'http://localhost:3000'"),
        default="http://localhost:3000",
    )
    langfuse_public_key: Mapped[str | None] = mapped_column(String(512), nullable=True)
    langfuse_secret_key: Mapped[str | None] = mapped_column(String(512), nullable=True)
    # LangSmith (observabilidad): trazas vía wrap_openai; excluyente con Langfuse.
    langsmith_enabled: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="0"
    )
    langsmith_api_url: Mapped[str] = mapped_column(
        String(512),
        nullable=False,
        server_default=text("'https://api.smith.langchain.com'"),
        default="https://api.smith.langchain.com",
    )
    langsmith_api_key: Mapped[str | None] = mapped_column(String(512), nullable=True)
    langsmith_project: Mapped[str] = mapped_column(
        String(256),
        nullable=False,
        server_default=text("'default'"),
        default="default",
    )
    langsmith_workspace_id: Mapped[str | None] = mapped_column(
        String(128), nullable=True
    )
    # Llamadas concurrentes máx. a upstream (LLM, httpx); configurable en UI (default 200).
    max_concurrent_upstream: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default=text("200"), default=200
    )
    # Semáforo separado embeddings / sync pesado — no compete con slots de chat (ARS test 20).
    max_concurrent_upstream_embedding: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default=text("80"), default=80
    )
    # Presupuesto tokens/día UTC (ARS test 19). 0 = sin límite en ese ámbito.
    max_daily_tokens_global: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="0", default=0
    )
    max_daily_tokens_per_user: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="0", default=0
    )
    max_daily_tokens_per_agent: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="0", default=0
    )
    max_daily_tokens_per_llm: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default="0", default=0
    )
    # INFO = producción (menos ruido); DEBUG = desarrollo (SQL, más trazas Logfire / stdlib).
    application_log_level: Mapped[str] = mapped_column(
        String(8), nullable=False, server_default=text("'INFO'"), default="INFO"
    )
    # Token opcional para proteger GET /metrics (Prometheus). Si es null/vacío, /metrics queda público.
    metrics_token: Mapped[str | None] = mapped_column(String(256), nullable=True)

    # Email delivery para alertas (rules engine).
    email_provider: Mapped[str] = mapped_column(
        String(16),
        nullable=False,
        server_default=text("'disabled'"),
        default="disabled",
    )  # disabled | smtp | sendgrid | resend
    email_from_name: Mapped[str | None] = mapped_column(String(128), nullable=True)
    email_from_email: Mapped[str | None] = mapped_column(String(256), nullable=True)

    # SMTP
    smtp_host: Mapped[str | None] = mapped_column(String(255), nullable=True)
    smtp_port: Mapped[int | None] = mapped_column(Integer, nullable=True)
    smtp_username: Mapped[str | None] = mapped_column(String(255), nullable=True)
    smtp_password_encrypted: Mapped[str | None] = mapped_column(Text, nullable=True)
    smtp_use_tls: Mapped[bool] = mapped_column(
        Boolean, nullable=False, server_default="1"
    )

    # API providers
    sendgrid_api_key_encrypted: Mapped[str | None] = mapped_column(Text, nullable=True)
    resend_api_key_encrypted: Mapped[str | None] = mapped_column(Text, nullable=True)

    # PostgreSQL pool tuning (aplica cuando primary_kind == postgresql)
    pg_pool_size: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default=text("20"), default=20
    )
    pg_max_overflow: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default=text("30"), default=30
    )
    pg_pool_recycle: Mapped[int] = mapped_column(
        Integer, nullable=False, server_default=text("300"), default=300
    )

    updated_at: Mapped[datetime | None] = mapped_column(
        DateTime, server_default=func.now(), onupdate=func.now()
    )
