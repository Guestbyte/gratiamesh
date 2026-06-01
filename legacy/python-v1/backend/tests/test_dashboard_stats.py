"""Tests GET /api/v1/dashboard/stats."""

from fastapi.testclient import TestClient

_DASHBOARD_KEYS = {
    "version",
    "users_total",
    "users_enabled",
    "admins",
    "llms_total",
    "llms_enabled",
    "llm_providers_distinct",
    "agents_total",
    "agents_enabled",
    "datasources_total",
    "datasources_enabled",
    "subscriptions_total",
    "subscriptions_executed_at_least_once",
    "active_sessions",
    "database_file_bytes",
    "tokens_day_utc_prompt",
    "tokens_day_utc_completion",
    "tokens_day_utc_total",
    "max_daily_tokens_global",
    "max_daily_tokens_per_user",
    "max_daily_tokens_per_agent",
    "max_daily_tokens_per_llm",
    "event_loop_lag_ms_last",
    "event_loop_lag_ms_window_max",
    "telemetry_http_requests_total",
    "telemetry_http_5xx_total",
    "telemetry_http_5xx_ratio",
    "telemetry_http_duration_window_max_ms",
    "telemetry_raw_chat_success_total",
    "telemetry_raw_chat_client_error_total",
    "telemetry_raw_chat_upstream_error_total",
    "telemetry_rate_limit_exceeded_total",
    "telemetry_upstream_slots_in_use",
    "telemetry_upstream_slots_limit",
    "telemetry_token_budget_blocks_total",
    "telemetry_llm_tokens_recorded_process_total",
    "alert_event_loop_lag",
    "alert_http_server_errors",
    "alert_http_slow_requests",
    "alert_rate_limit",
    "alert_raw_upstream_errors",
    "alert_upstream_near_capacity",
    "alert_daily_token_budget_tight",
}

_FLOAT_KEYS = {
    "event_loop_lag_ms_last",
    "event_loop_lag_ms_window_max",
    "telemetry_http_5xx_ratio",
    "telemetry_http_duration_window_max_ms",
}

_BOOL_KEYS = {
    "alert_event_loop_lag",
    "alert_http_server_errors",
    "alert_http_slow_requests",
    "alert_rate_limit",
    "alert_raw_upstream_errors",
    "alert_upstream_near_capacity",
    "alert_daily_token_budget_tight",
}


def test_dashboard_stats_shape_and_ok(client: TestClient) -> None:
    """Respuesta con todos los KPIs esperados (enteros >= 0)."""
    r = client.get("/api/v1/dashboard/stats")
    assert r.status_code == 200
    data = r.json()
    assert _DASHBOARD_KEYS == set(data.keys())
    assert isinstance(data["version"], str) and len(data["version"]) > 0
    int_keys = _DASHBOARD_KEYS - _FLOAT_KEYS - _BOOL_KEYS - {"version"}
    for k in int_keys:
        assert isinstance(data[k], int) and data[k] >= 0, k
    for k in _FLOAT_KEYS:
        assert isinstance(data[k], (int, float)), k
        assert data[k] >= 0, k
    assert data["telemetry_http_5xx_ratio"] <= 1
    for k in _BOOL_KEYS:
        assert isinstance(data[k], bool), k


def test_dashboard_stats_requires_auth() -> None:
    """Sin cookie de sesión devuelve 401."""
    from backend.main import app
    from fastapi.testclient import TestClient

    with TestClient(app) as c:
        r = c.get("/api/v1/dashboard/stats")
        assert r.status_code == 401
