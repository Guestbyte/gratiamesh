#!/usr/bin/env python3
import json
import os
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


def load_sandbox_from_seed_file():
    with open(SEED_FILE, "r", encoding="utf-8") as handle:
        seed = json.load(handle)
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


class CommandRegistry:
    def __init__(self, sandbox):
        self.sandbox = sandbox
        self.commands = {}
        for item in sandbox.get("commands", []):
            namespace = {}
            exec(item["source_code"], namespace)
            execute = namespace.get("execute")
            if not callable(execute):
                raise RuntimeError(f"command {item['name']} does not define execute(input)")
            self.commands[item["name"]] = {
                "description": item.get("description", ""),
                "input_schema": item.get("input_schema", {"type": "object"}),
                "execute": execute,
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
        return command["execute"](payload)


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
        registry = get_registry()
        if self.path == "/health":
            self._write_json(
                200,
                {
                    "ok": True,
                    "sandbox": SANDBOX_NAME,
                    "commands": list(registry.commands.keys()),
                    "snapshot_url": SNAPSHOT_URL or None,
                },
            )
            return
        self._write_json(404, {"error": "not found"})

    def do_POST(self):
        if self.path != "/mcp":
            self._write_json(404, {"error": "not found"})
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
        except Exception as exc:  # noqa: BLE001 - PoC runner needs readable failures.
            self._write_json(
                200,
                {
                    "jsonrpc": "2.0",
                    "id": request_id,
                    "error": {
                        "code": -32000,
                        "message": str(exc),
                        "data": traceback.format_exc(limit=3),
                    },
                },
            )

    def log_message(self, fmt, *args):
        print(f"[mcp-runner] {self.address_string()} - {fmt % args}")


if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8080"))
    server = ThreadingHTTPServer(("0.0.0.0", port), Handler)
    print(
        f"[mcp-runner] serving sandbox={SANDBOX_NAME} port={port} "
        f"snapshot={SNAPSHOT_URL or 'seed:' + SEED_FILE}",
        flush=True,
    )
    server.serve_forever()
