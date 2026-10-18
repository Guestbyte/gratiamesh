#!/usr/bin/env python3
"""
Test de carga para chat completions (/raw/v1/chat/completions).

Mock LLM: activa con GRATIA_LOAD_TEST_MOCK_LLM=1 en el backend
para no consumir tokens reales.

Uso:
    # Requiere backend con mock LLM activado
    GRATIA_LOAD_TEST_MOCK_LLM=1 make docker-run-load

    # En otra terminal:
    python3 scripts/load_test_chat.py --model "gpt-4o-mini"

Guarda resultados en test-results/load/ (mismo historial que load_test.py).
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
DEFAULT_CONCURRENCY = 10
DEFAULT_REQUESTS = 200
DEFAULT_TIMEOUT = 30
DEFAULT_USERNAME = "root"
DEFAULT_PASSWORD = "root"
DEFAULT_MODEL = "gpt-4o-mini"

RESULTS_DIR = Path("test-results/load")


@dataclass
class EndpointResult:
    endpoint: str
    mode: str  # "non-stream" | "stream"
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
    tokens_prompt_avg: float
    tokens_completion_avg: float


@dataclass
class LoadTestResult:
    timestamp: str
    url: str
    concurrency: int
    requests_per_endpoint: int
    duration_seconds: float
    mode: str
    model: str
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


async def do_login_and_get_api_key(
    base_url: str, username: str, password: str, timeout: int
) -> tuple[str, int]:
    """Login + obtener api_key del usuario autenticado."""
    async with httpx.AsyncClient(timeout=timeout) as client:
        # Login
        r = await client.post(
            f"{base_url}/api/v1/auth/login",
            json={"username": username, "password": password},
        )
        if r.status_code != 200:
            print(f"[ERROR] Login falló: {r.status_code} {r.text}")
            sys.exit(1)

        user = r.json()
        user_id = user.get("id")
        if not user_id:
            print("[ERROR] No se obtuvo user_id del login")
            sys.exit(1)

        # Obtener api_key via regenerate
        r2 = await client.post(
            f"{base_url}/api/v1/users/{user_id}/regenerate-api-key"
        )
        if r2.status_code != 200:
            print(f"[ERROR] No se pudo obtener api_key: {r2.status_code} {r2.text}")
            sys.exit(1)

        api_key = r2.json().get("api_key")
        if not api_key:
            print("[ERROR] Respuesta sin api_key")
            sys.exit(1)

        return api_key, int(user_id)


def _chat_body(model: str, stream: bool = False) -> dict[str, Any]:
    return {
        "model": model,
        "messages": [
            {"role": "system", "content": "Eres un asistente útil."},
            {"role": "user", "content": "Escribe un párrafo corto sobre inteligencia artificial."},
        ],
        "temperature": 0.7,
        "max_tokens": 100,
        "stream": stream,
    }


async def benchmark_chat(
    base_url: str,
    api_key: str,
    model: str,
    stream: bool,
    concurrency: int,
    total_requests: int,
    timeout: int,
) -> EndpointResult:
    latencies: list[float] = []
    success = 0
    failed = 0
    timeouts = 0
    conn_errors = 0
    prompt_tokens: list[int] = []
    completion_tokens: list[int] = []
    completed = 0

    headers = {
        "Authorization": f"Bearer {api_key}",
        "Content-Type": "application/json",
    }
    body = _chat_body(model, stream=stream)

    async def worker(client: httpx.AsyncClient) -> None:
        nonlocal success, failed, timeouts, conn_errors, completed
        while True:
            if completed >= total_requests:
                break
            start = time.perf_counter()
            try:
                if stream:
                    # Streaming: medimos tiempo hasta último chunk
                    r = await client.post(
                        f"{base_url}/raw/v1/chat/completions",
                        headers=headers,
                        json=body,
                        timeout=timeout,
                    )
                    if r.status_code == 200:
                        # Consumir stream completo para medir tiempo real
                        chunk_count = 0
                        async for line in r.aiter_lines():
                            if line.strip():
                                chunk_count += 1
                        elapsed_ms = (time.perf_counter() - start) * 1000
                        latencies.append(elapsed_ms)
                        success += 1
                    else:
                        elapsed_ms = (time.perf_counter() - start) * 1000
                        latencies.append(elapsed_ms)
                        failed += 1
                else:
                    r = await client.post(
                        f"{base_url}/raw/v1/chat/completions",
                        headers=headers,
                        json=body,
                        timeout=timeout,
                    )
                    elapsed_ms = (time.perf_counter() - start) * 1000
                    latencies.append(elapsed_ms)
                    if r.status_code == 200:
                        success += 1
                        data = r.json()
                        usage = data.get("usage", {})
                        if isinstance(usage, dict):
                            pt = usage.get("prompt_tokens", 0)
                            ct = usage.get("completion_tokens", 0)
                            if pt:
                                prompt_tokens.append(int(pt))
                            if ct:
                                completion_tokens.append(int(ct))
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

    start_time = time.perf_counter()
    limits = httpx.Limits(max_connections=concurrency * 2, max_keepalive_connections=concurrency)
    async with httpx.AsyncClient(timeout=timeout, limits=limits) as client:
        tasks = [asyncio.create_task(worker(client)) for _ in range(concurrency)]
        while completed < total_requests:
            await asyncio.sleep(0.05)
        await asyncio.sleep(0.1)
        for t in tasks:
            t.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)

    elapsed = time.perf_counter() - start_time
    sorted_latencies = sorted(latencies)
    total = success + failed
    rps = total / elapsed if elapsed > 0 else 0.0

    return EndpointResult(
        endpoint="/raw/v1/chat/completions",
        mode="stream" if stream else "non-stream",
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
        tokens_prompt_avg=statistics.mean(prompt_tokens) if prompt_tokens else 0.0,
        tokens_completion_avg=statistics.mean(completion_tokens) if completion_tokens else 0.0,
    )


def save_json(run_result: LoadTestResult) -> Path:
    RESULTS_DIR.mkdir(parents=True, exist_ok=True)
    path = RESULTS_DIR / f"chat_{now_filename()}.json"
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
    lines.append("_Generado automáticamente por `scripts/load_test.py` / `scripts/load_test_chat.py`._")
    lines.append("")

    with open(RESULTS_DIR / "README.md", "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")


def print_summary(result: LoadTestResult) -> None:
    print("\n" + "=" * 70)
    print(f"  RESULTADOS CHAT — {result.timestamp}")
    print(f"  URL: {result.url}  |  Modelo: {result.model}  |  Concurrencia: {result.concurrency}")
    print("=" * 70)
    for ep in result.endpoints:
        print(f"\n  Endpoint: {ep.endpoint}  ({ep.mode})")
        print("  ──────────────────────────────────────────────────")
        print(f"  Total requests  : {ep.total:,}")
        print(f"  Éxitos (2xx)    : {ep.success:,}")
        print(f"  Fallos          : {ep.failed:,}  (timeouts: {ep.timeouts}, conn: {ep.conn_errors})")
        print(f"  RPS             : {ep.rps:,.0f}")
        print(f"  Latencia min/mean/max : {ep.latency_min_ms:.2f} / {ep.latency_mean_ms:.2f} / {ep.latency_max_ms:.2f} ms")
        print(f"  Latencia p50/p75/p90  : {ep.latency_p50_ms:.2f} / {ep.latency_p75_ms:.2f} / {ep.latency_p90_ms:.2f} ms")
        print(f"  Latencia p95/p99      : {ep.latency_p95_ms:.2f} / {ep.latency_p99_ms:.2f} ms")
        print(f"  Tokens prompt/completion avg : {ep.tokens_prompt_avg:.1f} / {ep.tokens_completion_avg:.1f}")
        print(f"  Duración        : {ep.duration_s:.2f} s")
    print("=" * 70)
    print(f"  Archivo guardado: {result.timestamp}")
    print("=" * 70 + "\n")


def main() -> None:
    parser = argparse.ArgumentParser(description="Test de carga para chat completions")
    parser.add_argument("--url", default=DEFAULT_URL, help=f"Base URL (default: {DEFAULT_URL})")
    parser.add_argument("--model", default=DEFAULT_MODEL, help=f"Modelo LLM (default: {DEFAULT_MODEL})")
    parser.add_argument("--stream", action="store_true", help="Usar streaming (stream=True)")
    parser.add_argument("--concurrency", type=int, default=DEFAULT_CONCURRENCY, help=f"Concurrentes (default: {DEFAULT_CONCURRENCY})")
    parser.add_argument("--requests", type=int, default=DEFAULT_REQUESTS, help=f"Requests (default: {DEFAULT_REQUESTS})")
    parser.add_argument("--timeout", type=int, default=DEFAULT_TIMEOUT, help=f"Timeout segundos (default: {DEFAULT_TIMEOUT})")
    parser.add_argument("--username", default=DEFAULT_USERNAME, help="Usuario (default: root)")
    parser.add_argument("--password", default=DEFAULT_PASSWORD, help="Contraseña (default: root)")
    parser.add_argument("--silent", action="store_true", help="No imprimir resumen")

    args = parser.parse_args()

    asyncio.run(preflight_check(args.url, args.timeout))

    print(f"[INFO] Login como {args.username} ...")
    api_key, user_id = asyncio.run(
        do_login_and_get_api_key(args.url, args.username, args.password, args.timeout)
    )
    print(f"[INFO] API key obtenida: ...{api_key[-8:]}")

    print(f"[INFO] Modelo: {args.model}")
    print(f"[INFO] Modo: {'streaming' if args.stream else 'non-streaming'}")
    print(f"[INFO] Requests: {args.requests:,} | Concurrentes: {args.concurrency}")

    start_all = time.perf_counter()
    endpoints_results: list[EndpointResult] = []

    mode_str = "stream" if args.stream else "non-stream"
    print(f"\n[INFO] Testeando /raw/v1/chat/completions ({mode_str}) ...")
    er = asyncio.run(
        benchmark_chat(
            args.url,
            api_key,
            args.model,
            args.stream,
            args.concurrency,
            args.requests,
            args.timeout,
        )
    )
    endpoints_results.append(er)
    print(
        f"[INFO] → {er.success:,}/{er.total:,} éxitos, {er.rps:,.0f} RPS, p50={er.latency_p50_ms:.1f}ms"
    )

    total_duration = time.perf_counter() - start_all

    result = LoadTestResult(
        timestamp=now_iso(),
        url=args.url,
        concurrency=args.concurrency,
        requests_per_endpoint=args.requests,
        duration_seconds=total_duration,
        mode=mode_str,
        model=args.model,
        endpoints=endpoints_results,
    )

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
