#!/usr/bin/env python3
"""Unit tests for PoC MCP commands defined in fixtures/seed/dev-baseline.json.

Temporary Phase -1 coverage. Invoked from Go via TestPoCEcho_SeedCommands
(`make test` → go test ./internal/agents/...). No live LLM; fetch_post uses a
local HTTP stub instead of JSONPlaceholder.
"""

from __future__ import annotations

import json
import sys
import threading
import unittest
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SEED_PATH = ROOT / "fixtures" / "seed" / "dev-baseline.json"
SANDBOX_NAME = "poc-python"

# Golden userIds for posts used in playground orchestration (sum == 17).
GOLDEN_POSTS = {
    2: {"id": 2, "userId": 1, "title": "qui est esse", "body": "body-2"},
    23: {"id": 23, "userId": 3, "title": "maxime id vitae", "body": "body-23"},
    29: {"id": 29, "userId": 3, "title": "asperiores mollitia", "body": "body-29"},
    44: {"id": 44, "userId": 5, "title": "optio dolor", "body": "body-44"},
    50: {"id": 50, "userId": 5, "title": "repellendus qui", "body": "body-50"},
}


def load_commands():
    seed = json.loads(SEED_PATH.read_text(encoding="utf-8"))
    for sandbox in seed.get("sandboxes", []):
        if sandbox.get("name") == SANDBOX_NAME:
            out = {}
            for item in sandbox.get("commands", []):
                ns: dict = {}
                exec(item["source_code"], ns)  # noqa: S102 — seed fixture source
                execute = ns.get("execute")
                if not callable(execute):
                    raise RuntimeError(f"command {item['name']} missing execute")
                out[item["name"]] = execute
            return out
    raise RuntimeError(f"sandbox {SANDBOX_NAME!r} not in {SEED_PATH}")


class _StubHandler(BaseHTTPRequestHandler):
    def do_GET(self):  # noqa: N802
        if not self.path.startswith("/posts/"):
            self.send_error(404)
            return
        try:
            post_id = int(self.path.rsplit("/", 1)[-1])
        except ValueError:
            self.send_error(400)
            return
        post = GOLDEN_POSTS.get(post_id)
        if post is None:
            self.send_error(404)
            return
        body = json.dumps(post).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        return


class SeedCommandTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.commands = load_commands()
        cls.httpd = HTTPServer(("127.0.0.1", 0), _StubHandler)
        cls.port = cls.httpd.server_address[1]
        cls.thread = threading.Thread(target=cls.httpd.serve_forever, daemon=True)
        cls.thread.start()

        # Patch urllib inside fetch_post execute by rewriting Request URL host.
        # The seed hardcodes jsonplaceholder; we monkeypatch urlopen to rewrite.
        orig_urlopen = urllib.request.urlopen

        def urlopen_stub(req, timeout=None):  # noqa: ANN001
            url = req if isinstance(req, str) else req.full_url
            if "jsonplaceholder.typicode.com/posts/" in url:
                post_id = url.rstrip("/").rsplit("/", 1)[-1]
                local = f"http://127.0.0.1:{cls.port}/posts/{post_id}"
                return orig_urlopen(local, timeout=timeout)
            return orig_urlopen(req, timeout=timeout)

        cls._orig_urlopen = urllib.request.urlopen
        urllib.request.urlopen = urlopen_stub  # type: ignore[assignment]

    @classmethod
    def tearDownClass(cls):
        urllib.request.urlopen = cls._orig_urlopen  # type: ignore[assignment]
        cls.httpd.shutdown()

    def test_seed_has_add_and_fetch_post_only(self):
        # Core orchestration tools must stay; seed may also ship helpers
        # (fibonacci, workload, …) used by other demos.
        self.assertTrue({"add", "fetch_post"}.issubset(self.commands))

    def test_add_numbers_list(self):
        out = self.commands["add"]({"numbers": [4, 8, 10]})
        self.assertTrue(out["ok"])
        self.assertEqual(out["data"]["sum"], 22)

    def test_add_a_b(self):
        out = self.commands["add"]({"a": 1, "b": 1})
        self.assertTrue(out["ok"])
        self.assertEqual(out["data"]["sum"], 2)

    def test_add_golden_user_ids(self):
        numbers = [GOLDEN_POSTS[i]["userId"] for i in (2, 23, 29, 44, 50)]
        out = self.commands["add"]({"numbers": numbers})
        self.assertTrue(out["ok"])
        self.assertEqual(numbers, [1, 3, 3, 5, 5])
        self.assertEqual(out["data"]["sum"], 17)

    def test_fetch_post_2_full_fields(self):
        out = self.commands["fetch_post"]({"post_id": 2})
        self.assertTrue(out["ok"], out)
        data = out["data"]
        for key in ("id", "userId", "title", "body", "source"):
            self.assertIn(key, data)
        self.assertEqual(data["id"], 2)
        self.assertEqual(data["userId"], 1)
        self.assertIn("jsonplaceholder.typicode.com/posts/2", data["source"])

    def test_orchestration_sum_user_ids(self):
        """Mirrors playground: 5× fetch_post then 1× add → 17."""
        user_ids = []
        for post_id in (2, 23, 29, 44, 50):
            out = self.commands["fetch_post"]({"post_id": post_id})
            self.assertTrue(out["ok"], out)
            user_ids.append(out["data"]["userId"])
        summed = self.commands["add"]({"numbers": user_ids})
        self.assertTrue(summed["ok"])
        self.assertEqual(summed["data"]["sum"], 17)

    def test_agent_tools_binding_in_seed(self):
        seed = json.loads(SEED_PATH.read_text(encoding="utf-8"))
        bindings = [
            b for b in seed.get("agent_tools", []) if b.get("agent_indicator") == "poc-echo"
        ]
        self.assertEqual(len(bindings), 1)
        self.assertEqual(bindings[0]["tools"], ["add", "fetch_post"])
        tools = {t["name"] for t in seed.get("tools", [])}
        self.assertTrue({"add", "fetch_post"}.issubset(tools))
        agents = [a for a in seed.get("agents", []) if a.get("indicator") == "poc-echo"]
        self.assertEqual(len(agents), 1)
        self.assertIn("fetch_post", agents[0]["system_prompt"])
        self.assertIn("numbers", agents[0]["system_prompt"])


if __name__ == "__main__":
    if not SEED_PATH.is_file():
        print(f"missing seed: {SEED_PATH}", file=sys.stderr)
        sys.exit(1)
    unittest.main(verbosity=2)
