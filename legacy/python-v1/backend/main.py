"""
FastAPI: API REST + servir SPA Astro desde la misma app.

- /api/v1/*  → endpoints REST
- /*      → archivos estáticos del frontend (SPA con fallback a index.html)

Observabilidad: Logfire (OpenTelemetry) — tracing, latency, validation errors.
Middlewares: CORS → RateLimit → SecurityHeaders → RequestID
"""

import asyncio
import os
from contextlib import asynccontextmanager
from pathlib import Path
from uuid import uuid4

import logfire
from fastapi import FastAPI, Header, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from fastapi.staticfiles import StaticFiles
from slowapi import _rate_limit_exceeded_handler
from slowapi.errors import RateLimitExceeded
from starlette.middleware.base import BaseHTTPMiddleware
from starlette.responses import Response

from backend.api import router as api_router
from backend.api.raw_chat import router as raw_router
from backend.core.cache import close_cache
from backend.core.config import get_settings
from backend.core.database import init_db
from backend.core.logging_config import (
    apply_application_log_level,
    initial_log_level_from_env,
)
from backend.middlewares.prometheus_http_middleware import PrometheusHTTPMiddleware
from backend.middlewares.rate_limit import limiter
from backend.middlewares.security_middleware import SecurityHeadersMiddleware
from backend.middlewares.audit_middleware import AuditMiddleware
from backend.middlewares.auth_middleware import AuthMiddleware
from backend.services.audit_prune_task import run_audit_prune_loop
from backend.services.db_replication_task import run_db_replication_loop
from backend.core.event_loop_lag import run_event_loop_lag_loop
from backend.services.litellm_sync_task import run_litellm_sync_loop
from backend.services.data_retriever_task import run_data_retriever_sync_loop
from backend.services.seed_auth import seed_default_users
from backend.services.alerting_engine import run_alerting_engine_loop
from backend.services.webhook_delivery import run_webhook_delivery_loop

from slowapi.middleware import SlowAPIMiddleware


class RequestIDMiddleware(BaseHTTPMiddleware):
    """Añade X-Request-ID a todas las respuestas para correlación."""

    async def dispatch(self, request, call_next):
        request_id = str(uuid4())[:8]
        request.state.request_id = request_id
        response = await call_next(request)
        response.headers["X-Request-ID"] = request_id
        return response


def _init_database() -> None:
    """Inicializa SQLite (llamado en startup)."""
    import backend.models  # noqa: F401

    init_db()
    # Seed de admin inicial si BD vacía (por defecto root/root; ver seed_default_users)
    from backend.core.database import get_session_local

    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        seed_default_users(db)
    finally:
        db.close()

    from backend.core.concurrency import configure_upstream_pools
    from backend.services.app_settings_service import get_app_settings

    db2 = SessionLocal()
    try:
        row = get_app_settings(db2)
        configure_upstream_pools(
            int(row.max_concurrent_upstream),
            int(getattr(row, "max_concurrent_upstream_embedding", None) or 80),
        )
        apply_application_log_level(getattr(row, "application_log_level", None))
    finally:
        db2.close()


@asynccontextmanager
async def lifespan(app: FastAPI):
    """Startup/shutdown: inicializar y cerrar recursos."""
    logfire.info(f"Starting {get_settings().app_name}")
    test_mode = (
        os.getenv("SOFIA_APP_TEST_MODE") or os.getenv("SOFIA_LIGHT_TEST_MODE") or ""
    ).lower() in {
        "1",
        "true",
        "yes",
    }
    prune_task = None
    repl_task = None
    litellm_task = None
    alert_task = None
    data_retriever_task = None
    webhook_task = None
    lag_task = asyncio.create_task(run_event_loop_lag_loop())
    if not test_mode:
        prune_task = asyncio.create_task(run_audit_prune_loop())
        repl_task = asyncio.create_task(run_db_replication_loop())
        litellm_task = asyncio.create_task(run_litellm_sync_loop())
        alert_task = asyncio.create_task(run_alerting_engine_loop())
        data_retriever_task = asyncio.create_task(run_data_retriever_sync_loop())
        webhook_task = asyncio.create_task(run_webhook_delivery_loop())
    yield
    lag_task.cancel()
    if prune_task is not None:
        prune_task.cancel()
    if repl_task is not None:
        repl_task.cancel()
    if litellm_task is not None:
        litellm_task.cancel()
    if alert_task is not None:
        alert_task.cancel()
    if data_retriever_task is not None:
        data_retriever_task.cancel()
    if webhook_task is not None:
        webhook_task.cancel()
    try:
        await lag_task
    except asyncio.CancelledError:
        pass
    try:
        if prune_task is not None:
            await prune_task
    except asyncio.CancelledError:
        pass
    try:
        if repl_task is not None:
            await repl_task
    except asyncio.CancelledError:
        pass
    try:
        if litellm_task is not None:
            await litellm_task
    except asyncio.CancelledError:
        pass
    try:
        if alert_task is not None:
            await alert_task
    except asyncio.CancelledError:
        pass
    try:
        if data_retriever_task is not None:
            await data_retriever_task
    except asyncio.CancelledError:
        pass
    try:
        if webhook_task is not None:
            await webhook_task
    except asyncio.CancelledError:
        pass
    close_cache()
    logfire.info("Shutting down")


# Logfire + logging estándar: nivel inicial desde env; tras init_db se aplica el guardado en app_settings.
apply_application_log_level(initial_log_level_from_env())

_settings = get_settings()
_init_database()
app = FastAPI(
    title=_settings.app_name,
    description=(
        "Backend API + Frontend SPA (SofIA).\n\n"
        "### Contrato de errores HTTP\n"
        '- Errores: JSON `{"detail": ...}` (string; en **422** `detail` es lista de errores de validación), '
        "mismo estilo que FastAPI/OpenAPI en el stack SofIA.\n"
        "- Rutas bajo `/api/v1` usan middleware de auth salvo las explícitamente públicas "
        "(`/health`, `/ready`, `/version`, login, etc.).\n"
    ),
    version=_settings.version,
    lifespan=lifespan,
    openapi_tags=[
        {
            "name": "api",
            "description": "REST bajo `/api/v1` (la mayoría requiere sesión admin).",
        },
        {
            "name": "Health & version",
            "description": "Liveness, readiness (checks de BD) y versión del binario.",
        },
    ],
)

# Instrumentar FastAPI (spans, args, validation errors, timestamps)
logfire.instrument_fastapi(app)

# Rate limit
app.state.limiter = limiter


def _rate_limit_exceeded_with_metrics(request, exc: RateLimitExceeded):
    from backend.core.sofia_metrics import inc_rate_limit_exceeded

    inc_rate_limit_exceeded()
    return _rate_limit_exceeded_handler(request, exc)


app.add_exception_handler(RateLimitExceeded, _rate_limit_exceeded_with_metrics)

# Middlewares (el primero en add_middleware queda más cerca de la ruta: métricas HTTP RED)
app.add_middleware(PrometheusHTTPMiddleware)
app.add_middleware(RequestIDMiddleware)
app.add_middleware(SecurityHeadersMiddleware)
app.add_middleware(SlowAPIMiddleware)
app.add_middleware(AuditMiddleware)
app.add_middleware(AuthMiddleware)
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

app.include_router(api_router, prefix="/api/v1", tags=["api"])
# /raw debe registrarse antes del mount de la SPA para no ser absorbido por StaticFiles.
app.include_router(raw_router)


@app.get("/metrics", include_in_schema=False)
def prometheus_metrics(
    x_sofia_metrics_token: str | None = Header(
        default=None, alias="X-Sofia-Metrics-Token"
    ),
):
    """
    Prometheus scrape (text format).
    - Si NO hay token configurado en Settings → /metrics es público.
    - Si hay token configurado → cabecera `X-Sofia-Metrics-Token` obligatoria y debe coincidir.
    """
    from backend.core.database import get_session_local
    from backend.services.app_settings_service import get_app_settings
    from backend.core.sofia_metrics import metrics_latest_bytes

    SessionLocal = get_session_local()
    db = SessionLocal()
    try:
        row = get_app_settings(db)
        expected = (getattr(row, "metrics_token", None) or "").strip()
    finally:
        db.close()

    if expected:
        if (x_sofia_metrics_token or "").strip() != expected:
            raise HTTPException(status_code=403, detail="Forbidden")
    return Response(
        content=metrics_latest_bytes(),
        media_type="text/plain; version=0.0.4; charset=utf-8",
    )


static_dir = Path(__file__).resolve().parent.parent / "static"
if static_dir.exists():
    app.mount("/", StaticFiles(directory=str(static_dir), html=True), name="spa")
else:

    @app.get("/")
    async def root():
        return {
            "message": "Backend running. Build frontend and run in Docker for full SPA."
        }
