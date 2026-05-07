"""Configuración de aplicación (sesión, cookies)."""

from __future__ import annotations

from typing import Any

from backend.core.concurrency import clamp_upstream_limit, configure_upstream_pools
from backend.core.logging_config import (
    apply_application_log_level,
    normalize_application_log_level,
)
from backend.models.app_settings import AppSettings
from backend.services.llm_provider_defaults_storage import (
    dump_llm_provider_defaults_json,
    parse_llm_provider_defaults_json,
)


def get_app_settings(db) -> AppSettings:
    """Fila singleton id=1; crea con defaults si no existe."""
    row = db.query(AppSettings).filter(AppSettings.id == 1).first()
    if not row:
        row = AppSettings(
            id=1,
            app_display_name="SofIA",
            auth_session_ttl_hours=24,
            auth_cookie_secure=False,
            max_concurrent_upstream=200,
            max_concurrent_upstream_embedding=80,
            max_daily_tokens_global=0,
            max_daily_tokens_per_user=0,
            max_daily_tokens_per_agent=0,
            max_daily_tokens_per_llm=0,
        )
        db.add(row)
        db.commit()
        db.refresh(row)
    return row


def get_llm_provider_defaults_from_row(row: AppSettings) -> dict[str, dict[str, Any]]:
    raw = getattr(row, "llm_provider_defaults_json", None)
    return parse_llm_provider_defaults_json(raw if isinstance(raw, str) else None)


def update_app_settings(
    db,
    app_display_name: str | None = None,
    auth_session_ttl_hours: int | None = None,
    auth_cookie_secure: bool | None = None,
    vector_store_backend: str | None = None,
    chroma_persist_dir: str | None = None,
    qdrant_url: str | None = None,
    llm_provider_defaults: dict[str, Any] | None = None,
    langfuse_enabled: bool | None = None,
    langfuse_host: str | None = None,
    langfuse_public_key: str | None = None,
    langfuse_secret_key: str | None = None,
    max_concurrent_upstream: int | None = None,
    application_log_level: str | None = None,
    langsmith_enabled: bool | None = None,
    langsmith_api_url: str | None = None,
    langsmith_api_key: str | None = None,
    langsmith_project: str | None = None,
    langsmith_workspace_id: str | None = None,
    metrics_token: str | None = None,
    max_concurrent_upstream_embedding: int | None = None,
    max_daily_tokens_global: int | None = None,
    max_daily_tokens_per_user: int | None = None,
    max_daily_tokens_per_agent: int | None = None,
    max_daily_tokens_per_llm: int | None = None,
    email_provider: str | None = None,
    email_from_name: str | None = None,
    email_from_email: str | None = None,
    smtp_host: str | None = None,
    smtp_port: int | None = None,
    smtp_username: str | None = None,
    smtp_password: str | None = None,
    smtp_use_tls: bool | None = None,
    sendgrid_api_key: str | None = None,
    resend_api_key: str | None = None,
    pg_pool_size: int | None = None,
    pg_max_overflow: int | None = None,
    pg_pool_recycle: int | None = None,
) -> AppSettings:
    row = get_app_settings(db)
    if app_display_name is not None:
        name = str(app_display_name).strip() or "SofIA"
        row.app_display_name = name[:128]
    if auth_session_ttl_hours is not None:
        row.auth_session_ttl_hours = max(1, min(auth_session_ttl_hours, 720))
    if auth_cookie_secure is not None:
        row.auth_cookie_secure = auth_cookie_secure
    if vector_store_backend is not None:
        v = str(vector_store_backend).strip().lower()
        if v not in {"chroma", "qdrant"}:
            v = "chroma"
        row.vector_store_backend = v
    if chroma_persist_dir is not None:
        p = str(chroma_persist_dir).strip() or "./data/chroma"
        row.chroma_persist_dir = p[:255]
    if qdrant_url is not None:
        u = str(qdrant_url).strip() or "http://localhost:6333"
        row.qdrant_url = u[:255]
    if llm_provider_defaults is not None:
        row.llm_provider_defaults_json = dump_llm_provider_defaults_json(
            llm_provider_defaults
        )
    if langfuse_enabled is not None:
        row.langfuse_enabled = bool(langfuse_enabled)
        if row.langfuse_enabled:
            row.langsmith_enabled = False
    if langfuse_host is not None:
        h = str(langfuse_host).strip() or "http://localhost:3000"
        row.langfuse_host = h[:512]
    if langfuse_public_key is not None:
        pk = str(langfuse_public_key).strip()
        row.langfuse_public_key = pk[:512] if pk else None
    if langfuse_secret_key is not None:
        sk = str(langfuse_secret_key).strip()
        row.langfuse_secret_key = sk[:512] if sk else None
    if langsmith_enabled is not None:
        row.langsmith_enabled = bool(langsmith_enabled)
        if row.langsmith_enabled:
            row.langfuse_enabled = False
    if langsmith_api_url is not None:
        u = str(langsmith_api_url).strip() or "https://api.smith.langchain.com"
        row.langsmith_api_url = u[:512]
    if langsmith_api_key is not None:
        ak = str(langsmith_api_key).strip()
        row.langsmith_api_key = ak[:512] if ak else None
    if langsmith_project is not None:
        p = str(langsmith_project).strip() or "default"
        row.langsmith_project = p[:256]
    if langsmith_workspace_id is not None:
        w = str(langsmith_workspace_id).strip()
        row.langsmith_workspace_id = w[:128] if w else None
    if metrics_token is not None:
        t = str(metrics_token).strip()
        row.metrics_token = t[:256] if t else None
    if email_provider is not None:
        p = str(email_provider).strip().lower()
        if p not in {"disabled", "smtp", "sendgrid", "resend"}:
            p = "disabled"
        row.email_provider = p
    if email_from_name is not None:
        n = str(email_from_name).strip()
        row.email_from_name = n[:128] if n else None
    if email_from_email is not None:
        e = str(email_from_email).strip()
        row.email_from_email = e[:256] if e else None
    if smtp_host is not None:
        h = str(smtp_host).strip()
        row.smtp_host = h[:255] if h else None
    if smtp_port is not None:
        try:
            row.smtp_port = int(smtp_port)
        except Exception:
            row.smtp_port = None
    if smtp_username is not None:
        u = str(smtp_username).strip()
        row.smtp_username = u[:255] if u else None
    if smtp_password is not None:
        from backend.core.crypto_secrets import encrypt_secret

        pw = str(smtp_password).strip()
        row.smtp_password_encrypted = encrypt_secret(pw) if pw else None
    if smtp_use_tls is not None:
        row.smtp_use_tls = bool(smtp_use_tls)
    if sendgrid_api_key is not None:
        from backend.core.crypto_secrets import encrypt_secret

        ak = str(sendgrid_api_key).strip()
        row.sendgrid_api_key_encrypted = encrypt_secret(ak) if ak else None
    if resend_api_key is not None:
        from backend.core.crypto_secrets import encrypt_secret

        ak = str(resend_api_key).strip()
        row.resend_api_key_encrypted = encrypt_secret(ak) if ak else None
    if pg_pool_size is not None:
        row.pg_pool_size = max(1, min(int(pg_pool_size), 500))
    if pg_max_overflow is not None:
        row.pg_max_overflow = max(0, min(int(pg_max_overflow), 500))
    if pg_pool_recycle is not None:
        row.pg_pool_recycle = max(30, min(int(pg_pool_recycle), 3600))
    if row.langfuse_enabled and row.langsmith_enabled:
        row.langsmith_enabled = False
    if max_concurrent_upstream is not None:
        row.max_concurrent_upstream = clamp_upstream_limit(int(max_concurrent_upstream))
    if max_concurrent_upstream_embedding is not None:
        row.max_concurrent_upstream_embedding = clamp_upstream_limit(
            int(max_concurrent_upstream_embedding)
        )
    if max_daily_tokens_global is not None:
        row.max_daily_tokens_global = max(0, int(max_daily_tokens_global))
    if max_daily_tokens_per_user is not None:
        row.max_daily_tokens_per_user = max(0, int(max_daily_tokens_per_user))
    if max_daily_tokens_per_agent is not None:
        row.max_daily_tokens_per_agent = max(0, int(max_daily_tokens_per_agent))
    if max_daily_tokens_per_llm is not None:
        row.max_daily_tokens_per_llm = max(0, int(max_daily_tokens_per_llm))
    if application_log_level is not None:
        row.application_log_level = normalize_application_log_level(
            application_log_level
        )
    db.commit()
    db.refresh(row)
    if (
        max_concurrent_upstream is not None
        or max_concurrent_upstream_embedding is not None
    ):
        configure_upstream_pools(
            row.max_concurrent_upstream,
            int(getattr(row, "max_concurrent_upstream_embedding", None) or 80),
        )
    if application_log_level is not None:
        apply_application_log_level(row.application_log_level)
    return row
