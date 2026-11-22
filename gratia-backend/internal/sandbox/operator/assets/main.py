#!/usr/bin/env python3
import hmac
import json
import os
import subprocess
import sys
import time
import traceback
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


PROTOCOL_VERSION = "2025-03-26"
SEED_FILE = os.environ.get("GRATIA_MCP_SEED_FILE", "/app/seed.json")
SANDBOX_NAME = os.environ.get("GRATIA_MCP_SANDBOX", "poc-python")
SNAPSHOT_URL = os.environ.get("GRATIA_SNAPSHOT_URL", "").strip()
SNAPSHOT_KEY = os.environ.get("GRATIA_MCP_PUBLISH_KEY", "dev-mcp-key")
SNAPSHOT_TTL = int(os.environ.get("GRATIA_SNAPSHOT_TTL_SEC", "30"))
RUNTIME_PORT = int(os.environ.get("GRATIA_RUNTIME_PORT", "9414"))
API_BASE_URL = (os.environ.get("GRATIA_API_BASE_URL") or "").rstrip("/")
DEFAULT_EXECUTION_TIMEOUT_SEC = 60
MAX_EXECUTION_TIMEOUT_SEC = 120
MCP_KEY_HEADER = "X-Gratia-MCP-Key"

# Secrets never inherited by untrusted Execute children.
_SECRET_ENV_KEYS = (
    "GRATIA_MCP_PUBLISH_KEY",
    "GRATIA_SANDBOX_RUNTIME_KEY",
    "GRATIA_API_KEY",
    "JWT_SECRET",
)


def execute_child_env():
    env = {k: v for k, v in os.environ.items() if k not in _SECRET_ENV_KEYS}
    env["GRATIA_RUNTIME_URL"] = f"http://127.0.0.1:{RUNTIME_PORT}"
    env.pop("GRATIA_MCP_PUBLISH_KEY", None)
    # ConfigMap mounts SDK at /app/gratia_client.py
    pp = env.get("PYTHONPATH", "")
    env["PYTHONPATH"] = "/app" if not pp else "/app:" + pp
    return env

_registry = None
_registry_loaded_at = 0.0


def validate_input(schema, payload):
    if not schema:
        return
    if schema.get("type") == "object":
        if not isinstance(payload, dict):
            raise ValueError("input must be an object")
        required = schema.get("required", [])
        for key in required:
            if key not in payload:
                raise ValueError(f"missing required field: {key}")
        properties = schema.get("properties", {})
        for key, value in payload.items():
            prop = properties.get(key)
            if not prop:
                continue
            expected = prop.get("type")
            if expected == "number" and not isinstance(value, (int, float)):
                raise ValueError(f"field {key} must be a number")
            if expected == "integer" and not isinstance(value, int):
                raise ValueError(f"field {key} must be an integer")
            if expected == "string" and not isinstance(value, str):
                raise ValueError(f"field {key} must be a string")
            if expected == "boolean" and not isinstance(value, bool):
                raise ValueError(f"field {key} must be a boolean")


def fetch_sandbox_from_api():
    req = urllib.request.Request(SNAPSHOT_URL)
    req.add_header("X-Gratia-MCP-Key", SNAPSHOT_KEY)
    with urllib.request.urlopen(req, timeout=15) as resp:
        data = json.loads(resp.read().decode("utf-8"))
    commands = data.get("commands") or []
    return {"name": data.get("name", SANDBOX_NAME), "commands": commands}


def is_health_path(path):
    return path.split("?", 1)[0] == "/health"


def load_sandbox_from_seed_file():
    with open(SEED_FILE, "r", encoding="utf-8") as handle:
        seed = json.load(handle)
    # Flat snapshot JSON written by operator deploy (published snapshot).
    if seed.get("name") == SANDBOX_NAME and isinstance(seed.get("commands"), list):
        return seed
    for sandbox in seed.get("sandboxes", []):
        if sandbox.get("name") == SANDBOX_NAME:
            return sandbox
    raise RuntimeError(f"sandbox {SANDBOX_NAME!r} not found in {SEED_FILE}")


def load_sandbox_definition():
    if SNAPSHOT_URL:
        try:
            sandbox = fetch_sandbox_from_api()
            print(
                f"[mcp-runner] loaded snapshot from API commands={len(sandbox.get('commands', []))}",
                flush=True,
            )
            return sandbox
        except (urllib.error.URLError, TimeoutError, json.JSONDecodeError, RuntimeError) as exc:
            print(f"[mcp-runner] snapshot fetch failed, falling back to seed: {exc}", flush=True)
    return load_sandbox_from_seed_file()


def normalize_execution_timeout_sec(raw):
    try:
        value = int(raw)
    except (TypeError, ValueError):
        value = DEFAULT_EXECUTION_TIMEOUT_SEC
    if value <= 0:
        value = DEFAULT_EXECUTION_TIMEOUT_SEC
    if value > MAX_EXECUTION_TIMEOUT_SEC:
        value = MAX_EXECUTION_TIMEOUT_SEC
    return value


def python_executable():
    for candidate in (
        os.environ.get("GRATIA_PYTHON_BIN", ""),
        sys.executable,
        "/usr/local/bin/python",
        "/usr/bin/python3",
        "python3",
    ):
        if not candidate:
            continue
        if candidate in ("python3", "python") or os.path.isfile(candidate):
            return candidate
    return "python3"


_EXECUTE_WORKER = r"""
import json, sys
try:
    msg = json.loads(sys.stdin.read())
    namespace = {}
    exec(msg["source_code"], namespace)
    execute = namespace.get("execute")
    if not callable(execute):
        raise RuntimeError("command does not define execute(input)")
    args = msg.get("arguments") or {}
    if not isinstance(args, dict):
        args = {}
    result = execute(args)
    print(json.dumps({"ok": True, "result": result}))
except Exception as exc:
    print(json.dumps({"ok": False, "error": str(exc)}))
    sys.exit(1)
"""


def run_execute_with_timeout(source_code, arguments, timeout_sec):
    payload = json.dumps({"source_code": source_code, "arguments": arguments})
    try:
        completed = subprocess.run(
            [python_executable(), "-c", _EXECUTE_WORKER],
            input=payload.encode("utf-8"),
            capture_output=True,
            timeout=timeout_sec,
            check=False,
            env=execute_child_env(),
        )
    except subprocess.TimeoutExpired as exc:
        raise TimeoutError(f"command execution exceeded {timeout_sec}s limit") from exc

    stdout = (completed.stdout or b"").decode("utf-8").strip()
    if not stdout:
        stderr = (completed.stderr or b"").decode("utf-8").strip()
        raise RuntimeError(stderr or f"command worker exited with code {completed.returncode}")
    msg = json.loads(stdout)
    if msg.get("ok"):
        return msg.get("result")
    err = msg.get("error") or "command failed"
    raise RuntimeError(err)


class CommandRegistry:
    def __init__(self, sandbox):
        self.sandbox = sandbox
        self.commands = {}
        for item in sandbox.get("commands", []):
            if "source_code" not in item:
                raise RuntimeError(f"command {item.get('name', '?')} missing source_code")
            name = item["name"]
            if name in self.commands:
                raise RuntimeError(f"duplicate command name: {name}")
            self.commands[name] = {
                "description": item.get("description", ""),
                "input_schema": item.get("input_schema", {"type": "object"}),
                "source_code": item["source_code"],
                "execution_timeout_sec": normalize_execution_timeout_sec(
                    item.get("execution_timeout_sec", DEFAULT_EXECUTION_TIMEOUT_SEC)
                ),
            }

    def tools_list(self):
        items = []
        for name, command in self.commands.items():
            items.append(
                {
                    "name": name,
                    "description": command["description"],
                    "inputSchema": command["input_schema"],
                }
            )
        return items

    def call(self, name, arguments):
        if name not in self.commands:
            raise ValueError(f"unknown command: {name}")
        command = self.commands[name]
        payload = arguments if isinstance(arguments, dict) else {}
        validate_input(command["input_schema"], payload)
        return run_execute_with_timeout(
            command["source_code"],
            payload,
            command["execution_timeout_sec"],
        )


def get_registry():
    global _registry, _registry_loaded_at
    now = time.time()
    if _registry is None or (SNAPSHOT_URL and now - _registry_loaded_at >= SNAPSHOT_TTL):
        _registry = CommandRegistry(load_sandbox_definition())
        _registry_loaded_at = now
    return _registry


class Handler(BaseHTTPRequestHandler):
    def _write_json(self, status, body):
        encoded = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def do_GET(self):
        if is_health_path(self.path):
            commands = list(_registry.commands.keys()) if _registry else []
            self._write_json(
                200,
                {
                    "ok": True,
                    "sandbox": SANDBOX_NAME,
                    "commands": commands,
                    "snapshot_url": SNAPSHOT_URL or None,
                },
            )
            return
        get_registry()
        self._write_json(404, {"error": "not found"})

    def _authorize_mcp(self):
        expected = (SNAPSHOT_KEY or "").encode("utf-8")
        got = (self.headers.get(MCP_KEY_HEADER) or "").encode("utf-8")
        if not expected or len(got) != len(expected):
            return False
        return hmac.compare_digest(got, expected)

    def do_POST(self):
        if self.path != "/mcp":
            self._write_json(404, {"error": "not found"})
            return
        if not self._authorize_mcp():
            print(f"[mcp-runner] POST /mcp unauthorized client={self.address_string()}", flush=True)
            self._write_json(401, {"error": "unauthorized"})
            return
        print(f"[mcp-runner] POST /mcp client={self.address_string()}", flush=True)
        content_length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(content_length or 0)
        request_id = None
        try:
            payload = json.loads(raw or b"{}")
            request_id = payload.get("id")
            method = payload.get("method")
            params = payload.get("params") or {}
            registry = get_registry()

            if method == "initialize":
                print(f"[mcp-runner] initialize client={self.address_string()}", flush=True)
                self._write_json(
                    200,
                    {
                        "jsonrpc": "2.0",
                        "id": request_id,
                        "result": {
                            "protocolVersion": PROTOCOL_VERSION,
                            "serverInfo": {"name": SANDBOX_NAME, "version": "phase-0"},
                            "capabilities": {"tools": {}},
                        },
                    },
                )
                return

            if method == "tools/list":
                self._write_json(
                    200,
                    {"jsonrpc": "2.0", "id": request_id, "result": {"tools": registry.tools_list()}},
                )
                return

            if method == "tools/call":
                name = params.get("name", "")
                arguments = params.get("arguments") or {}
                print(
                    f"[mcp-runner] tools/call client={self.address_string()} tool={name!r} args={json.dumps(arguments, ensure_ascii=False)}",
                    flush=True,
                )
                result = registry.call(name, arguments)
                text = json.dumps(result)
                print(
                    f"[mcp-runner] tools/call ok tool={name!r} result={text[:300]}{'…' if len(text) > 300 else ''}",
                    flush=True,
                )
                self._write_json(
                    200,
                    {
                        "jsonrpc": "2.0",
                        "id": request_id,
                        "result": {
                            "content": [{"type": "text", "text": json.dumps(result)}],
                            "isError": False,
                        },
                    },
                )
                return

            self._write_json(
                200,
                {"jsonrpc": "2.0", "id": request_id, "error": {"code": -32601, "message": f"unknown method: {method}"}},
            )
        except Exception as exc:  # noqa: BLE001 - message only in JSON; stack in pod logs.
            print(
                f"[mcp-runner] tools/call error client={self.address_string()}: {exc}\n{traceback.format_exc(limit=5)}",
                flush=True,
            )
            self._write_json(
                200,
                {
                    "jsonrpc": "2.0",
                    "id": request_id,
                    "error": {
                        "code": -32000,
                        "message": str(exc),
                    },
                },
            )

    def log_request(self, code="-", size="-"):
        if is_health_path(self.path):
            return
        print(
            f"[mcp-runner] {self.address_string()} - \"{self.requestline}\" {code} {size}",
            flush=True,
        )

    def log_message(self, fmt, *args):
        line = fmt % args if args else fmt
        if "/health" in line:
            return
        print(f"[mcp-runner] {self.address_string()} - {line}", flush=True)


class RuntimeHandler(BaseHTTPRequestHandler):
    """Trusted loopback proxy: Execute → host → Gratia API (sb_* never in child)."""

    def log_message(self, fmt, *args):
        print(f"[runtime] {self.address_string()} - {fmt % args}", flush=True)

    def _write(self, status, body):
        raw = body if isinstance(body, (bytes, bytearray)) else json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        path = self.path.split("?", 1)[0]
        if path in ("/health", "/v1/health"):
            self._write(200, {"ok": True, "runtime": True})
            return
        if path.startswith("/v1/jobs/"):
            self._proxy("GET", "/api/v1/sandbox-runtime/jobs/" + path.rsplit("/", 1)[-1], b"")
            return
        self._write(404, {"error": "not found"})

    def do_POST(self):
        path = self.path.split("?", 1)[0]
        length = int(self.headers.get("Content-Length", "0") or 0)
        body = self.rfile.read(length) if length else b"{}"
        if path in ("/v1/invoke", "/v1/call_agent", "/v1/call_tool", "/v1/call_model"):
            # Normalize SDK shortcuts into invoke payload when path encodes kind.
            if path != "/v1/invoke":
                kind = path.rsplit("_", 1)[-1]  # agent|tool|model
                try:
                    payload = json.loads(body or b"{}")
                except json.JSONDecodeError:
                    payload = {}
                if "kind" not in payload:
                    payload["kind"] = kind
                body = json.dumps(payload).encode("utf-8")
            self._proxy("POST", "/api/v1/sandbox-runtime/invoke", body)
            return
        self._write(404, {"error": "not found"})

    def _proxy(self, method, api_path, body):
        if not API_BASE_URL or not SNAPSHOT_KEY:
            self._write(503, {"error": "runtime not configured"})
            return
        url = API_BASE_URL + api_path
        req = urllib.request.Request(url, data=body if method == "POST" else None, method=method)
        req.add_header("Authorization", f"Bearer {SNAPSHOT_KEY}")
        req.add_header("Content-Type", "application/json")
        depth = self.headers.get("X-Gratia-Sandbox-Depth")
        if depth:
            req.add_header("X-Gratia-Sandbox-Depth", depth)
        triggered = self.headers.get("X-Gratia-Triggered-By")
        if triggered:
            req.add_header("X-Gratia-Triggered-By", triggered)
        try:
            with urllib.request.urlopen(req, timeout=120) as resp:
                raw = resp.read()
                self.send_response(resp.status)
                self.send_header("Content-Type", resp.headers.get("Content-Type", "application/json"))
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)
        except urllib.error.HTTPError as exc:
            raw = exc.read() if exc.fp else b"{}"
            self.send_response(exc.code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)
        except Exception as exc:  # noqa: BLE001
            self._write(502, {"error": str(exc)})


def start_runtime_server():
    if not API_BASE_URL:
        print("[runtime] GRATIA_API_BASE_URL empty — helper proxy disabled", flush=True)
        return None
    srv = ThreadingHTTPServer(("127.0.0.1", RUNTIME_PORT), RuntimeHandler)
    import threading

    t = threading.Thread(target=srv.serve_forever, name="gratia-runtime", daemon=True)
    t.start()
    print(f"[runtime] loopback helpers on 127.0.0.1:{RUNTIME_PORT}", flush=True)
    return srv


if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8080"))
    start_runtime_server()
    # ponytail: operator InternalMCPURL is http://<pod>.svc:8080/mcp. TLS here breaks the contract.
    server = ThreadingHTTPServer(("0.0.0.0", port), Handler)  # NOSONAR
    print(
        f"[mcp-runner] serving sandbox={SANDBOX_NAME} port={port} "
        f"snapshot={SNAPSHOT_URL or 'seed:' + SEED_FILE}",
        flush=True,
    )
    server.serve_forever()  # NOSONAR
