#!/usr/bin/env python3
"""
Test de carga (load testing) para GratiaMesh.

Uso rápido:
    python scripts/load_test.py --endpoints /api/v1/health --requests 5000 --concurrency 50
    python scripts/load_test.py --auth --endpoints /api/v1/auth/me --requests 5000

Guarda resultados en:
    test-results/load/load_YYYY-MM-DD_HH-MM-SS.json  (run individual)
    test-results/load/history.jsonl                   (append histórico)
    test-results/load/README.md                       (tabla comparativa)
"""

from __future__ import annotations

import argparse
import asyncio
import json
import statistics
import sys
import time
from dataclasses import asdict, dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import httpx

DEFAULT_URL = "http://localhost:8000"
DEFAULT_CONCURRENCY = 50
DEFAULT_REQUESTS = 5000
DEFAULT_TIMEOUT = 10
DEFAULT_DURATION = 0  # 0 = usar --requests, >0 = segundos
DEFAULT_USERNAME = "root"
DEFAULT_PASSWORD = "root"

RESULTS_DIR = Path("test-results/load")


@dataclass
class EndpointResult:
    endpoint: str
    total: int
    success: int
    failed: int
    timeouts: int
    conn_errors: int
    rps: float
    latency_min_ms: float
    latency_max_ms: float
    latency_mean_ms: float
    latency_p50_ms: float
    latency_p75_ms: float
    latency_p90_ms: float
    latency_p95_ms: float
    latency_p99_ms: float
    duration_s: float


@dataclass
class LoadTestResult:
    timestamp: str
    url: str
    concurrency: int
    requests_per_endpoint: int
    duration_seconds: float
    mode: str  # "requests" | "duration"
    auth: bool
    endpoints: list[EndpointResult] = field(default_factory=list)
    error: str | None = None


def percentile(sorted_values: list[float], p: float) -> float:
    if not sorted_values:
        return 0.0
    k = (len(sorted_values) - 1) * (p / 100.0)
    f = int(k)
    c = f + 1
    if c >= len(sorted_values):
        return sorted_values[-1]
    d = k - f
    return sorted_values[f] * (1 - d) + sorted_values[c] * d


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def now_filename() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%d_%H-%M-%S")


async def preflight_check(base_url: str, timeout: int) -> None:
    try:
        async with httpx.AsyncClient(timeout=timeout) as client:
            r = await client.get(f"{base_url}/api/v1/health")
            if r.status_code != 200:
                print(f"[ERROR] Backend respondió {r.status_code} en /api/v1/health")
                sys.exit(1)
    except httpx.ConnectError as e:
        print(f"[ERROR] Backend no disponible en {base_url}. ¿Levantaste con `make dev`?")
        print(f"        Detalle: {e}")
        sys.exit(1)
    except Exception as e:
        print(f"[ERROR] No se pudo conectar al backend: {e}")
        sys.exit(1)


async def do_login(
    base_url: str, username: str, password: str, timeout: int
) -> dict[str, str]:
    async with httpx.AsyncClient(timeout=timeout) as client:
        r = await client.post(
            f"{base_url}/api/v1/auth/login",
            json={"username": username, "password": password},
        )
        if r.status_code != 200:
            print(f"[ERROR] Login falló: {r.status_code} {r.text}")
            sys.exit(1)
        session_cookie = None
        for cookie in r.cookies.jar:
            if cookie.name == "gratia_access_token":
                session_cookie = cookie.value
                break
        if not session_cookie:
            print("[ERROR] No se encontró cookie 'gratia_access_token' tras login")
            sys.exit(1)
        return {"gratia_access_token": session_cookie}


async def benchmark_endpoint(
    base_url: str,
    endpoint: str,
    concurrency: int,
    total_requests: int,
    timeout: int,
    cookies: dict[str, str] | None,
    duration_mode: bool = False,
    max_duration: float = 0.0,
) -> EndpointResult:
    """Ejecuta requests concurrentes y devuelve métricas."""

    latencies: list[float] = []
    success = 0
    failed = 0
    timeouts = 0
    conn_errors = 0
    completed = 0

    async def worker(client: httpx.AsyncClient, stop_event: asyncio.Event | None) -> None:
        nonlocal success, failed, timeouts, conn_errors, completed
        while True:
            if stop_event is not None and stop_event.is_set():
                break
            if not duration_mode and completed >= total_requests:
                break
            start = time.perf_counter()
            try:
                r = await client.get(
                    f"{base_url}{endpoint}",
                    cookies=cookies,
                    follow_redirects=False,
                )
                elapsed_ms = (time.perf_counter() - start) * 1000
                latencies.append(elapsed_ms)
                if 200 <= r.status_code < 300:
                    success += 1
                else:
                    failed += 1
            except httpx.TimeoutException:
                timeouts += 1
                failed += 1
            except httpx.ConnectError:
                conn_errors += 1
                failed += 1
            except Exception:
                failed += 1
            finally:
                completed += 1

    stop_event: asyncio.Event | None = None
    if duration_mode:
        stop_event = asyncio.Event()

    start_time = time.perf_counter()
    limits = httpx.Limits(max_connections=concurrency * 2, max_keepalive_connections=concurrency)
    async with httpx.AsyncClient(timeout=timeout, limits=limits) as client:
        tasks = [asyncio.create_task(worker(client, stop_event)) for _ in range(concurrency)]
        if duration_mode:
            await asyncio.sleep(max_duration)
            stop_event.set()
            # Esperar a que workers terminen sus requests pendientes (con límite)
            try:
                await asyncio.wait_for(asyncio.gather(*tasks, return_exceptions=True), timeout=timeout * 5 + 5)
            except asyncio.TimeoutError:
                for t in tasks:
                    t.cancel()
                await asyncio.gather(*tasks, return_exceptions=True)
        else:
            # Esperar a que el total se complete
            while completed < total_requests:
                await asyncio.sleep(0.05)
            # Dar tiempo a que las tasks terminen su iteración actual
            await asyncio.sleep(0.1)
            for t in tasks:
                t.cancel()
            await asyncio.gather(*tasks, return_exceptions=True)

    elapsed = time.perf_counter() - start_time

    sorted_latencies = sorted(latencies)
    total = success + failed
    rps = total / elapsed if elapsed > 0 else 0.0

    return EndpointResult(
        endpoint=endpoint,
        total=total,
        success=success,
        failed=failed,
        timeouts=timeouts,
        conn_errors=conn_errors,
        rps=rps,
        latency_min_ms=min(latencies) if latencies else 0.0,
        latency_max_ms=max(latencies) if latencies else 0.0,
        latency_mean_ms=statistics.mean(latencies) if latencies else 0.0,
        latency_p50_ms=percentile(sorted_latencies, 50),
        latency_p75_ms=percentile(sorted_latencies, 75),
        latency_p90_ms=percentile(sorted_latencies, 90),
        latency_p95_ms=percentile(sorted_latencies, 95),
        latency_p99_ms=percentile(sorted_latencies, 99),
        duration_s=elapsed,
    )


def save_json(run_result: LoadTestResult) -> Path:
    RESULTS_DIR.mkdir(parents=True, exist_ok=True)
    path = RESULTS_DIR / f"load_{now_filename()}.json"
    # Convertir dataclasses a dict
    data = asdict(run_result)
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, indent=2, ensure_ascii=False)
    return path


def append_history(run_result: LoadTestResult) -> None:
    RESULTS_DIR.mkdir(parents=True, exist_ok=True)
    history_path = RESULTS_DIR / "history.jsonl"
    with open(history_path, "a", encoding="utf-8") as f:
        f.write(json.dumps(asdict(run_result), ensure_ascii=False) + "\n")


def regenerate_readme() -> None:
    """Regenera README.md con tabla comparativa desde history.jsonl."""
    history_path = RESULTS_DIR / "history.jsonl"
    if not history_path.exists():
        return

    runs: list[dict[str, Any]] = []
    with open(history_path, "r", encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if line:
                runs.append(json.loads(line))

    if not runs:
        return

    lines = [
        "# Historial de Tests de Carga",
        "",
        "Tabla comparativa de ejecuciones. Cada fila es un endpoint testeado en una ejecución.",
        "",
        "| Fecha | Endpoint | Auth | Conc | Modo | Total | Éxitos | Fallos | RPS | p50 (ms) | p99 (ms) | Duración (s) |",
        "|-------|----------|------|------|------|-------|--------|--------|-----|----------|----------|--------------|",
    ]

    for run in runs:
        ts = run.get("timestamp", "")
        if "T" in ts:
            ts = ts.replace("T", " ").replace("Z", "")
        conc = run.get("concurrency", 0)
        auth = "Sí" if run.get("auth") else "No"
        mode = run.get("mode", "requests")
        for ep in run.get("endpoints", []):
            endpoint = ep.get("endpoint", "")
            total = ep.get("total", 0)
            success = ep.get("success", 0)
            failed = ep.get("failed", 0)
            rps = f"{ep.get('rps', 0):,.0f}"
            p50 = f"{ep.get('latency_p50_ms', 0):.1f}"
            p99 = f"{ep.get('latency_p99_ms', 0):.1f}"
            dur = f"{ep.get('duration_s', 0):.2f}"
            lines.append(
                f"| {ts} | `{endpoint}` | {auth} | {conc} | {mode} | {total} | {success} | {failed} | {rps} | {p50} | {p99} | {dur} |"
            )

    lines.append("")
    lines.append("_Generado automáticamente por `scripts/load_test.py`._")
    lines.append("")

    with open(RESULTS_DIR / "README.md", "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")


def print_summary(result: LoadTestResult) -> None:
    print("\n" + "=" * 70)
    print(f"  RESULTADOS — {result.timestamp}")
    print(f"  URL: {result.url}  |  Auth: {result.auth}  |  Concurrencia: {result.concurrency}")
    print(f"  Modo: {result.mode}")
    print("=" * 70)
    for ep in result.endpoints:
        print(f"\n  Endpoint: {ep.endpoint}")
        print("  ──────────────────────────────────────────────────")
        print(f"  Total requests  : {ep.total:,}")
        print(f"  Éxitos (2xx)    : {ep.success:,}")
        print(f"  Fallos          : {ep.failed:,}  (timeouts: {ep.timeouts}, conn: {ep.conn_errors})")
        print(f"  RPS             : {ep.rps:,.0f}")
        print(f"  Latencia min/mean/max : {ep.latency_min_ms:.2f} / {ep.latency_mean_ms:.2f} / {ep.latency_max_ms:.2f} ms")
        print(f"  Latencia p50/p75/p90  : {ep.latency_p50_ms:.2f} / {ep.latency_p75_ms:.2f} / {ep.latency_p90_ms:.2f} ms")
        print(f"  Latencia p95/p99      : {ep.latency_p95_ms:.2f} / {ep.latency_p99_ms:.2f} ms")
        print(f"  Duración        : {ep.duration_s:.2f} s")
    print("=" * 70)
    print(f"  Archivo guardado: {result.timestamp}")
    print("=" * 70 + "\n")


def main() -> None:
    parser = argparse.ArgumentParser(description="Test de carga para GratiaMesh")
    parser.add_argument("--url", default=DEFAULT_URL, help=f"Base URL (default: {DEFAULT_URL})")
    parser.add_argument(
        "--endpoints",
        nargs="+",
        default=["/api/v1/health"],
        help="Endpoints a testear (default: /api/v1/health)",
    )
    parser.add_argument(
        "--concurrency", type=int, default=DEFAULT_CONCURRENCY, help=f"Concurrentes (default: {DEFAULT_CONCURRENCY})"
    )
    parser.add_argument(
        "--requests", type=int, default=DEFAULT_REQUESTS, help=f"Requests por endpoint (default: {DEFAULT_REQUESTS})"
    )
    parser.add_argument(
        "--duration", type=int, default=DEFAULT_DURATION, help="Segundos por endpoint (ignora --requests)"
    )
    parser.add_argument(
        "--timeout", type=int, default=DEFAULT_TIMEOUT, help=f"Timeout segundos (default: {DEFAULT_TIMEOUT})"
    )
    parser.add_argument("--auth", action="store_true", help="Requiere login antes del benchmark")
    parser.add_argument("--username", default=DEFAULT_USERNAME, help="Usuario (default: root)")
    parser.add_argument("--password", default=DEFAULT_PASSWORD, help="Contraseña (default: root)")
    parser.add_argument(
        "--silent", action="store_true", help="No imprimir resumen en consola (útil desde Makefile)"
    )

    args = parser.parse_args()

    # Pre-flight
    asyncio.run(preflight_check(args.url, args.timeout))

    # Login si auth
    cookies: dict[str, str] | None = None
    if args.auth:
        print(f"[INFO] Login como {args.username} ...")
        cookies = asyncio.run(do_login(args.url, args.username, args.password, args.timeout))
        print(f"[INFO] Sesión obtenida: gratia_access_token=...{cookies['gratia_access_token'][-8:]}")

    # Determinar modo
    if args.duration > 0:
        mode = "duration"
        requests_per_ep = 0
        print(f"[INFO] Modo duración: {args.duration}s por endpoint, {args.concurrency} concurrentes")
    else:
        mode = "requests"
        requests_per_ep = args.requests
        print(f"[INFO] Modo requests: {args.requests:,} por endpoint, {args.concurrency} concurrentes")

    print(f"[INFO] Endpoints: {', '.join(args.endpoints)}")

    # Benchmark
    start_all = time.perf_counter()
    endpoints_results: list[EndpointResult] = []
    for ep in args.endpoints:
        print(f"\n[INFO] Testeando {ep} ...")
        if mode == "duration":
            er = asyncio.run(
                benchmark_endpoint(
                    args.url,
                    ep,
                    args.concurrency,
                    0,
                    args.timeout,
                    cookies,
                    duration_mode=True,
                    max_duration=args.duration,
                )
            )
        else:
            er = asyncio.run(
                benchmark_endpoint(
                    args.url,
                    ep,
                    args.concurrency,
                    requests_per_ep,
                    args.timeout,
                    cookies,
                )
            )
        endpoints_results.append(er)
        print(f"[INFO] {ep} → {er.success:,}/{er.total:,} éxitos, {er.rps:,.0f} RPS, p50={er.latency_p50_ms:.1f}ms")

    total_duration = time.perf_counter() - start_all

    result = LoadTestResult(
        timestamp=now_iso(),
        url=args.url,
        concurrency=args.concurrency,
        requests_per_endpoint=requests_per_ep,
        duration_seconds=total_duration,
        mode=mode,
        auth=args.auth,
        endpoints=endpoints_results,
    )

    # Guardar resultados
    json_path = save_json(result)
    append_history(result)
    regenerate_readme()

    if not args.silent:
        print_summary(result)
        print(f"[INFO] JSON guardado: {json_path}")
        print(f"[INFO] Historial:    {RESULTS_DIR / 'history.jsonl'}")
        print(f"[INFO] Tabla:        {RESULTS_DIR / 'README.md'}")


if __name__ == "__main__":
    main()
