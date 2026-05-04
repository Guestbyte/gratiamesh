"""
Muestreo ligero del retraso del event loop (event-loop lag).

Se programa un `asyncio.sleep(interval)` y se compara el tiempo transcurrido con
`interval`. Si el bucle está ocupado (CPU en el hilo, muchas tareas listas, o
código bloqueante), el callback del sleep se retrasa y la diferencia (en ms) es
una señal de "salud" del loop.

Nota: con varios workers de uvicorn, cada proceso tiene su propio loop; el KPI
refleja solo el proceso que atendió el request de `/dashboard/stats`.
"""

from __future__ import annotations

import asyncio
import threading
import time
from collections import deque

# Intervalo de muestreo: equilibrio entre overhead y reactividad (~20 muestras/s).
_SAMPLE_INTERVAL_SEC = 0.05
# Ventana deslizante para "pico reciente" (60 × 50 ms ≈ 3 s).
_WINDOW_MAX_SAMPLES = 60

_lock = threading.Lock()
_last_lag_ms: float = 0.0
_window_max_ms: float = 0.0
_samples: deque[float] = deque(maxlen=_WINDOW_MAX_SAMPLES)


def _record_sample(lag_ms: float) -> None:
    global _last_lag_ms, _window_max_ms
    with _lock:
        _last_lag_ms = lag_ms
        _samples.append(lag_ms)
        _window_max_ms = max(_samples) if _samples else 0.0
    try:
        from backend.core.sofia_metrics import observe_loop_lag_ms

        observe_loop_lag_ms(lag_ms)
    except Exception:
        pass


def get_loop_lag_snapshot() -> dict[str, float]:
    """Valores para KPIs; seguros de leer desde cualquier hilo (p. ej. handler sync)."""
    with _lock:
        return {
            "event_loop_lag_ms_last": round(_last_lag_ms, 3),
            "event_loop_lag_ms_window_max": round(_window_max_ms, 3),
        }


async def run_event_loop_lag_loop() -> None:
    """Bucle de fondo: mantener en la misma tarea/asyncio loop que el servidor."""
    while True:
        expected = _SAMPLE_INTERVAL_SEC
        t0 = time.perf_counter()
        await asyncio.sleep(expected)
        elapsed = time.perf_counter() - t0
        lag_ms = max(0.0, (elapsed - expected) * 1000.0)
        _record_sample(lag_ms)
