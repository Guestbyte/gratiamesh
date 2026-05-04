"""LangSmith en app_settings y exclusión mutua con Langfuse."""

from __future__ import annotations

from unittest.mock import MagicMock, patch

from fastapi.testclient import TestClient


def test_get_app_settings_includes_langsmith_fields(client: TestClient) -> None:
    r = client.get("/api/v1/app-settings")
    assert r.status_code == 200
    d = r.json()
    assert d.get("langsmith_enabled") is False
    assert "langsmith_api_url" in d
    assert d.get("langsmith_project") == "default"
    assert d.get("langsmith_api_key_set") is False


def test_patch_langsmith_roundtrip(client: TestClient) -> None:
    r = client.patch(
        "/api/v1/app-settings",
        json={
            "langsmith_enabled": True,
            "langsmith_api_url": "https://api.smith.langchain.com",
            "langsmith_api_key": "ls-key-test",
            "langsmith_project": "my-proj",
        },
    )
    assert r.status_code == 200
    d = r.json()
    assert d["langsmith_enabled"] is True
    assert d["langfuse_enabled"] is False
    assert d["langsmith_project"] == "my-proj"
    assert d["langsmith_api_key_set"] is True


def test_patch_both_tracing_enabled_422(client: TestClient) -> None:
    r = client.patch(
        "/api/v1/app-settings",
        json={"langfuse_enabled": True, "langsmith_enabled": True},
    )
    assert r.status_code == 422


def test_enabling_langfuse_disables_langsmith(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "langsmith_enabled": True,
            "langsmith_api_key": "sk-smith",
            "langsmith_project": "p",
        },
    )
    client.patch(
        "/api/v1/app-settings",
        json={
            "langfuse_enabled": True,
            "langfuse_host": "http://lf:3000",
            "langfuse_public_key": "pk",
            "langfuse_secret_key": "sk",
        },
    )
    r = client.get("/api/v1/app-settings")
    assert r.json()["langfuse_enabled"] is True
    assert r.json()["langsmith_enabled"] is False


def test_enabling_langsmith_disables_langfuse(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "langfuse_enabled": True,
            "langfuse_public_key": "pk",
            "langfuse_secret_key": "sk",
        },
    )
    client.patch(
        "/api/v1/app-settings",
        json={
            "langsmith_enabled": True,
            "langsmith_api_key": "sk-smith",
        },
    )
    r = client.get("/api/v1/app-settings")
    assert r.json()["langsmith_enabled"] is True
    assert r.json()["langfuse_enabled"] is False


@patch("langsmith.Client")
def test_test_langsmith_ok(mock_client_cls: MagicMock, client: TestClient) -> None:
    inst = MagicMock()
    inst.list_projects.return_value = iter([MagicMock()])
    mock_client_cls.return_value = inst
    client.patch(
        "/api/v1/app-settings",
        json={
            "langsmith_api_key": "k",
            "langsmith_api_url": "https://api.smith.langchain.com",
        },
    )
    r = client.post(
        "/api/v1/app-settings/test-langsmith",
        json={"langsmith_api_key": "k"},
    )
    assert r.status_code == 200
    assert r.json()["success"] is True


def test_test_langsmith_missing_key(client: TestClient) -> None:
    r = client.post("/api/v1/app-settings/test-langsmith", json={})
    assert r.status_code == 200
    d = r.json()
    assert d["success"] is False
    assert "key" in (d.get("error") or "").lower()
