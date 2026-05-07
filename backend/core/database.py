"""
Motores SQLAlchemy: SQLite (catálogo + opcionalmente app) y PostgreSQL (app si es primary).

- Catálogo (`BaseCatalog`): conexión PostgreSQL externa y topología; siempre en SQLite (DATABASE_URL).
- App (`Base`): usuarios, LLMs, etc.; vive en SQLite o en PostgreSQL según `database_topology`.

get_session_local() / get_db() → sesión del motor **principal de aplicación**.
get_catalog_session_local() / get_catalog_db() → siempre SQLite (mismas tablas de catálogo).
"""

from __future__ import annotations

from pathlib import Path

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker
from sqlalchemy.pool import StaticPool

from backend.core.config import get_settings
from backend.core.database_bases import Base, BaseCatalog

# Re-export para modelos existentes
__all__ = [
    "Base",
    "BaseCatalog",
    "init_db",
    "reinit_app_engines",
    "get_engine",
    "get_app_engine",
    "get_sqlite_engine",
    "get_postgres_engine",
    "get_session_local",
    "get_db",
    "get_catalog_session_local",
    "get_catalog_db",
]

_sqlite_engine = None
_postgres_engine = None
_app_session_local = None
_catalog_session_local = None


def get_sqlite_engine():
    global _sqlite_engine
    if _sqlite_engine is None:
        raise RuntimeError("Database not initialized. Call init_db() first.")
    return _sqlite_engine


def get_postgres_engine():
    """Motor PostgreSQL si está configurado como primary o destino de réplica; puede ser None."""
    return _postgres_engine


def get_engine():
    """Motor principal de la aplicación (SQLite o PostgreSQL)."""
    eng = get_app_engine()
    if eng is None:
        raise RuntimeError("App engine not initialized.")
    return eng


def get_app_engine():
    """Motor donde viven las tablas de aplicación."""
    global _postgres_engine, _sqlite_engine
    from backend.services.database_topology import get_or_create_topology

    cat = get_catalog_session_local()()
    try:
        topo = get_or_create_topology(cat)
        if topo.primary_kind == "postgresql" and _postgres_engine is not None:
            return _postgres_engine
        return _sqlite_engine
    finally:
        cat.close()


def get_session_local():
    """SessionLocal del motor principal de aplicación."""
    global _app_session_local
    if _app_session_local is None:
        raise RuntimeError("Database not initialized. Call init_db() first.")
    return _app_session_local


def get_catalog_session_local():
    """SessionLocal siempre sobre SQLite (catálogo)."""
    global _catalog_session_local
    if _catalog_session_local is None:
        raise RuntimeError("Database not initialized. Call init_db() first.")
    return _catalog_session_local


def get_db():
    """Dependencia FastAPI: sesión del motor principal."""
    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        yield db
    finally:
        db.close()


def get_catalog_db():
    """Dependencia FastAPI: sesión SQLite para tablas de catálogo."""
    SessionLocal = get_catalog_session_local()
    db = SessionLocal()
    try:
        yield db
    finally:
        db.close()


def _create_sqlite_engine(url: str):
    if url.startswith("sqlite:///"):
        path = url.replace("sqlite:///", "").split("?")[0]
        if path != ":memory:":
            Path(path).parent.mkdir(parents=True, exist_ok=True)
    poolclass = StaticPool if ":memory:" in url else None
    connect_args = {"check_same_thread": False} if "sqlite" in url else {}

    # Para SQLite en archivo, aumentar pool para evitar agotamiento en E2E/dev
    # donde múltiples workers y requests concurrentes saturan el QueuePool default.
    connect_kwargs = {
        "url": url,
        "connect_args": connect_args,
        "poolclass": poolclass,
        "echo": False,
    }
    if ":memory:" not in url:
        connect_kwargs.update(
            pool_size=20,
            max_overflow=30,
            pool_pre_ping=True,
            pool_recycle=300,
        )
    return create_engine(**connect_kwargs)


def _ensure_postgres_engine_from_topology() -> None:
    """Crea o elimina el motor PostgreSQL según conexión registrada y topología."""
    global _postgres_engine
    from backend.core.crypto_secrets import decrypt_secret
    from backend.models.catalog import ExternalDatabaseConnection
    from backend.services.app_settings_service import get_app_settings
    from backend.services.database_topology import (
        build_postgres_url,
        get_or_create_topology,
    )

    if _postgres_engine is not None:
        try:
            _postgres_engine.dispose()
        except Exception:
            pass
        _postgres_engine = None

    cat = get_catalog_session_local()()
    try:
        topo = get_or_create_topology(cat)
        conn_id = topo.external_connection_id
        if not conn_id:
            return
        row = cat.get(ExternalDatabaseConnection, conn_id)
        if not row:
            return
        pwd = decrypt_secret(row.password_encrypted or "")
        if not pwd:
            return
        url = build_postgres_url(
            host=row.host,
            port=row.port,
            db_user=row.db_user,
            password=pwd,
            database=row.database,
            sslmode=row.sslmode or "prefer",
        )
        # Leer pool tuning desde app_settings (catálogo SQLite)
        pool_size = 20
        max_overflow = 30
        pool_recycle = 300
        try:
            settings_row = get_app_settings(cat)
            pool_size = max(
                1, min(int(getattr(settings_row, "pg_pool_size", pool_size)), 500)
            )
            max_overflow = max(
                0, min(int(getattr(settings_row, "pg_max_overflow", max_overflow)), 500)
            )
            pool_recycle = max(
                30,
                min(int(getattr(settings_row, "pg_pool_recycle", pool_recycle)), 3600),
            )
        except Exception:
            pass
        _postgres_engine = create_engine(
            url,
            pool_pre_ping=True,
            pool_size=pool_size,
            max_overflow=max_overflow,
            pool_recycle=pool_recycle,
            echo=False,
        )
    finally:
        cat.close()


def _create_app_tables_on_postgres() -> None:
    """DDL solo de tablas de aplicación en PostgreSQL."""
    global _postgres_engine
    if _postgres_engine is None:
        return
    import backend.models  # noqa: F401 — registra modelos en Base.metadata

    Base.metadata.create_all(bind=_postgres_engine)


def _wire_session_factories() -> None:
    """Asigna _app_session_local según topología."""
    global _app_session_local
    import logfire

    from backend.services.database_topology import get_or_create_topology

    cat = get_catalog_session_local()()
    try:
        topo = get_or_create_topology(cat)
        if topo.primary_kind == "postgresql" and _postgres_engine is not None:
            _app_session_local = sessionmaker(
                autocommit=False, autoflush=False, bind=_postgres_engine
            )
        else:
            if topo.primary_kind == "postgresql" and _postgres_engine is None:
                logfire.warning(
                    "PostgreSQL como primary configurado pero el motor no está disponible; "
                    "usando SQLite hasta que la conexión sea válida."
                )
            _app_session_local = sessionmaker(
                autocommit=False, autoflush=False, bind=_sqlite_engine
            )
    finally:
        cat.close()


def init_db() -> None:
    """Inicializa SQLite (catálogo + app), opcionalmente PostgreSQL, y session factories."""
    global _sqlite_engine, _catalog_session_local, _app_session_local, _postgres_engine

    settings = get_settings()
    url = settings.database_url

    _sqlite_engine = _create_sqlite_engine(url)

    import backend.models.catalog  # noqa: F401
    import backend.models  # noqa: F401

    BaseCatalog.metadata.create_all(bind=_sqlite_engine)
    Base.metadata.create_all(bind=_sqlite_engine)
    _sqlite_migrate_subscriptions_enabled(_sqlite_engine)
    _sqlite_migrate_users_api_key(_sqlite_engine)
    _sqlite_migrate_audit_settings_prune(_sqlite_engine)
    _migrate_app_settings_scheduled_pause(_sqlite_engine)
    _migrate_app_settings_vector_store(_sqlite_engine)
    _migrate_app_settings_system_avatar_mime(_sqlite_engine)
    _migrate_app_settings_system_avatar_storage(_sqlite_engine)
    _migrate_app_settings_app_display_name(_sqlite_engine)
    _migrate_app_settings_llm_provider_defaults(_sqlite_engine)
    _migrate_app_settings_langfuse(_sqlite_engine)
    _migrate_app_settings_max_concurrent_upstream(_sqlite_engine)
    _migrate_app_settings_application_log_level(_sqlite_engine)
    _migrate_app_settings_langsmith(_sqlite_engine)
    _migrate_app_settings_metrics_token(_sqlite_engine)
    _migrate_app_settings_email_delivery(_sqlite_engine)
    _migrate_app_settings_pg_pool(_sqlite_engine)
    _migrate_knowledge_documents_storage(_sqlite_engine)
    _migrate_agents_knowledge_ids(_sqlite_engine)
    _migrate_knowledge_documents_source_uri(_sqlite_engine)
    _migrate_knowledge_context_validation(_sqlite_engine)
    _migrate_knowledges_document_file_storage(_sqlite_engine)
    _migrate_vector_endpoints_catalog(_sqlite_engine)
    _migrate_knowledge_chat_feedback_table(_sqlite_engine)
    _migrate_daily_token_totals_and_app_budget(_sqlite_engine)
    _migrate_dataretrievers_table(_sqlite_engine)
    _migrate_webhooks_table(_sqlite_engine)

    _catalog_session_local = sessionmaker(
        autocommit=False, autoflush=False, bind=_sqlite_engine
    )

    _ensure_postgres_engine_from_topology()
    _create_app_tables_on_postgres()
    if _postgres_engine is not None:
        _migrate_app_settings_scheduled_pause(_postgres_engine)
        _migrate_app_settings_vector_store(_postgres_engine)
        _migrate_app_settings_system_avatar_mime(_postgres_engine)
        _migrate_app_settings_system_avatar_storage(_postgres_engine)
        _migrate_app_settings_app_display_name(_postgres_engine)
        _migrate_app_settings_llm_provider_defaults(_postgres_engine)
        _migrate_app_settings_langfuse(_postgres_engine)
        _migrate_app_settings_max_concurrent_upstream(_postgres_engine)
        _migrate_app_settings_application_log_level(_postgres_engine)
        _migrate_app_settings_langsmith(_postgres_engine)
        _migrate_app_settings_metrics_token(_postgres_engine)
        _migrate_app_settings_email_delivery(_postgres_engine)
        _migrate_app_settings_pg_pool(_postgres_engine)
        _migrate_knowledge_documents_storage(_postgres_engine)
        _migrate_agents_knowledge_ids(_postgres_engine)
        _migrate_knowledge_documents_source_uri(_postgres_engine)
        _migrate_knowledge_context_validation(_postgres_engine)
        _migrate_knowledges_document_file_storage(_postgres_engine)
        _migrate_vector_endpoints_catalog(_postgres_engine)
        _migrate_knowledge_chat_feedback_table(_postgres_engine)
        _migrate_daily_token_totals_and_app_budget(_postgres_engine)
        _migrate_dataretrievers_table(_postgres_engine)
        _migrate_webhooks_table(_postgres_engine)
    _wire_session_factories()


def reinit_app_engines() -> None:
    """
    Vuelve a crear el motor PostgreSQL y la Session de app tras cambiar topología/conexión.
    Llamar desde endpoints de administración tras guardar cambios.
    """
    global _app_session_local, _postgres_engine
    _ensure_postgres_engine_from_topology()
    _create_app_tables_on_postgres()
    if _postgres_engine is not None:
        _migrate_app_settings_scheduled_pause(_postgres_engine)
        _migrate_app_settings_vector_store(_postgres_engine)
        _migrate_app_settings_system_avatar_mime(_postgres_engine)
        _migrate_app_settings_system_avatar_storage(_postgres_engine)
        _migrate_app_settings_app_display_name(_postgres_engine)
        _migrate_app_settings_llm_provider_defaults(_postgres_engine)
        _migrate_app_settings_langfuse(_postgres_engine)
        _migrate_app_settings_max_concurrent_upstream(_postgres_engine)
        _migrate_app_settings_application_log_level(_postgres_engine)
        _migrate_app_settings_langsmith(_postgres_engine)
        _migrate_app_settings_metrics_token(_postgres_engine)
        _migrate_app_settings_email_delivery(_postgres_engine)
        _migrate_app_settings_pg_pool(_postgres_engine)
        _migrate_knowledge_documents_storage(_postgres_engine)
        _migrate_agents_knowledge_ids(_postgres_engine)
        _migrate_knowledge_documents_source_uri(_postgres_engine)
        _migrate_knowledge_context_validation(_postgres_engine)
        _migrate_knowledges_document_file_storage(_postgres_engine)
        _migrate_vector_endpoints_catalog(_postgres_engine)
        _migrate_knowledge_chat_feedback_table(_postgres_engine)
        _migrate_daily_token_totals_and_app_budget(_postgres_engine)
        _migrate_dataretrievers_table(_postgres_engine)
        _migrate_webhooks_table(_postgres_engine)
    _wire_session_factories()


def _migrate_daily_token_totals_and_app_budget(engine) -> None:
    """Tabla daily_token_totals + columnas presupuesto/concurrencia embeddings (ARS 19–20)."""
    from sqlalchemy import inspect, text

    import backend.models.daily_token_totals  # noqa: F401

    from backend.models.daily_token_totals import DailyTokenTotals

    DailyTokenTotals.__table__.create(bind=engine, checkfirst=True)

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = {c["name"] for c in insp.get_columns("app_settings")}
    statements: list[str] = []
    if "max_concurrent_upstream_embedding" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN max_concurrent_upstream_embedding INTEGER NOT NULL DEFAULT 80"
        )
    for col, default in (
        ("max_daily_tokens_global", 0),
        ("max_daily_tokens_per_user", 0),
        ("max_daily_tokens_per_agent", 0),
        ("max_daily_tokens_per_llm", 0),
    ):
        if col not in cols:
            statements.append(
                f"ALTER TABLE app_settings ADD COLUMN {col} INTEGER NOT NULL DEFAULT {default}"
            )
    if not statements:
        return
    with engine.begin() as conn:
        for s in statements:
            conn.execute(text(s))


def _migrate_dataretrievers_table(engine) -> None:
    """Tabla dataretrievers (ARS: paridad SofIA data retrievers)."""
    from sqlalchemy import inspect

    insp = inspect(engine)
    if insp.has_table("dataretrievers"):
        return
    import backend.models.data_retriever  # noqa: F401

    from backend.models.data_retriever import DataRetriever

    DataRetriever.__table__.create(bind=engine)


def _migrate_knowledge_chat_feedback_table(engine) -> None:
    """Tabla knowledge_chat_feedback (outcomes tipo thumbs)."""
    from sqlalchemy import inspect

    insp = inspect(engine)
    if insp.has_table("knowledge_chat_feedback"):
        return
    import backend.models.knowledge_feedback  # noqa: F401

    from backend.models.knowledge_feedback import KnowledgeChatFeedback

    KnowledgeChatFeedback.__table__.create(bind=engine)


def _migrate_knowledge_context_validation(engine) -> None:
    """Columnas ARS: validación de contexto RAG por base knowledges."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("knowledges"):
        return
    cols = {c["name"] for c in insp.get_columns("knowledges")}
    stmts: list[str] = []
    if "context_validation_enabled" not in cols:
        stmts.append(
            "ALTER TABLE knowledges ADD COLUMN context_validation_enabled BOOLEAN NOT NULL DEFAULT 1"
        )
    if "context_min_score" not in cols:
        stmts.append("ALTER TABLE knowledges ADD COLUMN context_min_score FLOAT")
    if "context_max_chunk_chars" not in cols:
        stmts.append(
            "ALTER TABLE knowledges ADD COLUMN context_max_chunk_chars INTEGER"
        )
    if "context_max_age_hours" not in cols:
        stmts.append("ALTER TABLE knowledges ADD COLUMN context_max_age_hours FLOAT")
    if not stmts:
        return
    with engine.begin() as conn:
        for s in stmts:
            conn.execute(text(s))


def _migrate_knowledges_document_file_storage(engine) -> None:
    """Preferencia de almacenamiento de ficheros fuente por base knowledge (auto | s3 | local)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("knowledges"):
        return
    cols = {c["name"] for c in insp.get_columns("knowledges")}
    if "document_file_storage" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text(
                "ALTER TABLE knowledges ADD COLUMN document_file_storage VARCHAR(16) NOT NULL DEFAULT 'auto'"
            )
        )


def _migrate_vector_endpoints_catalog(engine) -> None:
    """Catálogo vector_endpoints + FK opcional en knowledges."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    dialect = engine.dialect.name
    if not insp.has_table("vector_endpoints"):
        with engine.begin() as conn:
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        CREATE TABLE vector_endpoints (
                            id SERIAL PRIMARY KEY,
                            name VARCHAR(128) NOT NULL UNIQUE,
                            kind VARCHAR(32) NOT NULL,
                            connection_encrypted TEXT NOT NULL,
                            created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
                        )
                        """
                    )
                )
            else:
                conn.execute(
                    text(
                        """
                        CREATE TABLE vector_endpoints (
                            id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
                            name VARCHAR(128) NOT NULL,
                            kind VARCHAR(32) NOT NULL,
                            connection_encrypted TEXT NOT NULL,
                            created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
                            UNIQUE (name)
                        )
                        """
                    )
                )
    insp = inspect(engine)
    if not insp.has_table("knowledges"):
        return
    cols = {c["name"] for c in insp.get_columns("knowledges")}
    if "vector_endpoint_id" in cols:
        return
    with engine.begin() as conn:
        if dialect == "postgresql":
            conn.execute(
                text(
                    "ALTER TABLE knowledges ADD COLUMN vector_endpoint_id INTEGER "
                    "REFERENCES vector_endpoints(id) ON DELETE RESTRICT"
                )
            )
        else:
            conn.execute(
                text(
                    "ALTER TABLE knowledges ADD COLUMN vector_endpoint_id INTEGER "
                    "REFERENCES vector_endpoints(id)"
                )
            )


def _migrate_knowledge_documents_storage(engine) -> None:
    """Añade storage_kind y storage_ref en knowledge_documents (BD existentes)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("knowledge_documents"):
        return
    cols = {c["name"] for c in insp.get_columns("knowledge_documents")}
    statements: list[str] = []
    if "storage_kind" not in cols:
        statements.append(
            "ALTER TABLE knowledge_documents ADD COLUMN storage_kind VARCHAR(16) NOT NULL DEFAULT 'inline'"
        )
    if "storage_ref" not in cols:
        statements.append(
            "ALTER TABLE knowledge_documents ADD COLUMN storage_ref VARCHAR(1024)"
        )
    if not statements:
        return
    with engine.begin() as conn:
        for s in statements:
            conn.execute(text(s))


def _migrate_agents_knowledge_ids(engine) -> None:
    """Lista JSON opcional `knowledge_ids` en agents (bases RAG vinculadas)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("agents"):
        return
    cols = {c["name"] for c in insp.get_columns("agents")}
    if "knowledge_ids" in cols:
        return
    dialect = engine.dialect.name
    with engine.begin() as conn:
        if dialect == "postgresql":
            conn.execute(text("ALTER TABLE agents ADD COLUMN knowledge_ids JSON"))
        else:
            conn.execute(text("ALTER TABLE agents ADD COLUMN knowledge_ids TEXT"))


def _migrate_knowledge_documents_source_uri(engine) -> None:
    """Dedup/sync: URI estable del origen (p. ej. clave en bucket datasource S3)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("knowledge_documents"):
        return
    cols = {c["name"] for c in insp.get_columns("knowledge_documents")}
    if "source_uri" in cols:
        return
    dialect = engine.dialect.name
    with engine.begin() as conn:
        if dialect == "postgresql":
            conn.execute(
                text(
                    "ALTER TABLE knowledge_documents ADD COLUMN source_uri VARCHAR(2048)"
                )
            )
        else:
            conn.execute(
                text(
                    "ALTER TABLE knowledge_documents ADD COLUMN source_uri VARCHAR(2048)"
                )
            )


def _migrate_app_settings_metrics_token(engine) -> None:
    """Añade app_settings.metrics_token si falta (nullable)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "metrics_token" in cols:
        return
    with engine.connect() as conn:
        conn.execute(
            text("ALTER TABLE app_settings ADD COLUMN metrics_token VARCHAR(256)")
        )
        conn.commit()


def _migrate_app_settings_email_delivery(engine) -> None:
    """Añade columnas de configuración email (provider + from + secretos) si faltan."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = {c["name"] for c in insp.get_columns("app_settings")}
    statements: list[str] = []
    # provider: smtp | sendgrid | resend | disabled
    if "email_provider" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN email_provider VARCHAR(16) NOT NULL DEFAULT 'disabled'"
        )
    if "email_from_name" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN email_from_name VARCHAR(128)"
        )
    if "email_from_email" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN email_from_email VARCHAR(256)"
        )

    if "smtp_host" not in cols:
        statements.append("ALTER TABLE app_settings ADD COLUMN smtp_host VARCHAR(255)")
    if "smtp_port" not in cols:
        statements.append("ALTER TABLE app_settings ADD COLUMN smtp_port INTEGER")
    if "smtp_username" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN smtp_username VARCHAR(255)"
        )
    if "smtp_password_encrypted" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN smtp_password_encrypted TEXT"
        )
    if "smtp_use_tls" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN smtp_use_tls INTEGER NOT NULL DEFAULT 1"
        )

    if "sendgrid_api_key_encrypted" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN sendgrid_api_key_encrypted TEXT"
        )
    if "resend_api_key_encrypted" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN resend_api_key_encrypted TEXT"
        )

    if not statements:
        return
    with engine.connect() as conn:
        for st in statements:
            conn.execute(text(st))
        conn.commit()


def _migrate_app_settings_langsmith(engine) -> None:
    """Añade columnas LangSmith en app_settings si faltan (exclusivas con Langfuse en lógica de app)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    dialect = engine.dialect.name
    statements: list[str] = []
    if "langsmith_enabled" not in cols:
        if dialect == "postgresql":
            statements.append(
                "ALTER TABLE app_settings ADD COLUMN langsmith_enabled BOOLEAN NOT NULL DEFAULT false"
            )
        else:
            statements.append(
                "ALTER TABLE app_settings ADD COLUMN langsmith_enabled BOOLEAN NOT NULL DEFAULT 0"
            )
    if "langsmith_api_url" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langsmith_api_url VARCHAR(512) NOT NULL DEFAULT 'https://api.smith.langchain.com'"
        )
    if "langsmith_api_key" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langsmith_api_key VARCHAR(512)"
        )
    if "langsmith_project" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langsmith_project VARCHAR(256) NOT NULL DEFAULT 'default'"
        )
    if "langsmith_workspace_id" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langsmith_workspace_id VARCHAR(128)"
        )
    if not statements:
        return
    with engine.begin() as conn:
        for s in statements:
            conn.execute(text(s))


def _migrate_app_settings_application_log_level(engine) -> None:
    """Añade app_settings.application_log_level si falta (default INFO)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "application_log_level" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text(
                "ALTER TABLE app_settings ADD COLUMN application_log_level VARCHAR(8) NOT NULL DEFAULT 'INFO'"
            )
        )


def _migrate_app_settings_langfuse(engine) -> None:
    """Añade columnas Langfuse en app_settings si faltan."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    dialect = engine.dialect.name
    statements: list[str] = []
    if "langfuse_enabled" not in cols:
        if dialect == "postgresql":
            statements.append(
                "ALTER TABLE app_settings ADD COLUMN langfuse_enabled BOOLEAN NOT NULL DEFAULT false"
            )
        else:
            statements.append(
                "ALTER TABLE app_settings ADD COLUMN langfuse_enabled BOOLEAN NOT NULL DEFAULT 0"
            )
    if "langfuse_host" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langfuse_host VARCHAR(512) NOT NULL DEFAULT 'http://localhost:3000'"
        )
    if "langfuse_public_key" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langfuse_public_key VARCHAR(512)"
        )
    if "langfuse_secret_key" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN langfuse_secret_key VARCHAR(512)"
        )
    if not statements:
        return
    with engine.begin() as conn:
        for s in statements:
            conn.execute(text(s))


def _migrate_app_settings_max_concurrent_upstream(engine) -> None:
    """Añade app_settings.max_concurrent_upstream si falta (default 200)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "max_concurrent_upstream" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text(
                "ALTER TABLE app_settings ADD COLUMN max_concurrent_upstream "
                "INTEGER NOT NULL DEFAULT 200"
            )
        )


def _migrate_app_settings_llm_provider_defaults(engine) -> None:
    """Añade app_settings.llm_provider_defaults_json (TEXT) si falta."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "llm_provider_defaults_json" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text("ALTER TABLE app_settings ADD COLUMN llm_provider_defaults_json TEXT")
        )


def _migrate_app_settings_app_display_name(engine) -> None:
    """Añade app_settings.app_display_name (nombre en UI)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "app_display_name" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text(
                "ALTER TABLE app_settings ADD COLUMN app_display_name VARCHAR(128) NOT NULL DEFAULT 'SofIA'"
            )
        )


def _migrate_app_settings_system_avatar_storage(engine) -> None:
    """Añade system_avatar_backend y system_avatar_blob (MinIO vs BLOB local)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    dialect = engine.dialect.name
    blob_type = "BYTEA" if dialect == "postgresql" else "BLOB"
    with engine.begin() as conn:
        if "system_avatar_backend" not in cols:
            conn.execute(
                text(
                    "ALTER TABLE app_settings ADD COLUMN system_avatar_backend VARCHAR(16)"
                )
            )
        if "system_avatar_blob" not in cols:
            conn.execute(
                text(
                    f"ALTER TABLE app_settings ADD COLUMN system_avatar_blob {blob_type}"
                )
            )


def _migrate_app_settings_system_avatar_mime(engine) -> None:
    """Añade app_settings.system_avatar_mime si falta (SQLite y PostgreSQL)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "system_avatar_mime" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text("ALTER TABLE app_settings ADD COLUMN system_avatar_mime VARCHAR(64)")
        )


def _sqlite_migrate_users_api_key(engine) -> None:
    """Add users.api_key para usuarios existentes; genera keys si faltan."""

    from backend.models.user import User
    from backend.services.user_api_key import generate_user_api_key

    url = str(engine.url)
    if not url.startswith("sqlite"):
        return
    with engine.begin() as conn:
        rows = conn.execute(text("PRAGMA table_info(users)")).fetchall()
        col_names = [r[1] for r in rows]
        if "api_key" not in col_names:
            conn.execute(text("ALTER TABLE users ADD COLUMN api_key VARCHAR(64)"))

    SessionLocal = sessionmaker(autocommit=False, autoflush=False, bind=engine)
    with SessionLocal() as db:
        users_missing = db.query(User).filter(User.api_key.is_(None)).all()
        for u in users_missing:
            u.api_key = generate_user_api_key()
        if users_missing:
            db.commit()


def _sqlite_migrate_subscriptions_enabled(engine) -> None:
    """Add subscriptions.enabled for existing SQLite DBs."""
    url = str(engine.url)
    if not url.startswith("sqlite"):
        return
    with engine.begin() as conn:
        rows = conn.execute(text("PRAGMA table_info(subscriptions)")).fetchall()
        col_names = [r[1] for r in rows]
        if "enabled" in col_names:
            return
        conn.execute(
            text(
                "ALTER TABLE subscriptions ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1"
            )
        )


def _migrate_app_settings_scheduled_pause(engine) -> None:
    """Añade app_settings.scheduled_tasks_pause_json si falta (SQLite y PostgreSQL)."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    if "scheduled_tasks_pause_json" in cols:
        return
    with engine.begin() as conn:
        conn.execute(
            text("ALTER TABLE app_settings ADD COLUMN scheduled_tasks_pause_json TEXT")
        )


def _migrate_app_settings_vector_store(engine) -> None:
    """Añade columnas de vector store en app_settings si faltan."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = [c["name"] for c in insp.get_columns("app_settings")]
    statements: list[str] = []
    if "vector_store_backend" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN vector_store_backend VARCHAR(16) NOT NULL DEFAULT 'chroma'"
        )
    if "chroma_persist_dir" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN chroma_persist_dir VARCHAR(255) NOT NULL DEFAULT './data/chroma'"
        )
    if "qdrant_url" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN qdrant_url VARCHAR(255) NOT NULL DEFAULT 'http://localhost:6333'"
        )
    if not statements:
        return
    with engine.begin() as conn:
        for s in statements:
            conn.execute(text(s))


def _migrate_app_settings_pg_pool(engine) -> None:
    """Añade columnas de pool PostgreSQL en app_settings si faltan."""
    from sqlalchemy import inspect, text

    insp = inspect(engine)
    if not insp.has_table("app_settings"):
        return
    cols = {c["name"] for c in insp.get_columns("app_settings")}
    statements: list[str] = []
    if "pg_pool_size" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN pg_pool_size INTEGER NOT NULL DEFAULT 20"
        )
    if "pg_max_overflow" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN pg_max_overflow INTEGER NOT NULL DEFAULT 30"
        )
    if "pg_pool_recycle" not in cols:
        statements.append(
            "ALTER TABLE app_settings ADD COLUMN pg_pool_recycle INTEGER NOT NULL DEFAULT 300"
        )
    if not statements:
        return
    with engine.begin() as conn:
        for s in statements:
            conn.execute(text(s))


def _sqlite_migrate_audit_settings_prune(engine) -> None:
    """Add prune_enabled, prune_interval_seconds to audit_settings."""
    url = str(engine.url)
    if not url.startswith("sqlite"):
        return
    with engine.begin() as conn:
        rows = conn.execute(text("PRAGMA table_info(audit_settings)")).fetchall()
        col_names = [r[1] for r in rows]
        if "prune_enabled" not in col_names:
            conn.execute(
                text(
                    "ALTER TABLE audit_settings ADD COLUMN prune_enabled INTEGER NOT NULL DEFAULT 1"
                )
            )
        if "prune_interval_seconds" not in col_names:
            conn.execute(
                text(
                    "ALTER TABLE audit_settings ADD COLUMN prune_interval_seconds INTEGER NOT NULL DEFAULT 3600"
                )
            )


def _migrate_webhooks_table(engine) -> None:
    """Create webhooks and webhook_deliveries tables with correct schema.
    Handles existing old-schema table by detecting mismatched columns."""
    from sqlalchemy import inspect, text

    import logfire

    insp = inspect(engine)
    if insp.has_table("webhooks"):
        cols = {c["name"] for c in insp.get_columns("webhooks")}
        if "name" not in cols:
            # Old schema detected
            with engine.begin() as conn:
                count = conn.execute(text("SELECT COUNT(*) FROM webhooks")).scalar()
                if count == 0:
                    logfire.info("Replacing old webhooks table with new schema")
                    conn.execute(text("DROP TABLE IF EXISTS webhook_deliveries"))
                    conn.execute(text("DROP TABLE IF EXISTS webhooks"))
                else:
                    logfire.warning(
                        "Existing webhooks table has incompatible schema and data; skipping migration"
                    )
                    return

    if insp.has_table("webhooks"):
        return

    if not insp.has_table("webhooks"):
        dialect = engine.dialect.name
        with engine.begin() as conn:
            if dialect == "postgresql":
                conn.execute(text("""
                    CREATE TABLE webhooks (
                        id SERIAL PRIMARY KEY,
                        name VARCHAR(255) NOT NULL UNIQUE,
                        url TEXT NOT NULL,
                        event_types TEXT NOT NULL DEFAULT '[]',
                        enabled BOOLEAN NOT NULL DEFAULT TRUE,
                        auth_type VARCHAR(16) NOT NULL DEFAULT 'none',
                        auth_secret_encrypted TEXT NOT NULL DEFAULT '',
                        custom_headers_json TEXT NOT NULL DEFAULT '{}',
                        created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
                    )
                """))
                conn.execute(text("""
                    CREATE TABLE webhook_deliveries (
                        id SERIAL PRIMARY KEY,
                        webhook_id INTEGER NOT NULL REFERENCES webhooks(id),
                        event_type VARCHAR(128) NOT NULL,
                        payload_json TEXT NOT NULL DEFAULT '{}',
                        status_code INTEGER,
                        response_body TEXT,
                        attempted_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        retry_count INTEGER NOT NULL DEFAULT 0,
                        success BOOLEAN NOT NULL DEFAULT FALSE,
                        created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
                    )
                """))
            else:
                conn.execute(text("""
                    CREATE TABLE webhooks (
                        id INTEGER PRIMARY KEY AUTOINCREMENT,
                        name VARCHAR(255) NOT NULL UNIQUE,
                        url TEXT NOT NULL,
                        event_types TEXT NOT NULL DEFAULT '[]',
                        enabled INTEGER NOT NULL DEFAULT 1,
                        auth_type VARCHAR(16) NOT NULL DEFAULT 'none',
                        auth_secret_encrypted TEXT NOT NULL DEFAULT '',
                        custom_headers_json TEXT NOT NULL DEFAULT '{}',
                        created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
                    )
                """))
                conn.execute(text("""
                    CREATE TABLE webhook_deliveries (
                        id INTEGER PRIMARY KEY AUTOINCREMENT,
                        webhook_id INTEGER NOT NULL REFERENCES webhooks(id),
                        event_type VARCHAR(128) NOT NULL,
                        payload_json TEXT NOT NULL DEFAULT '{}',
                        status_code INTEGER,
                        response_body TEXT,
                        attempted_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        retry_count INTEGER NOT NULL DEFAULT 0,
                        success INTEGER NOT NULL DEFAULT 0,
                        created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
                    )
                """))
