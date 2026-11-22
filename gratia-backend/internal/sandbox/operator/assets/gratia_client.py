"""Minimal Gratia sandbox runtime client (loopback only — no API keys in process)."""
from __future__ import annotations

import json
import os
import urllib.error
import urllib.request
from typing import Any, Optional


class Gratia:
    def __init__(self, base_url: Optional[str] = None):
        self.base_url = (base_url or os.environ.get("GRATIA_RUNTIME_URL") or "http://127.0.0.1:9414").rstrip("/")

    @classmethod
    def runtime(cls) -> "Gratia":
        return cls()

    def call_agent(self, name: str, input: Any = None, **kwargs: Any) -> Any:
        return self._invoke("agent", name, input, **kwargs)

    def call_tool(self, name: str, input: Any = None, **kwargs: Any) -> Any:
        return self._invoke("tool", name, input, **kwargs)

    def call_model(self, name: str, input: Any = None, **kwargs: Any) -> Any:
        return self._invoke("model", name, input, **kwargs)

    def _invoke(self, kind: str, name: str, input: Any, **kwargs: Any) -> Any:
        body: dict[str, Any] = {"kind": kind, "name": name, "input": input}
        if kwargs.get("background"):
            body["background"] = True
        if "depth" in kwargs:
            body["depth"] = kwargs["depth"]
        raw = json.dumps(body).encode("utf-8")
        req = urllib.request.Request(
            self.base_url + "/v1/invoke",
            data=raw,
            method="POST",
            headers={"Content-Type": "application/json"},
        )
        try:
            with urllib.request.urlopen(req, timeout=120) as resp:
                payload = json.loads(resp.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            detail = exc.read().decode("utf-8", errors="replace")
            raise RuntimeError(f"gratia {kind} {name!r}: HTTP {exc.code}: {detail}") from exc
        if not payload.get("ok", True):
            raise RuntimeError(payload.get("error") or f"{kind} failed")
        if payload.get("job_id"):
            return payload
        return payload.get("result", payload)

    def wait_job(self, job_id: int, timeout_sec: int = 300) -> Any:
        import time

        deadline = time.time() + timeout_sec
        while time.time() < deadline:
            req = urllib.request.Request(self.base_url + f"/v1/jobs/{job_id}")
            with urllib.request.urlopen(req, timeout=30) as resp:
                payload = json.loads(resp.read().decode("utf-8"))
            status = payload.get("status")
            if status in ("completed", "succeeded", "success"):
                return payload
            if status in ("failed", "dead", "cancelled"):
                raise RuntimeError(payload.get("last_error") or f"job {job_id} {status}")
            time.sleep(1.0)
        raise TimeoutError(f"job {job_id} timed out")
