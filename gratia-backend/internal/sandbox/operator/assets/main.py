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
DEFAULT_EXECUTION_TIMEOUT_SEC = 60
MAX_EXECUTION_TIMEOUT_SEC = 120
MCP_KEY_HEADER = "X-Gratia-MCP-Key"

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


if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8080"))
    # ponytail: operator InternalMCPURL is http://<pod>.svc:8080/mcp. TLS here breaks the contract.
    server = ThreadingHTTPServer(("0.0.0.0", port), Handler)  # NOSONAR
    print(
        f"[mcp-runner] serving sandbox={SANDBOX_NAME} port={port} "
        f"snapshot={SNAPSHOT_URL or 'seed:' + SEED_FILE}",
        flush=True,
    )
    server.serve_forever()  # NOSONAR
