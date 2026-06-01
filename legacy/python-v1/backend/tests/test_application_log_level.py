"""application_log_level en app_settings y PATCH /app-settings."""

from __future__ import annotations

from fastapi.testclient import TestClient


def test_get_app_settings_includes_application_log_level(client: TestClient) -> None:
    r = client.get("/api/v1/app-settings")
    assert r.status_code == 200
    assert r.json().get("application_log_level") == "INFO"


def test_patch_application_log_level_debug_roundtrip(client: TestClient) -> None:
    r = client.patch("/api/v1/app-settings", json={"application_log_level": "DEBUG"})
    assert r.status_code == 200
    assert r.json()["application_log_level"] == "DEBUG"
    r2 = client.get("/api/v1/app-settings")
    assert r2.json()["application_log_level"] == "DEBUG"


def test_patch_application_log_level_invalid_422(client: TestClient) -> None:
    r = client.patch("/api/v1/app-settings", json={"application_log_level": "VERBOSE"})
    assert r.status_code == 422


def test_patch_application_log_level_info_after_debug(client: TestClient) -> None:
    client.patch("/api/v1/app-settings", json={"application_log_level": "DEBUG"})
    r = client.patch("/api/v1/app-settings", json={"application_log_level": "INFO"})
    assert r.status_code == 200
    assert r.json()["application_log_level"] == "INFO"
