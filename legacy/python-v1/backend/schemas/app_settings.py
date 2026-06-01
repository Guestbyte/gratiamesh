"""API para configuración de aplicación."""

from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, Field, model_validator

ApplicationLogLevel = Literal["INFO", "DEBUG"]


class AppSettingsResponse(BaseModel):
    app_display_name: str = Field(
        default="SofIA",
        min_length=1,
        max_length=128,
        description="Nombre de la aplicación en UI (login, pie, etc.)",
    )
    auth_session_ttl_hours: int = Field(ge=1, le=720, description="TTL sesión en horas")
    auth_cookie_secure: bool = Field(description="Cookie Secure (HTTPS)")
    vector_store_backend: str = Field(
        default="chroma", description="Vector store backend: chroma | qdrant"
    )
    chroma_persist_dir: str = Field(
        default="./data/chroma", description="Ruta persistente para ChromaDB"
    )
    qdrant_url: str = Field(
        default="http://localhost:6333", description="Base URL para Qdrant"
    )
    avatar_url: str | None = Field(
        default=None,
        description="URL pública del avatar de sistema (si existe fichero)",
    )
    avatar_storage: str | None = Field(
        default=None,
        description="Dónde está persistido el avatar: s3 | database | filesystem | null si no hay",
    )
    llm_provider_defaults: dict[str, dict[str, Any]] = Field(
        default_factory=dict,
        description="Valores por defecto globales por clave de proveedor (openai, azure, …)",
    )
    langfuse_enabled: bool = Field(
        default=False,
        description="Enviar trazas de chat a Langfuse cuando hay credenciales",
    )
    langfuse_host: str = Field(
        default="http://localhost:3000",
        max_length=512,
        description="URL base de la API Langfuse (p. ej. http://langfuse-web:3000 en Docker)",
    )
    langfuse_public_key: str | None = Field(
        default=None, max_length=512, description="Clave pública del proyecto Langfuse"
    )
    langfuse_secret_key_set: bool = Field(
        default=False,
        description="True si hay secret key guardada (el valor no se expone por API)",
    )
    langsmith_enabled: bool = Field(
        default=False,
        description="Enviar trazas de chat a LangSmith (wrap_openai); no compatible con Langfuse activo",
    )
    langsmith_api_url: str = Field(
        default="https://api.smith.langchain.com",
        max_length=512,
        description="URL base de la API LangSmith (cloud o self-hosted, p. ej. …/api/v1)",
    )
    langsmith_project: str = Field(
        default="default",
        max_length=256,
        description="Nombre del proyecto en LangSmith",
    )
    langsmith_workspace_id: str | None = Field(
        default=None,
        max_length=128,
        description="ID de workspace si la API key tiene varios workspaces",
    )
    langsmith_api_key_set: bool = Field(
        default=False,
        description="True si hay API key guardada (el valor no se expone por API)",
    )
    max_concurrent_upstream: int = Field(
        default=200,
        ge=1,
        le=10_000,
        description="Máximo de operaciones concurrentes hacia LLM/API upstream (pool inferencia chat)",
    )
    max_concurrent_upstream_embedding: int = Field(
        default=80,
        ge=1,
        le=10_000,
        description="Concurrencia separada embeddings/sync (no compite con pool de chat)",
    )
    max_daily_tokens_global: int = Field(
        default=0,
        ge=0,
        description="Presupuesto diario tokens (UTC), todos los usuarios. 0=sin límite",
    )
    max_daily_tokens_per_user: int = Field(
        default=0,
        ge=0,
        description="Límite diario tokens por usuario. 0=sin límite",
    )
    max_daily_tokens_per_agent: int = Field(
        default=0,
        ge=0,
        description="Límite diario tokens por agente (cuando la petición lleva agente). 0=sin límite",
    )
    max_daily_tokens_per_llm: int = Field(
        default=0,
        ge=0,
        description="Límite diario tokens por fila llm usada como inferencia. 0=sin límite",
    )
    application_log_level: ApplicationLogLevel = Field(
        default="INFO",
        description="INFO recomendado en producción; DEBUG para diagnóstico (más ruido y coste de I/O)",
    )
    metrics_token_set: bool = Field(
        default=False,
        description="True si hay token guardado para proteger GET /metrics (el valor no se expone por API)",
    )

    # Email delivery (alertas)
    email_provider: str = Field(
        default="disabled",
        description="Proveedor de envío: disabled | smtp | sendgrid | resend",
    )
    email_from_name: str | None = Field(default=None, max_length=128)
    email_from_email: str | None = Field(default=None, max_length=256)
    smtp_host: str | None = Field(default=None, max_length=255)
    smtp_port: int | None = Field(default=None, ge=1, le=65535)
    smtp_username: str | None = Field(default=None, max_length=255)
    smtp_use_tls: bool = Field(default=True)
    smtp_password_set: bool = Field(
        default=False,
        description="True si hay password SMTP guardado (no se expone por API)",
    )
    sendgrid_api_key_set: bool = Field(default=False)
    resend_api_key_set: bool = Field(default=False)

    # PostgreSQL pool tuning
    pg_pool_size: int = Field(
        default=20,
        ge=1,
        le=500,
        description="Pool size del engine PostgreSQL (aplica en create_engine)",
    )
    pg_max_overflow: int = Field(
        default=30,
        ge=0,
        le=500,
        description="Max overflow del pool PostgreSQL",
    )
    pg_pool_recycle: int = Field(
        default=300,
        ge=30,
        le=3600,
        description="Segundos antes de reciclar conexiones del pool PostgreSQL",
    )

    model_config = {"from_attributes": True}


class AppSettingsUpdate(BaseModel):
    app_display_name: str | None = Field(default=None, min_length=1, max_length=128)
    auth_session_ttl_hours: int | None = Field(default=None, ge=1, le=720)
    auth_cookie_secure: bool | None = None
    vector_store_backend: str | None = None
    chroma_persist_dir: str | None = None
    qdrant_url: str | None = None
    llm_provider_defaults: dict[str, dict[str, Any]] | None = Field(
        default=None,
        description="Reemplaza el mapa completo de defaults por proveedor (solo claves del catálogo)",
    )
    langfuse_enabled: bool | None = None
    langfuse_host: str | None = Field(default=None, max_length=512)
    langfuse_public_key: str | None = Field(default=None, max_length=512)
    langfuse_secret_key: str | None = Field(
        default=None,
        max_length=512,
        description="Nueva secret key; omitir o null para no cambiar; cadena vacía para borrar",
    )
    max_concurrent_upstream: int | None = Field(
        default=None,
        ge=1,
        le=10_000,
        description="Techo pool inferencia/chat",
    )
    max_concurrent_upstream_embedding: int | None = Field(
        default=None,
        ge=1,
        le=10_000,
        description="Techo pool embeddings y sync LiteLLM HTTP",
    )
    max_daily_tokens_global: int | None = Field(default=None, ge=0)
    max_daily_tokens_per_user: int | None = Field(default=None, ge=0)
    max_daily_tokens_per_agent: int | None = Field(default=None, ge=0)
    max_daily_tokens_per_llm: int | None = Field(default=None, ge=0)
    application_log_level: ApplicationLogLevel | None = Field(
        default=None,
        description="Nivel de registro global (stdlib, SQLAlchemy, Logfire)",
    )
    langsmith_enabled: bool | None = None
    langsmith_api_url: str | None = Field(default=None, max_length=512)
    langsmith_api_key: str | None = Field(
        default=None,
        max_length=512,
        description="Nueva API key; omitir o null para no cambiar; cadena vacía para borrar",
    )
    langsmith_project: str | None = Field(default=None, max_length=256)
    langsmith_workspace_id: str | None = Field(default=None, max_length=128)
    metrics_token: str | None = Field(
        default=None,
        max_length=256,
        description="Token para proteger GET /metrics; omitir o null para no cambiar; cadena vacía para borrar",
    )

    email_provider: str | None = Field(default=None, max_length=16)
    email_from_name: str | None = Field(default=None, max_length=128)
    email_from_email: str | None = Field(default=None, max_length=256)
    smtp_host: str | None = Field(default=None, max_length=255)
    smtp_port: int | None = Field(default=None, ge=1, le=65535)
    smtp_username: str | None = Field(default=None, max_length=255)
    smtp_password: str | None = Field(
        default=None,
        max_length=512,
        description="Nuevo password SMTP; omitir o null para no cambiar; cadena vacía para borrar",
    )
    smtp_use_tls: bool | None = None
    sendgrid_api_key: str | None = Field(
        default=None,
        max_length=512,
        description="Nueva API key Sendgrid; omitir/null para no cambiar; cadena vacía para borrar",
    )
    resend_api_key: str | None = Field(
        default=None,
        max_length=512,
        description="Nueva API key Resend; omitir/null para no cambiar; cadena vacía para borrar",
    )

    # PostgreSQL pool tuning
    pg_pool_size: int | None = Field(
        default=None,
        ge=1,
        le=500,
        description="Pool size del engine PostgreSQL",
    )
    pg_max_overflow: int | None = Field(
        default=None,
        ge=0,
        le=500,
        description="Max overflow del pool PostgreSQL",
    )
    pg_pool_recycle: int | None = Field(
        default=None,
        ge=30,
        le=3600,
        description="Segundos antes de reciclar conexiones del pool PostgreSQL",
    )

    @model_validator(mode="after")
    def _tracing_mutual_exclusion(self) -> AppSettingsUpdate:
        lf = self.langfuse_enabled
        ls = self.langsmith_enabled
        if lf is True and ls is True:
            raise ValueError("No activar Langfuse y LangSmith en el mismo guardado")
        return self


class LangfuseTestConnectionRequest(BaseModel):
    """Prueba de conexión sin persistir; campos omitidos se rellenan desde app_settings."""

    langfuse_host: str | None = Field(default=None, max_length=512)
    langfuse_public_key: str | None = Field(default=None, max_length=512)
    langfuse_secret_key: str | None = Field(
        default=None,
        max_length=512,
        description="Si se omite, se usa la secret guardada en BD",
    )


class LangfuseTestConnectionResponse(BaseModel):
    success: bool
    error: str | None = None


class LangSmithTestConnectionRequest(BaseModel):
    """Prueba LangSmith sin persistir; campos omitidos se rellenan desde app_settings."""

    langsmith_api_url: str | None = Field(default=None, max_length=512)
    langsmith_api_key: str | None = Field(
        default=None,
        max_length=512,
        description="Si se omite, se usa la key guardada en BD",
    )
    langsmith_workspace_id: str | None = Field(default=None, max_length=128)


class LangSmithTestConnectionResponse(BaseModel):
    success: bool
    error: str | None = None
