"""max_concurrent_upstream en app_settings (semáforo LLM/httpx)."""

from __future__ import annotations

from fastapi.testclient import TestClient

from backend.core.concurrency import DEFAULT_MAX_CONCURRENT_UPSTREAM, get_upstream_limit


def test_get_app_settings_includes_max_concurrent_upstream(client: TestClient) -> None:
    r = client.get("/api/v1/app-settings")
    assert r.status_code == 200
    data = r.json()
    assert data.get("max_concurrent_upstream") == DEFAULT_MAX_CONCURRENT_UPSTREAM
    assert get_upstream_limit() == DEFAULT_MAX_CONCURRENT_UPSTREAM


def test_patch_max_concurrent_upstream_roundtrip(client: TestClient) -> None:
    r = client.patch("/api/v1/app-settings", json={"max_concurrent_upstream": 42})
    assert r.status_code == 200
    data = r.json()
    assert data["max_concurrent_upstream"] == 42
    assert get_upstream_limit() == 42

    r2 = client.get("/api/v1/app-settings")
    assert r2.json()["max_concurrent_upstream"] == 42
