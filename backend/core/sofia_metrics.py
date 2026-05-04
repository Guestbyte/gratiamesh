"""
Métricas Prometheus (gratiamesh) y snapshot para KPIs / alertas en dashboard.

Convención de nombres: prefijo `gratiamesh_`. `/metrics` exige token (ver `metrics_token_configured`).

Orden de señales (diseño): HTTP (RED) → event loop lag → /raw chat → rate limit → semáforo upstream.
"""

from __future__ import annotations

import os
import threading
from collections import deque

from prometheus_client import Counter, Gauge, Histogram, generate_latest

# Registro dedicado para tests y para no mezclar con otras librerías.
REGISTRY = None  # type: ignore[assignment]
_lock_reg = threading.Lock()

_http_requests_total: Counter | None = None
_http_request_duration_seconds: Histogram | None = None
_event_loop_lag_ms: Gauge | None = None
_raw_chat_requests_total: Counter | None = None
_raw_chat_duration_seconds: Histogram | None = None
_rate_limit_exceeded_total: Counter | None = None
_upstream_slots_in_use: Gauge | None = None
_upstream_slots_limit: Gauge | None = None
_upstream_embedding_slots_limit_g: Gauge | None = None
_context_validation_rejections_total: Counter | None = None
_agent_kill_switch_blocks_total: Counter | None = None
_token_budget_blocked_total: Counter | None = None
_llm_completion_tokens_observed_total: Counter | None = None

# Snapshot thread-safe para el dashboard (paralelo a Prometheus; lectura barata).
_snap_lock = threading.Lock()
_http_by_class = {"2xx": 0, "4xx": 0, "5xx": 0}
_http_duration_samples: deque[float] = deque(maxlen=120)
_raw_chat_by_outcome = {"success": 0, "client_error": 0, "server_error": 0}
_rate_limit_hits = 0
_upstream_chat_in_use = 0
_upstream_worker_in_use = 0
_snap_token_budget_blocks = 0
_snap_llm_tokens_recorded = 0
_slot_lock = threading.Lock()

# Umbrales para flags tipo alerta en el dashboard (heurísticos, proceso actual).
LAG_WINDOW_ALERT_MS = 100.0
HTTP_SLOW_WINDOW_MAX_MS = 2000.0
HTTP_5XX_RATIO_ALERT = 0.02
HTTP_5XX_MIN_REQUESTS = 30
UPSTREAM_SATURATION_RATIO = 0.9


def _ensure_metrics() -> None:
    global REGISTRY, _http_requests_total, _http_request_duration_seconds
    global _event_loop_lag_ms, _raw_chat_requests_total, _raw_chat_duration_seconds
    global _rate_limit_exceeded_total, _upstream_slots_in_use, _upstream_slots_limit
    global _upstream_embedding_slots_limit_g
    global _context_validation_rejections_total, _agent_kill_switch_blocks_total
    global _token_budget_blocked_total, _llm_completion_tokens_observed_total

    with _lock_reg:
        if REGISTRY is not None:
            return
        from prometheus_client import CollectorRegistry

        REGISTRY = CollectorRegistry()
        _http_requests_total = Counter(
            "gratiamesh_http_requests_total",
            "HTTP responses by method, route template and status class",
            ["method", "route", "status_class"],
            registry=REGISTRY,
        )
        _http_request_duration_seconds = Histogram(
            "gratiamesh_http_request_duration_seconds",
            "HTTP request duration in seconds",
            ["method", "route"],
            registry=REGISTRY,
            buckets=(
                0.005,
                0.01,
                0.025,
                0.05,
                0.1,
                0.25,
                0.5,
                1.0,
                2.5,
                5.0,
                10.0,
                30.0,
                60.0,
            ),
        )
        _event_loop_lag_ms = Gauge(
            "gratiamesh_event_loop_lag_ms",
            "Último lag del event loop (ms)",
            registry=REGISTRY,
        )
        _raw_chat_requests_total = Counter(
            "gratiamesh_raw_chat_completions_total",
            "POST /raw chat completions por resultado",
            ["outcome"],
            registry=REGISTRY,
        )
        _raw_chat_duration_seconds = Histogram(
            "gratiamesh_raw_chat_request_duration_seconds",
            "Duración de POST /raw/*/chat/completions (s)",
            ["outcome"],
            registry=REGISTRY,
            buckets=(0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 15.0, 60.0, 120.0, 300.0),
        )
        _rate_limit_exceeded_total = Counter(
            "gratiamesh_rate_limit_exceeded_total",
            "Respuestas 429 por SlowAPI (global)",
            registry=REGISTRY,
        )
        _upstream_slots_in_use = Gauge(
            "gratiamesh_upstream_concurrency_slots_in_use",
            "Slots del semáforo upstream actualmente en uso",
            registry=REGISTRY,
        )
        _upstream_slots_limit = Gauge(
            "gratiamesh_upstream_concurrency_slots_limit",
            "Límite pool inferencia/chat (compat; mismo valor que chat)",
            registry=REGISTRY,
        )
        _upstream_embedding_slots_limit_g = Gauge(
            "gratiamesh_upstream_concurrency_embedding_slots_limit",
            "Límite pool embeddings/sync",
            registry=REGISTRY,
        )
        _context_validation_rejections_total = Counter(
            "gratiamesh_context_validation_rejections_total",
            "Chunks RAG rechazados antes del prompt por motivo",
            ["reason"],
            registry=REGISTRY,
        )
        _agent_kill_switch_blocks_total = Counter(
            "gratiamesh_agent_kill_switch_blocks_total",
            "Petición de inferencia bloqueada: agent.enabled=false (kill-switch)",
            ["route"],
            registry=REGISTRY,
        )
        _token_budget_blocked_total = Counter(
            "gratiamesh_token_budget_blocks_total",
            "429 por presupuesto diario tokens (ARS 19)",
            ["scope"],
            registry=REGISTRY,
        )
        _llm_completion_tokens_observed_total = Counter(
            "gratiamesh_llm_completion_tokens_observed_total",
            "Tokens (prompt+completion) registrados post respuesta upstream",
            registry=REGISTRY,
        )


def metrics_latest_bytes() -> bytes:
    _ensure_metrics()
    assert REGISTRY is not None
    return generate_latest(REGISTRY)


def observe_loop_lag_ms(lag_ms: float) -> None:
    _ensure_metrics()
    assert _event_loop_lag_ms is not None
    _event_loop_lag_ms.set(max(0.0, float(lag_ms)))


def set_upstream_slots_in_use(n: int) -> None:
    """Legacy: fija uso total explícito (tests). Preferir gauge dual chat/worker."""
    _ensure_metrics()
    assert _upstream_slots_in_use is not None
    _upstream_slots_in_use.set(max(0, int(n)))


def set_upstream_pool_limits_and_gauges_max(*, chat: int, worker: int) -> None:
    """Límites de ambos pools (tras PATCH app-settings o arranque)."""
    _ensure_metrics()
    assert _upstream_slots_limit is not None
    assert _upstream_embedding_slots_limit_g is not None
    pc = max(0, int(chat))
    pw = max(0, int(worker))
    _upstream_slots_limit.set(pc)
    _upstream_embedding_slots_limit_g.set(pw)


def _set_combined_in_use_gauge() -> None:
    global _upstream_chat_in_use, _upstream_worker_in_use
    assert _upstream_slots_in_use is not None
    with _slot_lock:
        n = max(0, int(_upstream_chat_in_use)) + max(0, int(_upstream_worker_in_use))
    _upstream_slots_in_use.set(n)


def upstream_slot_enter_chat() -> None:
    global _upstream_chat_in_use
    _ensure_metrics()
    with _slot_lock:
        _upstream_chat_in_use += 1
    _set_combined_in_use_gauge()


def upstream_slot_exit_chat() -> None:
    global _upstream_chat_in_use
    _ensure_metrics()
    with _slot_lock:
        _upstream_chat_in_use = max(0, _upstream_chat_in_use - 1)
    _set_combined_in_use_gauge()


def upstream_slot_enter_worker() -> None:
    global _upstream_worker_in_use
    _ensure_metrics()
    with _slot_lock:
        _upstream_worker_in_use += 1
    _set_combined_in_use_gauge()


def upstream_slot_exit_worker() -> None:
    global _upstream_worker_in_use
    _ensure_metrics()
    with _slot_lock:
        _upstream_worker_in_use = max(0, _upstream_worker_in_use - 1)
    _set_combined_in_use_gauge()


def upstream_slot_enter() -> None:
    upstream_slot_enter_chat()


def upstream_slot_exit() -> None:
    upstream_slot_exit_chat()


def observe_token_budget_block(scope: str) -> None:
    global _snap_token_budget_blocks
    _ensure_metrics()
    assert _token_budget_blocked_total is not None
    s = (scope or "unknown").strip().lower().replace('"', "")[:24] or "unknown"
    _token_budget_blocked_total.labels(scope=s).inc()
    with _snap_lock:
        _snap_token_budget_blocks += 1


def observe_llm_completion_tokens_recorded(total_tokens: int) -> None:
    global _snap_llm_tokens_recorded
    _ensure_metrics()
    assert _llm_completion_tokens_observed_total is not None
    try:
        t = max(0, int(total_tokens))
    except (TypeError, ValueError):
        t = 0
    if t:
        _llm_completion_tokens_observed_total.inc(t)
        with _snap_lock:
            _snap_llm_tokens_recorded += t


def inc_context_validation_rejection(reason: str) -> None:
    _ensure_metrics()
    assert _context_validation_rejections_total is not None
    r = (reason or "unknown").strip().lower().replace('"', "")[:48] or "unknown"
    _context_validation_rejections_total.labels(reason=r).inc()


def observe_agent_kill_switch_block(route: str) -> None:
    """Counters ARS test 21: bloqueos por PATCH `enabled=false` vía rutas inference."""
    _ensure_metrics()
    assert _agent_kill_switch_blocks_total is not None
    r = (route or "unknown").strip().lower().replace('"', "")[:32] or "unknown"
    _agent_kill_switch_blocks_total.labels(route=r).inc()


def inc_rate_limit_exceeded() -> None:
    _ensure_metrics()
    assert _rate_limit_exceeded_total is not None
    _rate_limit_exceeded_total.inc()
    global _rate_limit_hits
    with _snap_lock:
        _rate_limit_hits += 1


def record_http_request(
    *,
    method: str,
    route: str,
    status_code: int,
    duration_sec: float,
) -> None:
    _ensure_metrics()
    assert _http_requests_total is not None
    assert _http_request_duration_seconds is not None

    sc = status_code
    if sc < 200:
        status_class = "1xx"
    elif sc < 300:
        status_class = "2xx"
    elif sc < 400:
        status_class = "3xx"
    elif sc < 500:
        status_class = "4xx"
    else:
        status_class = "5xx"

    method_u = (method or "GET").upper()
    route_l = route or "unknown"
    dur = max(0.0, float(duration_sec))

    _http_requests_total.labels(method_u, route_l, status_class).inc()
    _http_request_duration_seconds.labels(method_u, route_l).observe(dur)

    with _snap_lock:
        if status_class == "5xx":
            _http_by_class["5xx"] += 1
        elif status_class == "4xx":
            _http_by_class["4xx"] += 1
        else:
            _http_by_class["2xx"] += 1
        _http_duration_samples.append(dur * 1000.0)


def record_raw_chat_if_applicable(
    *,
    path: str,
    method: str,
    status_code: int,
    duration_sec: float,
) -> None:
    if method.upper() != "POST":
        return
    p = path.split("?", 1)[0]
    if not (p.endswith("/chat/completions") or p.endswith("/chat/completions/")):
        return
    if not (p.startswith("/raw/") or p == "/raw/chat/completions"):
        return

    _ensure_metrics()
    assert _raw_chat_requests_total is not None
    assert _raw_chat_duration_seconds is not None

    sc = status_code
    if sc >= 500:
        outcome = "server_error"
    elif sc >= 400:
        outcome = "client_error"
    else:
        outcome = "success"
    dur = max(0.0, float(duration_sec))

    _raw_chat_requests_total.labels(outcome).inc()
    _raw_chat_duration_seconds.labels(outcome).observe(dur)

    with _snap_lock:
        if outcome in _raw_chat_by_outcome:
            _raw_chat_by_outcome[outcome] += 1


def get_telemetry_snapshot(
    *,
    event_loop_lag_ms_window_max: float,
    upstream_limit: int,
) -> dict:
    """
    Campos para `DashboardStatsResponse` (operaciones / alertas).
    `event_loop_lag_ms_window_max` viene de `get_loop_lag_snapshot()` (misma petición).
    `upstream_limit` debe coincidir con `get_upstream_limit()` (app_settings).
    """
    _ensure_metrics()

    with _snap_lock:
        h2 = _http_by_class["2xx"]
        h4 = _http_by_class["4xx"]
        h5 = _http_by_class["5xx"]
        http_total = h2 + h4 + h5
        ratio_5xx = (h5 / http_total) if http_total else 0.0
        dur_max = max(_http_duration_samples) if _http_duration_samples else 0.0
        rc_s = _raw_chat_by_outcome["success"]
        rc_c = _raw_chat_by_outcome["client_error"]
        rc_u = _raw_chat_by_outcome["server_error"]
        rl = _rate_limit_hits
        snap_tb = int(_snap_token_budget_blocks)
        snap_llm_tok = int(_snap_llm_tokens_recorded)
        with _slot_lock:
            slots_in = int(_upstream_chat_in_use) + int(_upstream_worker_in_use)
    slots_lim = max(0, int(upstream_limit))

    alert_lag = float(event_loop_lag_ms_window_max) > LAG_WINDOW_ALERT_MS
    alert_5xx = h5 > 0 and (
        http_total >= HTTP_5XX_MIN_REQUESTS and ratio_5xx >= HTTP_5XX_RATIO_ALERT
    )
    alert_slow = dur_max >= HTTP_SLOW_WINDOW_MAX_MS
    alert_rate = rl > 0
    alert_raw = rc_u > 0
    alert_upstream_cap = slots_lim > 0 and slots_in >= int(
        slots_lim * UPSTREAM_SATURATION_RATIO
    )

    return {
        "telemetry_http_requests_total": http_total,
        "telemetry_http_5xx_total": h5,
        "telemetry_http_5xx_ratio": round(ratio_5xx, 6),
        "telemetry_http_duration_window_max_ms": round(dur_max, 3),
        "telemetry_raw_chat_success_total": rc_s,
        "telemetry_raw_chat_client_error_total": rc_c,
        "telemetry_raw_chat_upstream_error_total": rc_u,
        "telemetry_rate_limit_exceeded_total": rl,
        "telemetry_upstream_slots_in_use": slots_in,
        "telemetry_upstream_slots_limit": slots_lim,
        "telemetry_token_budget_blocks_total": snap_tb,
        "telemetry_llm_tokens_recorded_process_total": snap_llm_tok,
        "alert_event_loop_lag": alert_lag,
        "alert_http_server_errors": alert_5xx,
        "alert_http_slow_requests": alert_slow,
        "alert_rate_limit": alert_rate,
        "alert_raw_upstream_errors": alert_raw,
        "alert_upstream_near_capacity": alert_upstream_cap,
    }


def reset_telemetry_for_tests() -> None:
    """Solo tests: vuelve a cero contadores en memoria y muestras (no reinicia Prometheus)."""
    global _rate_limit_hits, _upstream_chat_in_use, _upstream_worker_in_use
    global _snap_token_budget_blocks, _snap_llm_tokens_recorded
    with _snap_lock:
        _http_by_class["2xx"] = 0
        _http_by_class["4xx"] = 0
        _http_by_class["5xx"] = 0
        _http_duration_samples.clear()
        _raw_chat_by_outcome["success"] = 0
        _raw_chat_by_outcome["client_error"] = 0
        _raw_chat_by_outcome["server_error"] = 0
        _rate_limit_hits = 0
        _snap_token_budget_blocks = 0
        _snap_llm_tokens_recorded = 0
    with _slot_lock:
        _upstream_chat_in_use = 0
        _upstream_worker_in_use = 0
    _ensure_metrics()
    if _upstream_slots_in_use is not None:
        _upstream_slots_in_use.set(0)


# Inicializar registro al importar (métricas registradas antes del primer scrape)
_ensure_metrics()
