"""
API REST (base /api/v1).

- /health: liveness (proceso vivo)
- /ready: readiness con checks (`app_database`, `catalog_database`, `postgresql?`); 503 si falla
- /version: versión del componente
- /dashboard/stats: KPIs agregados para la Home (admin)
- /app-settings/test-langfuse: prueba de conectividad con Langfuse (sin persistir)
- /scheduled-tasks: tareas periódicas internas (p. ej. purga de auditoría); PATCH pausa, POST …/run ejecución inmediata
- /storage/*: fuentes S3/MinIO y mapeo por propósito (chat_context, avatars, scripts, knowledge)
- /vector-endpoints/*: catálogo de conexiones vectoriales (Qdrant, Chroma HTTP, pgvector) para Knowledge
- /knowledge/*: bases de conocimiento, documentos, consulta RAG y chat con contexto
- /datasources/*: catálogo de datasources (SQL, Git, SharePoint, Drive, S3, SMB, Graph), probe e import SofIA
- /database/*: PostgreSQL externo, topología primary/replica y replicación programada
- /demo-concurrent: ejemplo asyncio.gather
- /models: listado OpenAI-style de modelos de chat habilitados (mismo JSON que GET /raw/v1/models)
"""

import asyncio

from fastapi import APIRouter, Body, Depends, HTTPException, Query, Request, Response
from starlette.responses import JSONResponse

from datetime import datetime

from backend.core.config import Settings, get_settings
from backend.schemas.audit import AuditEventListResponse, AuditEventResponse
from backend.schemas.app_settings import (
    AppSettingsResponse,
    AppSettingsUpdate,
    LangfuseTestConnectionRequest,
    LangfuseTestConnectionResponse,
    LangSmithTestConnectionRequest,
    LangSmithTestConnectionResponse,
)
from backend.schemas.audit_settings import (
    AuditPurgeResult,
    AuditSettingsResponse,
    AuditSettingsUpdate,
)
from backend.schemas.dashboard import DashboardStatsResponse
from backend.schemas.health import HealthResponse, ReadyResponse, VersionResponse
from backend.schemas.scheduled_task import (
    ScheduledTaskPauseUpdate,
    ScheduledTaskResponse,
)
from backend.services.app_settings_service import (
    get_app_settings,
    update_app_settings,
)
from backend.services.branding import app_settings_response_from_row
from backend.services.audit_service import (
    get_audit_settings,
    list_audit_events,
    prune_audit_events_by_retention,
    update_audit_settings,
)
from backend.core.event_loop_lag import get_loop_lag_snapshot
from backend.services.dashboard_stats import get_dashboard_stats
from backend.services.scheduled_tasks import list_scheduled_tasks
from backend.services.readiness import run_readiness_checks
from backend.core.database import get_db
from backend.schemas.llm import (
    LLMCreate,
    LLMImportSofiaResponse,
    LLMResponse,
    LLMSetEnabled,
    LLMTestConnectionRequest,
    LLMTestConnectionResponse,
    LLMTopologyAgentRef,
    LLMTopologyResponse,
    LLMUpdate,
)
from backend.schemas.openai_models_list import OpenAIModelListResponse
from backend.schemas.subscription import (
    SubscriptionCreate,
    SubscriptionResponse,
    SubscriptionUpdate,
)
from backend.schemas.auth import LoginRequest, LogoutResponse, UserMe
from backend.schemas.user import (
    UserCreate,
    UserCreateResponse,
    UserResponse,
    UserUpdate,
)
from backend.schemas.user_api_key import UserApiKeyRevealed
from backend.services.agents_crud import count_agents_using_llm, list_agents_for_llm
from backend.services.knowledge_crud import count_knowledge_using_embedding_llm
from backend.services.llm_crud import (
    create_llm,
    delete_llm,
    get_llm,
    list_llms,
    update_llm,
)
from backend.domain.llm_providers.catalog import (
    LLMProviderCatalogEntry,
    build_llm_provider_catalog,
)
from backend.services.llm_import_sofia import import_sofia_llms_export
from backend.services.langfuse_test_connection import test_langfuse_connection
from backend.services.langsmith_test_connection import verify_langsmith_connection
from backend.services.llm_test_connection import test_llm_connection
from backend.services.subscriptions_crud import (
    create_subscription,
    delete_subscription,
    get_subscription,
    list_subscriptions,
    update_subscription,
)
from backend.services.auth import (
    COOKIE_NAME,
    create_session_for_user,
    delete_session,
    verify_user_password,
)
from backend.services.audit_service import append_audit_event
from backend.services.user_api_key import regenerate_user_api_key
from backend.services.users_crud import (
    create_user,
    delete_user,
    get_user,
    get_user_by_username,
    list_users,
    update_user,
)
from backend.services.openai_models_list import build_openai_models_list_response
from backend.api.agent_routes import router as agent_router
from backend.api.data_retriever_routes import router as data_retriever_router
from backend.api.datasource_routes import router as datasource_router
from backend.api.branding_routes import router as branding_router
from backend.api.database_routes import router as database_router
from backend.api.storage_routes import router as storage_router
from backend.api.vector_endpoint_routes import router as vector_endpoint_router
from backend.api.litellm_routes import router as litellm_router
from backend.api.alerts_routes import router as alerts_router
from backend.api.webhook_routes import router as webhook_router
from backend.api.knowledge_routes import router as knowledge_router
from backend.middlewares.rate_limit import limiter
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

router = APIRouter()

router.include_router(storage_router, prefix="/storage", tags=["storage"])
router.include_router(
    vector_endpoint_router, prefix="/vector-endpoints", tags=["vector-endpoints"]
)
router.include_router(database_router, prefix="/database", tags=["database"])
router.include_router(litellm_router, tags=["litellm"])
router.include_router(branding_router, tags=["branding"])
router.include_router(agent_router, tags=["agents"])
router.include_router(datasource_router, tags=["datasources"])
router.include_router(data_retriever_router, tags=["data-retrievers"])
router.include_router(alerts_router, tags=["alerts"])
router.include_router(webhook_router, prefix="/webhooks", tags=["webhooks"])
router.include_router(knowledge_router, prefix="/knowledge", tags=["knowledge"])


# -------------------------
# Auth (cookies de sesión)
# -------------------------


@router.post("/auth/login", response_model=UserMe, status_code=200)
@limiter.limit("10/minute")
def auth_login(
    request: Request,
    payload: LoginRequest,
    response: Response,
    db: Session = Depends(get_db),
):
    user = get_user_by_username(db, payload.username)
    if not user:
        append_audit_event(
            db,
            event_kind="auth",
            action="login_failed",
            actor_user_id=None,
            actor_username=payload.username,
            method="POST",
            path="/api/v1/auth/login",
            status_code=401,
            ip=request.client.host if request.client else None,
            user_agent=request.headers.get("user-agent"),
            detail={"reason": "invalid_credentials"},
        )
        raise HTTPException(status_code=401, detail="Invalid credentials")

    if not user.enabled:
        append_audit_event(
            db,
            event_kind="auth",
            action="login_denied_disabled",
            actor_user_id=int(user.id),
            actor_username=user.username,
            method="POST",
            path="/api/v1/auth/login",
            status_code=403,
            ip=request.client.host if request.client else None,
            user_agent=request.headers.get("user-agent"),
        )
        raise HTTPException(status_code=403, detail="User disabled")

    if not verify_user_password(user, payload.password):
        append_audit_event(
            db,
            event_kind="auth",
            action="login_failed",
            actor_user_id=int(user.id),
            actor_username=user.username,
            method="POST",
            path="/api/v1/auth/login",
            status_code=401,
            ip=request.client.host if request.client else None,
            user_agent=request.headers.get("user-agent"),
            detail={"reason": "invalid_credentials"},
        )
        raise HTTPException(status_code=401, detail="Invalid credentials")

    session_id, _expires_at = create_session_for_user(db, user)

    from backend.services.app_settings_service import get_app_settings

    app_cfg = get_app_settings(db)
    response.set_cookie(
        key=COOKIE_NAME,
        value=session_id,
        httponly=True,
        secure=bool(app_cfg.auth_cookie_secure),
        samesite="lax",
        path="/",
    )

    append_audit_event(
        db,
        event_kind="auth",
        action="login_success",
        actor_user_id=int(user.id),
        actor_username=user.username,
        method="POST",
        path="/api/v1/auth/login",
        status_code=200,
        ip=request.client.host if request.client else None,
        user_agent=request.headers.get("user-agent"),
    )

    return UserMe(
        id=user.id,
        username=user.username,
        full_name=user.full_name,
        isAdmin=user.is_admin,
        enabled=user.enabled,
    )


@router.post("/auth/logout", response_model=LogoutResponse)
@limiter.limit("30/minute")
def auth_logout(
    request: Request,
    response: Response,
    db: Session = Depends(get_db),
):
    session_id = request.cookies.get(COOKIE_NAME)
    if session_id:
        delete_session(db, session_id)

    response.delete_cookie(COOKIE_NAME, path="/")

    user = getattr(request.state, "user", None)
    append_audit_event(
        db,
        event_kind="auth",
        action="logout",
        actor_user_id=(int(user.id) if user is not None else None),
        actor_username=(user.username if user is not None else None),
        method="POST",
        path="/api/v1/auth/logout",
        status_code=200,
        ip=request.client.host if request.client else None,
        user_agent=request.headers.get("user-agent"),
    )
    return {"status": "ok"}


@router.get("/auth/me", response_model=UserMe)
@limiter.limit("120/minute")
def auth_me(request: Request):
    # AuthMiddleware inyecta request.state.user
    user = getattr(request.state, "user", None)
    if not user:
        raise HTTPException(status_code=401, detail="Not authenticated")
    return UserMe(
        id=user.id,
        username=user.username,
        full_name=user.full_name,
        isAdmin=user.is_admin,
        enabled=user.enabled,
    )


# -------------------------
# Users CRUD (admin-only)
# -------------------------


@router.get("/users", response_model=list[UserResponse])
def users_list_endpoint(
    skip: int = 0,
    limit: int = 100,
    db: Session = Depends(get_db),
):
    return list_users(db, skip=skip, limit=limit)


@router.get("/users/{user_id}", response_model=UserResponse)
def users_get_endpoint(
    user_id: int,
    db: Session = Depends(get_db),
):
    user = get_user(db, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    return user


@router.post("/users", response_model=UserCreateResponse, status_code=201)
def users_create_endpoint(
    user_in: UserCreate,
    db: Session = Depends(get_db),
):
    """Crea usuario y retorna la api_key (solo visible en esta respuesta)."""
    try:
        user = create_user(db, user_in)
        return UserCreateResponse.model_validate(user)
    except IntegrityError:
        db.rollback()
        raise HTTPException(status_code=409, detail="Username already exists")


@router.put("/users/{user_id}", response_model=UserResponse)
def users_update_endpoint(
    user_id: int,
    user_in: UserUpdate,
    db: Session = Depends(get_db),
):
    user = update_user(db, user_id, user_in)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    return user


@router.post("/users/{user_id}/regenerate-api-key", response_model=UserApiKeyRevealed)
def users_regenerate_api_key_endpoint(
    user_id: int,
    db: Session = Depends(get_db),
):
    """
    Regenera la API key del usuario y la devuelve (solo visible en esta respuesta).
    Útil para usuarios existentes que no tienen key o para rotar credenciales.
    """
    new_key = regenerate_user_api_key(db, user_id)
    if not new_key:
        raise HTTPException(status_code=404, detail="User not found")
    return UserApiKeyRevealed(api_key=new_key)


@router.delete("/users/{user_id}", status_code=204)
def users_delete_endpoint(
    user_id: int,
    db: Session = Depends(get_db),
):
    if not delete_user(db, user_id):
        raise HTTPException(status_code=404, detail="User not found")
    return None


@router.get("/health", response_model=HealthResponse, tags=["Health & version"])
async def health(settings: Settings = Depends(get_settings)):
    """Liveness: el proceso está vivo (no comprueba base de datos)."""
    return HealthResponse(status="ok", service=settings.service_id)


@router.get(
    "/ready",
    response_model=ReadyResponse,
    tags=["Health & version"],
    responses={
        503: {
            "description": "Una o más comprobaciones fallaron (cuerpo incluye `checks`).",
            "model": ReadyResponse,
        }
    },
)
async def ready():
    """
    Readiness: listo para tráfico cuando el motor de app, el catálogo SQLite y
    (si existe) PostgreSQL responden a `SELECT 1`.
    """
    ok, checks, _err = run_readiness_checks()
    body = ReadyResponse(
        status="ready" if ok else "not_ready",
        checks=checks,
    )
    if not ok:
        return JSONResponse(status_code=503, content=body.model_dump())
    return body


@router.get("/version", response_model=VersionResponse, tags=["Health & version"])
async def version(settings: Settings = Depends(get_settings)):
    """Versión del componente."""
    return VersionResponse(version=settings.version, service=settings.service_id)


@router.get("/dashboard/stats", response_model=DashboardStatsResponse)
def dashboard_stats_endpoint(
    settings: Settings = Depends(get_settings),
    db: Session = Depends(get_db),
):
    """
    KPIs agregados para la Home (admin): usuarios, LLMs, suscripciones, sesiones,
    tamaño del fichero SQLite en disco, y lag del event loop asyncio (último + máximo en ventana).
    Con BD vacía devuelve ceros en contadores; no expone datos personales ni listados.
    """
    stats = get_dashboard_stats(
        db, version=settings.version, database_url=settings.database_url
    )
    lag = get_loop_lag_snapshot()
    stats.update(lag)
    from backend.core.concurrency import get_upstream_limit
    from backend.core.sofia_metrics import get_telemetry_snapshot

    stats.update(
        get_telemetry_snapshot(
            event_loop_lag_ms_window_max=float(lag["event_loop_lag_ms_window_max"]),
            upstream_limit=get_upstream_limit(),
        )
    )
    cap_g = int(stats.get("max_daily_tokens_global") or 0)
    used = int(stats.get("tokens_day_utc_total") or 0)
    stats["alert_daily_token_budget_tight"] = cap_g > 0 and used >= int(cap_g * 0.9)
    return stats


@router.get("/audit-events", response_model=AuditEventListResponse)
def list_audit_events_endpoint(
    skip: int = 0,
    limit: int = 50,
    event_kind: str | None = None,
    action_contains: str | None = None,
    path_contains: str | None = None,
    resource_type: str | None = None,
    resource_id: str | None = None,
    actor_username_contains: str | None = None,
    status_code: int | None = None,
    from_ts: datetime | None = None,
    to_ts: datetime | None = None,
    db: Session = Depends(get_db),
):
    """
    Lista eventos de auditoría (admin). Filtros opcionales; `from_ts`/`to_ts` en ISO-8601.
    """
    rows, total = list_audit_events(
        db,
        skip=max(0, skip),
        limit=min(max(1, limit), 200),
        event_kind=event_kind,
        action_contains=action_contains,
        path_contains=path_contains,
        resource_type=resource_type,
        resource_id=resource_id,
        actor_username_contains=actor_username_contains,
        status_code=status_code,
        from_ts=from_ts,
        to_ts=to_ts,
    )
    return AuditEventListResponse(
        items=[AuditEventResponse.model_validate(r) for r in rows],
        total=total,
        skip=skip,
        limit=limit,
    )


@router.get("/audit-settings", response_model=AuditSettingsResponse)
def get_audit_settings_endpoint(db: Session = Depends(get_db)):
    """Retención de eventos de auditoría (días). Por defecto 7."""
    row = get_audit_settings(db)
    return AuditSettingsResponse.model_validate(row)


@router.patch("/audit-settings", response_model=AuditSettingsResponse)
def patch_audit_settings_endpoint(
    body: AuditSettingsUpdate,
    db: Session = Depends(get_db),
):
    """Actualiza retención, purge loop y ejecuta purga inmediata si cambió retention."""
    row = update_audit_settings(
        db,
        retention_days=body.retention_days,
        prune_enabled=body.prune_enabled,
        prune_interval_seconds=body.prune_interval_seconds,
    )
    if body.retention_days is not None:
        prune_audit_events_by_retention(db, body.retention_days)
    db.refresh(row)
    return AuditSettingsResponse.model_validate(row)


@router.post("/audit-settings/purge", response_model=AuditPurgeResult)
def post_audit_purge_endpoint(db: Session = Depends(get_db)):
    """Purge manual según la retención actual (admin)."""
    row = get_audit_settings(db)
    n = prune_audit_events_by_retention(db, row.retention_days)
    return AuditPurgeResult(deleted_count=n, retention_days=row.retention_days)


@router.get("/app-settings", response_model=AppSettingsResponse)
def get_app_settings_endpoint(db: Session = Depends(get_db)):
    """Configuración de aplicación (sesión, cookies)."""
    row = get_app_settings(db)
    return app_settings_response_from_row(row)


@router.patch("/app-settings", response_model=AppSettingsResponse)
def patch_app_settings_endpoint(
    body: AppSettingsUpdate,
    db: Session = Depends(get_db),
):
    """Actualiza configuración de aplicación (sesión, cookies, vector store)."""
    row = update_app_settings(
        db,
        app_display_name=body.app_display_name,
        auth_session_ttl_hours=body.auth_session_ttl_hours,
        auth_cookie_secure=body.auth_cookie_secure,
        vector_store_backend=body.vector_store_backend,
        chroma_persist_dir=body.chroma_persist_dir,
        qdrant_url=body.qdrant_url,
        llm_provider_defaults=body.llm_provider_defaults,
        langfuse_enabled=body.langfuse_enabled,
        langfuse_host=body.langfuse_host,
        langfuse_public_key=body.langfuse_public_key,
        langfuse_secret_key=body.langfuse_secret_key,
        max_concurrent_upstream=body.max_concurrent_upstream,
        max_concurrent_upstream_embedding=body.max_concurrent_upstream_embedding,
        max_daily_tokens_global=body.max_daily_tokens_global,
        max_daily_tokens_per_user=body.max_daily_tokens_per_user,
        max_daily_tokens_per_agent=body.max_daily_tokens_per_agent,
        max_daily_tokens_per_llm=body.max_daily_tokens_per_llm,
        application_log_level=body.application_log_level,
        langsmith_enabled=body.langsmith_enabled,
        langsmith_api_url=body.langsmith_api_url,
        langsmith_api_key=body.langsmith_api_key,
        langsmith_project=body.langsmith_project,
        langsmith_workspace_id=body.langsmith_workspace_id,
        metrics_token=body.metrics_token,
        email_provider=body.email_provider,
        email_from_name=body.email_from_name,
        email_from_email=body.email_from_email,
        smtp_host=body.smtp_host,
        smtp_port=body.smtp_port,
        smtp_username=body.smtp_username,
        smtp_password=body.smtp_password,
        smtp_use_tls=body.smtp_use_tls,
        sendgrid_api_key=body.sendgrid_api_key,
        resend_api_key=body.resend_api_key,
        pg_pool_size=body.pg_pool_size,
        pg_max_overflow=body.pg_max_overflow,
        pg_pool_recycle=body.pg_pool_recycle,
    )
    return app_settings_response_from_row(row)


@router.post(
    "/app-settings/test-langfuse",
    response_model=LangfuseTestConnectionResponse,
    tags=["App settings"],
)
async def post_app_settings_test_langfuse_endpoint(
    body: LangfuseTestConnectionRequest,
    db: Session = Depends(get_db),
):
    """
    Comprueba URL y credenciales contra la API pública de Langfuse (`GET /api/public/projects`)
    sin guardar cambios. Los campos omitidos se toman de la configuración persistida.
    """
    return await test_langfuse_connection(db, body)


@router.post(
    "/app-settings/test-langsmith",
    response_model=LangSmithTestConnectionResponse,
    tags=["App settings"],
)
def post_app_settings_test_langsmith_endpoint(
    body: LangSmithTestConnectionRequest,
    db: Session = Depends(get_db),
):
    """Comprueba API key y URL contra LangSmith (list_projects) sin guardar cambios."""
    return verify_langsmith_connection(db, body)


@router.get("/scheduled-tasks", response_model=list[ScheduledTaskResponse])
def list_scheduled_tasks_endpoint(db: Session = Depends(get_db)):
    """
    Tareas periódicas internas del proceso (p. ej. purga de auditoría por retención).
    No incluye subscriptions/cron de URL externas (ver `/subscriptions`).
    """
    return list_scheduled_tasks(db)


@router.patch("/scheduled-tasks/{task_id}", response_model=ScheduledTaskResponse)
def patch_scheduled_task_pause_endpoint(
    task_id: str,
    body: ScheduledTaskPauseUpdate,
    db: Session = Depends(get_db),
):
    """Pausar o reanudar una tarea interna (persistente en app_settings)."""
    from backend.services.scheduled_task_control import set_task_paused

    set_task_paused(db, task_id, body.paused)
    for t in list_scheduled_tasks(db):
        if t.id == task_id:
            return t
    raise HTTPException(status_code=404, detail="Scheduled task not found")


@router.post("/scheduled-tasks/{task_id}/run", response_model=ScheduledTaskResponse)
async def post_scheduled_task_run_endpoint(
    task_id: str,
    db: Session = Depends(get_db),
):
    """Ejecutar una pasada de la tarea ahora (no espera al siguiente intervalo)."""
    from backend.services.scheduled_task_run import run_scheduled_task_now

    await run_scheduled_task_now(task_id)
    for t in list_scheduled_tasks(db):
        if t.id == task_id:
            return t
    raise HTTPException(status_code=404, detail="Scheduled task not found")


# --- CRUD Subscriptions ---


@router.get("/subscriptions", response_model=list[SubscriptionResponse])
def list_subscriptions_endpoint(
    skip: int = 0,
    limit: int = 100,
    db: Session = Depends(get_db),
):
    """Lista suscripciones."""
    return list_subscriptions(db, skip=skip, limit=limit)


@router.get("/subscriptions/{subscription_id}", response_model=SubscriptionResponse)
def get_subscription_endpoint(
    subscription_id: int,
    db: Session = Depends(get_db),
):
    """Obtiene una suscripción por id."""
    sub = get_subscription(db, subscription_id)
    if not sub:
        raise HTTPException(status_code=404, detail="Subscription not found")
    return sub


@router.post("/subscriptions", response_model=SubscriptionResponse, status_code=201)
def create_subscription_endpoint(
    sub_in: SubscriptionCreate,
    db: Session = Depends(get_db),
):
    """Crea una suscripción."""
    try:
        return create_subscription(db, sub_in)
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409,
            detail=f"Subscription with name {sub_in.name!r} already exists",
        )


@router.put("/subscriptions/{subscription_id}", response_model=SubscriptionResponse)
def update_subscription_endpoint(
    subscription_id: int,
    sub_in: SubscriptionUpdate,
    db: Session = Depends(get_db),
):
    """Actualiza una suscripción."""
    try:
        sub = update_subscription(db, subscription_id, sub_in)
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409,
            detail="Subscription name already exists",
        )
    if not sub:
        raise HTTPException(status_code=404, detail="Subscription not found")
    return sub


@router.delete("/subscriptions/delete/{subscription_id}", status_code=204)
def delete_subscription_endpoint(
    subscription_id: int,
    db: Session = Depends(get_db),
):
    """Elimina una suscripción."""
    if not delete_subscription(db, subscription_id):
        raise HTTPException(status_code=404, detail="Subscription not found")
    return None


@router.get(
    "/models",
    response_model=OpenAIModelListResponse,
    response_model_exclude_none=False,
    summary="List chat models (OpenAI-style)",
)
def list_openai_models_endpoint(db: Session = Depends(get_db)):
    """
    Modelos habilitados para `POST /raw/v1/chat/completions` (`id` = `llms.name`).

    Misma respuesta que `GET /raw/v1/models`, expuesta bajo `/api/v1` para el API Explorer
    y clientes que solo usan la base `/api/v1`.
    """
    return build_openai_models_list_response(db)


@router.get("/llm/providers", response_model=list[LLMProviderCatalogEntry])
def list_llm_providers_endpoint():
    """
    Catálogo de proveedores admitidos (lista cerrada, paridad SofIA Admin).
    Contrato estable para el frontend y tests.
    """
    return build_llm_provider_catalog()


@router.get("/llm", response_model=list[LLMResponse])
def list_llms_endpoint(
    skip: int = 0,
    limit: int = 100,
    for_embeddings: bool | None = Query(
        default=None,
        description="Si true, solo modelos aptos para embeddings (Knowledge).",
    ),
    db: Session = Depends(get_db),
):
    """
    Lista LLMs configurados.

    `for_embeddings=true`: solo candidatos a embeddings (Knowledge), según `extra.sofia.type`
    o nombre de modelo típico de embedding.
    """
    rows = list_llms(db, skip=skip, limit=limit)
    if for_embeddings is True:
        from backend.services.llm_usage import llm_is_embedding_candidate

        rows = [r for r in rows if llm_is_embedding_candidate(r)]
    return rows


@router.get("/llm/{llm_id}", response_model=LLMResponse)
def get_llm_endpoint(
    llm_id: int,
    db: Session = Depends(get_db),
):
    """Obtiene un LLM por id."""
    llm = get_llm(db, llm_id)
    if not llm:
        raise HTTPException(status_code=404, detail="LLM not found")
    return llm


@router.get("/llm/{llm_id}/topology", response_model=LLMTopologyResponse)
def get_llm_topology_endpoint(
    llm_id: int,
    db: Session = Depends(get_db),
):
    """LLM central y agentes que lo usan (`llm_id`), para grafo en el modal de edición."""
    llm = get_llm(db, llm_id)
    if not llm:
        raise HTTPException(status_code=404, detail="LLM not found")
    rows = list_agents_for_llm(db, llm_id)
    return LLMTopologyResponse(
        llm_id=llm.id,
        llm_name=llm.name,
        agents=[
            LLMTopologyAgentRef(
                id=a.id,
                indicator=a.indicator,
                agent_type=a.agent_type,
                enabled=bool(a.enabled),
            )
            for a in rows
        ],
    )


@router.post("/llm/import-sofia", response_model=LLMImportSofiaResponse)
def import_sofia_llms_endpoint(
    body: dict = Body(...),
    db: Session = Depends(get_db),
):
    """
    Importa modelos desde el JSON exportado en SofIA Admin (v2: `_metadata` + `models`).
    Tipos admitidos: `llm`, `embeddings`. Se omiten `stt` y otros.
    No sobrescribe nombres ya existentes (se listan en `skipped_duplicate_names`).
    """
    try:
        result = import_sofia_llms_export(db, body)
    except ValueError as e:
        raise HTTPException(status_code=400, detail=str(e)) from e
    return LLMImportSofiaResponse(**result)


@router.post("/llm", response_model=LLMResponse, status_code=201)
def create_llm_endpoint(
    llm_in: LLMCreate,
    db: Session = Depends(get_db),
):
    """Crea un nuevo LLM."""
    try:
        return create_llm(db, llm_in)
    except IntegrityError:
        db.rollback()
        raise HTTPException(
            status_code=409,
            detail=f"LLM with name {llm_in.name!r} already exists",
        )


@router.put("/llm/{llm_id}", response_model=LLMResponse)
def update_llm_endpoint(
    llm_id: int,
    llm_in: LLMUpdate,
    db: Session = Depends(get_db),
):
    """Actualiza un LLM existente."""
    try:
        llm = update_llm(db, llm_id, llm_in)
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    if not llm:
        raise HTTPException(status_code=404, detail="LLM not found")
    # Si el LLM está gestionado por LiteLLM, permitir desactivar manualmente sin
    # volver a habilitarlo automáticamente desde el sync.
    if isinstance(llm.extra, dict) and llm.extra.get("litellm_instance_id") is not None:
        if llm_in.enabled is not None:
            if llm_in.enabled is False:
                llm.extra["litellm_disabled_reason"] = "manual"
            else:
                llm.extra.pop("litellm_disabled_reason", None)
            db.commit()
            db.refresh(llm)
    return llm


@router.delete("/llm/{llm_id}", status_code=204)
def delete_llm_endpoint(
    llm_id: int,
    db: Session = Depends(get_db),
):
    """Elimina un LLM."""
    n = count_agents_using_llm(db, llm_id)
    if n > 0:
        raise HTTPException(
            status_code=409,
            detail=f"LLM is referenced by {n} agent(s); reassign or delete those agents first",
        )
    n_k = count_knowledge_using_embedding_llm(db, llm_id)
    if n_k > 0:
        raise HTTPException(
            status_code=409,
            detail=f"LLM is used as embedding model by {n_k} knowledge base(s); reassign or delete them first",
        )
    if not delete_llm(db, llm_id):
        raise HTTPException(status_code=404, detail="LLM not found")
    return None


@router.patch("/llm/{llm_id}/enabled", response_model=LLMResponse)
def set_llm_enabled_endpoint(
    llm_id: int,
    payload: LLMSetEnabled,
    db: Session = Depends(get_db),
):
    """Activa o desactiva un LLM."""
    try:
        llm = update_llm(db, llm_id, LLMUpdate(enabled=payload.enabled))
    except ValueError as e:
        raise HTTPException(status_code=422, detail=str(e)) from e
    if not llm:
        raise HTTPException(status_code=404, detail="LLM not found")
    if isinstance(llm.extra, dict) and llm.extra.get("litellm_instance_id") is not None:
        if payload.enabled is False:
            llm.extra["litellm_disabled_reason"] = "manual"
        else:
            llm.extra.pop("litellm_disabled_reason", None)
        db.commit()
        db.refresh(llm)
    return llm


@router.post("/llm/test-connection", response_model=LLMTestConnectionResponse)
async def llm_test_connection_endpoint(
    body: LLMTestConnectionRequest,
    db: Session = Depends(get_db),
):
    """
    Prueba la conexión al proveedor (OpenAI-compatible) con un mensaje mínimo,
    sin persistir. Equivale al flujo de SofIA admin `test-connectivity`.
    """
    return await test_llm_connection(db, body)


@router.get("/demo-concurrent")
async def demo_concurrent():
    """
    Ejemplo: varias operaciones I/O en paralelo con asyncio.gather().
    """

    async def fake_io(name: str, delay: float) -> dict:
        await asyncio.sleep(delay)
        return {"source": name, "delay": delay}

    results = await asyncio.gather(
        fake_io("a", 0.3),
        fake_io("b", 0.2),
        fake_io("c", 0.5),
    )
    return {"results": results}
