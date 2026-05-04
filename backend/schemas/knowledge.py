"""Esquemas Pydantic para Knowledge API."""

from __future__ import annotations

from pydantic import BaseModel, Field


class KnowledgeConnectionPublic(BaseModel):
    """Campos no secretos devueltos al cliente (sin API keys ni DSN completos)."""

    chroma_persist_path: str | None = None
    chroma_remote_host: str | None = None
    chroma_remote_port: int | None = None
    chroma_remote_ssl: bool | None = None
    chroma_remote_has_api_key: bool = False
    pgvector_configured: bool = False
    qdrant_url: str | None = None
    qdrant_has_api_key: bool = False


class KnowledgeCreate(BaseModel):
    name: str = Field(..., min_length=1, max_length=255)
    description: str | None = None
    embedding_llm_id: int
    # Si se indica, vector_backend/connection del cuerpo se derivan del catálogo y se ignoran.
    vector_endpoint_id: int | None = Field(
        default=None,
        description="Conexión del catálogo /api/v1/vector-endpoints; excluye connection inline.",
    )
    vector_backend: str = Field(
        default="chroma_local",
        description="chroma_local | chroma_remote | pgvector_external | qdrant_external (ignorado si vector_endpoint_id)",
    )
    # Opcional: si se omite, backend usa defaults (p. ej. ruta Chroma de app_settings).
    connection: dict | None = None
    chunk_size: int = Field(default=800, ge=200, le=8000)
    chunk_overlap: int = Field(default=100, ge=0, le=2000)
    rerank_enabled: bool = False
    context_validation_enabled: bool = True
    context_min_score: float | None = Field(
        default=None,
        ge=0.0,
        le=1.0,
        description="Rechazar chunks con score menor (0–1); null = sin umbral.",
    )
    context_max_chunk_chars: int | None = Field(
        default=None,
        ge=512,
        le=500000,
        description="Longitud máxima de texto por chunk; null = default plataforma.",
    )
    context_max_age_hours: float | None = Field(
        default=None,
        ge=0.0,
        description="Rechazar si indexed_at antiguo; null = sin TTL.",
    )
    document_file_storage: str = Field(
        default="auto",
        pattern="^(auto|s3|local)$",
        description="Persistencia del binario fuente: auto | s3 | local.",
    )


class KnowledgeUpdate(BaseModel):
    name: str | None = Field(default=None, min_length=1, max_length=255)
    description: str | None = None
    embedding_llm_id: int | None = None
    vector_endpoint_id: int | None = Field(
        default=None,
        description="null = solo conexión inline; omitir = sin cambio.",
    )
    vector_backend: str | None = None
    connection: dict | None = None
    chunk_size: int | None = Field(default=None, ge=200, le=8000)
    chunk_overlap: int | None = Field(default=None, ge=0, le=2000)
    rerank_enabled: bool | None = None
    context_validation_enabled: bool | None = None
    context_min_score: float | None = Field(default=None, ge=0.0, le=1.0)
    context_max_chunk_chars: int | None = Field(default=None, ge=512, le=500000)
    context_max_age_hours: float | None = Field(default=None, ge=0.0)
    document_file_storage: str | None = Field(
        default=None,
        description="auto | s3 | local; omitir para no cambiar.",
    )


class KnowledgeResponse(BaseModel):
    id: int
    name: str
    description: str | None
    embedding_llm_id: int
    vector_endpoint_id: int | None = None
    vector_endpoint_name: str | None = None
    vector_backend: str
    connection_public: KnowledgeConnectionPublic
    chunk_size: int
    chunk_overlap: int
    embedding_dimension: int | None
    rerank_enabled: bool
    context_validation_enabled: bool = True
    context_min_score: float | None = None
    context_max_chunk_chars: int | None = None
    context_max_age_hours: float | None = None
    document_file_storage: str = "auto"

    model_config = {"from_attributes": True}


class KnowledgeDocumentResponse(BaseModel):
    id: int
    knowledge_id: int
    filename: str
    content_type: str | None
    status: str
    error_message: str | None
    storage_kind: str = "inline"
    storage_ref: str | None = None
    source_uri: str | None = None

    model_config = {"from_attributes": True}


class KnowledgeSyncFromS3DatasourceRequest(BaseModel):
    datasource_id: int = Field(..., ge=1)
    path_prefix: str | None = Field(
        default=None,
        max_length=1024,
        description="Anula el path_prefix del datasource; vacío = raíz del bucket.",
    )
    max_objects: int = Field(
        default=30,
        ge=1,
        le=500,
        description="Máximo de objetos indexados con éxito en esta llamada.",
    )
    max_bytes_per_object: int = Field(
        default=8_388_608,
        ge=1024,
        le=52_428_800,
        description="Tamaño máximo por objeto (descarga + indexación).",
    )


class KnowledgeSyncFromS3DatasourceResponse(BaseModel):
    synced: int = Field(ge=0)
    skipped: int = Field(ge=0)
    errors: list[str] = Field(default_factory=list)
    keys: list[str] = Field(default_factory=list)
    bucket: str
    datasource_id: int


class KnowledgeSyncFromDriveDatasourceRequest(BaseModel):
    datasource_id: int = Field(..., ge=1)
    folder_id: str | None = Field(
        default=None,
        max_length=256,
        description="ID de carpeta de Drive; vacío recorre lo accesible a la cuenta de servicio.",
    )
    max_objects: int = Field(
        default=30,
        ge=1,
        le=500,
        description="Máximo de ficheros indexados con éxito en esta llamada.",
    )
    max_bytes_per_object: int = Field(
        default=8_388_608,
        ge=1024,
        le=52_428_800,
        description="Tamaño máximo por fichero (descarga + indexación).",
    )


class KnowledgeSyncFromDriveDatasourceResponse(BaseModel):
    synced: int = Field(ge=0)
    skipped: int = Field(ge=0)
    errors: list[str] = Field(default_factory=list)
    file_ids: list[str] = Field(default_factory=list)
    datasource_id: int


class KnowledgeDocumentPreviewResponse(BaseModel):
    """Vista previa textual (UTF-8 / PDF extraído); binarios no soportados devuelven note."""

    filename: str
    content_type: str | None
    text: str | None = None
    truncated: bool = False
    note: str | None = None


class KnowledgeQueryRequest(BaseModel):
    question: str = Field(..., min_length=1, max_length=8000)
    top_k: int = Field(default=5, ge=1, le=30)


class KnowledgeQueryHit(BaseModel):
    chunk_id: str
    score: float
    text: str | None
    metadata: dict
    knowledge_id: int | None = Field(
        default=None,
        description="Base vectorial que devolvió el chunk (multibase / trazabilidad)",
    )


class KnowledgeContextRejection(BaseModel):
    chunk_id: str
    knowledge_id: int | None = None
    reason: str
    detail: str | None = None


class KnowledgeQueryResponse(BaseModel):
    hits: list[KnowledgeQueryHit]
    context_rejections: list[KnowledgeContextRejection] = Field(default_factory=list)


class KnowledgeChatMessage(BaseModel):
    role: str = Field(..., pattern="^(system|user|assistant)$")
    content: str = Field(..., min_length=0, max_length=32000)


class KnowledgeChatRequest(BaseModel):
    llm_id: int = Field(description="LLM de chat (no el de embeddings).")
    knowledge_ids: list[int] = Field(default_factory=list, max_length=20)
    messages: list[KnowledgeChatMessage] = Field(..., min_length=1)
    top_k: int = Field(default=5, ge=1, le=20)
    agent_id: int | None = Field(
        default=None,
        description="Agente opcional: su agent_prompt se fusiona con el system (RAG o chat simple).",
    )


class KnowledgeChatUsage(BaseModel):
    """Uso informado por el proveedor para la llamada chat.completions del turno."""

    prompt_tokens: int = Field(
        default=0, ge=0, description="Tokens de entrada (prompt al modelo)"
    )
    completion_tokens: int = Field(default=0, ge=0, description="Tokens de salida")
    total_tokens: int | None = Field(
        default=None, ge=0, description="Total si el upstream lo incluye"
    )


class KnowledgeChatResponse(BaseModel):
    message: str
    hits: list[KnowledgeQueryHit] = Field(default_factory=list)
    context_rejections: list[KnowledgeContextRejection] = Field(default_factory=list)
    usage: KnowledgeChatUsage | None = Field(
        default=None,
        description="Contadores del proveedor para esta petición/respuesta (puede omitirse si upstream no los envía).",
    )


class KnowledgeFeedbackCreate(BaseModel):
    """Feedback mínimo post–interacción con knowledge/chat (Outcome / ARS 25)."""

    thumbs_up: bool
    note: str | None = Field(None, max_length=4000)
    knowledge_ids: list[int] = Field(default_factory=list, max_length=32)
    agent_id: int | None = Field(
        default=None, description="Agente relacionado opcional."
    )


class KnowledgeFeedbackResponse(BaseModel):
    id: int
    thumbs_up: bool
    note: str | None
    knowledge_ids: list[int]
    agent_id: int | None
