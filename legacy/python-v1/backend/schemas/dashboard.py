"""
Respuesta agregada para el panel de inicio (KPIs).

Mapeo a datos existentes:
- users_* → tabla `users`
- llms_* / llm_providers_distinct → tabla `llms`
- subscriptions_* → tabla `subscriptions` (last_execution para “ejecutada alguna vez”)
- active_sessions → tabla `sessions` (no expiradas)
"""

from __future__ import annotations

from pydantic import BaseModel, Field


class DashboardStatsResponse(BaseModel):
    """Métricas de resumen; valores 0 cuando no hay filas en BD."""

    version: str = Field(
        description="Versión del servicio (Settings / VERSION / Docker)"
    )
    users_total: int = Field(ge=0)
    users_enabled: int = Field(ge=0)
    admins: int = Field(ge=0)
    llms_total: int = Field(ge=0)
    llms_enabled: int = Field(ge=0)
    llm_providers_distinct: int = Field(
        ge=0, description="Número de proveedores distintos en catálogo LLM"
    )
    agents_total: int = Field(ge=0, description="Filas en tabla agents")
    agents_enabled: int = Field(ge=0, description="Agentes con enabled=true")
    datasources_total: int = Field(ge=0, description="Filas en tabla datasources")
    datasources_enabled: int = Field(ge=0, description="Datasources con enabled=true")
    subscriptions_total: int = Field(ge=0)
    subscriptions_executed_at_least_once: int = Field(
        ge=0,
        description="Suscripciones con last_execution no nulo (al menos una corrida registrada)",
    )
    active_sessions: int = Field(
        ge=0, description="Sesiones en BD no expiradas (aprox. sesiones activas)"
    )
    database_file_bytes: int = Field(
        ge=0,
        description="Tamaño en bytes del fichero SQLite en disco (0 con :memory: u otros casos)",
    )

    # Presupuesto diario tokens UTC (DailyTokenTotals + límites app_settings — ARS 19).
    tokens_day_utc_prompt: int = Field(
        ge=0, description="Suma prompt global del día UTC actual"
    )
    tokens_day_utc_completion: int = Field(
        ge=0, description="Suma completion global del día UTC actual"
    )
    tokens_day_utc_total: int = Field(ge=0)
    max_daily_tokens_global: int = Field(
        ge=0, description="Tope día UTC global; 0 = sin límite"
    )
    max_daily_tokens_per_user: int = Field(
        ge=0, description="0 = sin límite por usuario"
    )
    max_daily_tokens_per_agent: int = Field(ge=0)
    max_daily_tokens_per_llm: int = Field(ge=0)

    event_loop_lag_ms_last: float = Field(
        ge=0,
        description="Último lag medido del event loop (ms): retraso vs intervalo de sleep programado",
    )
    event_loop_lag_ms_window_max: float = Field(
        ge=0,
        description="Máximo lag en la ventana reciente (~3 s de muestreo), útil para picos",
    )

    # Telemetría del proceso (HTTP, /raw, rate limit, concurrencia upstream) — desde el arranque.
    telemetry_http_requests_total: int = Field(
        ge=0,
        description="Respuestas HTTP contabilizadas (2xx/3xx vs 4xx vs 5xx agregadas)",
    )
    telemetry_http_5xx_total: int = Field(ge=0)
    telemetry_http_5xx_ratio: float = Field(
        ge=0, le=1, description="5xx / total HTTP en este proceso (0 si total=0)"
    )
    telemetry_http_duration_window_max_ms: float = Field(
        ge=0,
        description="Máxima duración (ms) entre las últimas ~120 respuestas HTTP",
    )
    telemetry_raw_chat_success_total: int = Field(ge=0)
    telemetry_raw_chat_client_error_total: int = Field(ge=0)
    telemetry_raw_chat_upstream_error_total: int = Field(ge=0)
    telemetry_rate_limit_exceeded_total: int = Field(ge=0)
    telemetry_upstream_slots_in_use: int = Field(ge=0)
    telemetry_upstream_slots_limit: int = Field(ge=0)
    telemetry_token_budget_blocks_total: int = Field(
        ge=0, description="429 por presupuesto ARS desde el arranque del proceso"
    )
    telemetry_llm_tokens_recorded_process_total: int = Field(
        ge=0,
        description="Suma observada pt+ct registrados post-completion (esta instancia desde arranque)",
    )

    alert_event_loop_lag: bool = Field(
        description="Lag de ventana ~3s por encima del umbral (salud del asyncio en este worker)"
    )
    alert_http_server_errors: bool = Field(
        description="Ratio de 5xx elevado (con volumen mínimo de tráfico)"
    )
    alert_http_slow_requests: bool = Field(
        description="Al menos una petición reciente superó el umbral de latencia"
    )
    alert_rate_limit: bool = Field(
        description="Ha habido al menos un 429 por rate limit global"
    )
    alert_raw_upstream_errors: bool = Field(
        description="Algún POST /raw/*/chat/completions respondió 5xx (p. ej. upstream)"
    )
    alert_upstream_near_capacity: bool = Field(
        description="Slots de concurrencia upstream cerca del techo configurado"
    )
    alert_daily_token_budget_tight: bool = Field(
        description="Hay tope global >0 y el consumo diario UTC alcanza ≥90% del tope",
    )
