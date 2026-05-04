"""Campos Langfuse en app_settings (observabilidad)."""

from __future__ import annotations

from unittest.mock import AsyncMock, MagicMock, patch

from fastapi.testclient import TestClient


def test_get_app_settings_includes_langfuse_fields(client: TestClient) -> None:
    r = client.get("/api/v1/app-settings")
    assert r.status_code == 200
    data = r.json()
    assert "langfuse_enabled" in data
    assert "langfuse_host" in data
    assert "langfuse_public_key" in data
    assert "langfuse_secret_key_set" in data
    assert data["langfuse_secret_key_set"] is False


def test_patch_langfuse_roundtrip(client: TestClient) -> None:
    r = client.patch(
        "/api/v1/app-settings",
        json={
            "langfuse_enabled": True,
            "langfuse_host": "http://langfuse-web:3000",
            "langfuse_public_key": "pk-lf-test",
            "langfuse_secret_key": "sk-lf-test",
        },
    )
    assert r.status_code == 200
    data = r.json()
    assert data["langfuse_enabled"] is True
    assert data["langfuse_host"] == "http://langfuse-web:3000"
    assert data["langfuse_public_key"] == "pk-lf-test"
    assert data["langfuse_secret_key_set"] is True

    r2 = client.get("/api/v1/app-settings")
    assert r2.json()["langfuse_public_key"] == "pk-lf-test"
    assert r2.json()["langfuse_secret_key_set"] is True


def _mock_httpx_client(mock_response: MagicMock) -> tuple[MagicMock, AsyncMock]:
    mock_inner = AsyncMock()
    mock_inner.get = AsyncMock(return_value=mock_response)
    mock_cm = MagicMock()
    mock_cm.__aenter__ = AsyncMock(return_value=mock_inner)
    mock_cm.__aexit__ = AsyncMock(return_value=False)
    return mock_cm, mock_inner


def test_test_langfuse_missing_credentials(client: TestClient) -> None:
    r = client.post("/api/v1/app-settings/test-langfuse", json={})
    assert r.status_code == 200
    data = r.json()
    assert data["success"] is False
    assert data["error"] is not None
    err = data["error"].lower()
    assert "public" in err or "secret" in err


def test_test_langfuse_ok_uses_stored_credentials(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "langfuse_host": "http://langfuse.example:3000",
            "langfuse_public_key": "pk-test",
            "langfuse_secret_key": "sk-test",
        },
    )
    mock_response = MagicMock()
    mock_response.status_code = 200
    mock_response.text = "[]"
    mock_cm, mock_inner = _mock_httpx_client(mock_response)

    with patch("httpx.AsyncClient", return_value=mock_cm):
        r = client.post("/api/v1/app-settings/test-langfuse", json={})

    assert r.status_code == 200
    assert r.json()["success"] is True
    mock_inner.get.assert_called_once()
    args, kwargs = mock_inner.get.call_args
    assert args[0] == "http://langfuse.example:3000/api/public/projects"
    assert kwargs.get("auth") == ("pk-test", "sk-test")


def test_test_langfuse_form_overrides_stored(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "langfuse_host": "http://stored:3000",
            "langfuse_public_key": "pk-stored",
            "langfuse_secret_key": "sk-stored",
        },
    )
    mock_response = MagicMock()
    mock_response.status_code = 200
    mock_cm, mock_inner = _mock_httpx_client(mock_response)

    with patch("httpx.AsyncClient", return_value=mock_cm):
        r = client.post(
            "/api/v1/app-settings/test-langfuse",
            json={
                "langfuse_host": "http://override:3000/",
                "langfuse_public_key": "pk-override",
                "langfuse_secret_key": "sk-override",
            },
        )

    assert r.status_code == 200
    assert r.json()["success"] is True
    args, _kwargs = mock_inner.get.call_args
    assert args[0] == "http://override:3000/api/public/projects"


def test_test_langfuse_401(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "langfuse_public_key": "pk-bad",
            "langfuse_secret_key": "sk-bad",
        },
    )
    mock_response = MagicMock()
    mock_response.status_code = 401
    mock_response.text = "unauthorized"
    mock_cm, _mock_inner = _mock_httpx_client(mock_response)

    with patch("httpx.AsyncClient", return_value=mock_cm):
        r = client.post("/api/v1/app-settings/test-langfuse", json={})

    assert r.status_code == 200
    data = r.json()
    assert data["success"] is False
    assert data["error"] is not None
    assert "401" in data["error"]
