"""Tests del endpoint /api/v1/alerts/test-email."""

from __future__ import annotations

from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient


def test_test_email_disabled_provider_returns_error(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "email_provider": "disabled",
            "email_from_email": "alerts@example.com",
        },
    )
    r = client.post("/api/v1/alerts/test-email", json={"to_email": "a@example.com"})
    assert r.status_code == 200
    assert r.json()["success"] is False


def test_test_email_smtp_uses_backend(client: TestClient) -> None:
    client.patch(
        "/api/v1/app-settings",
        json={
            "email_provider": "smtp",
            "email_from_email": "alerts@example.com",
            "smtp_host": "smtp.example.com",
            "smtp_port": 465,
            "smtp_username": "u",
            "smtp_password": "p",
            "smtp_use_tls": True,
        },
    )
    with patch(
        "backend.services.email_delivery.SMTPBackend.send",
        new=AsyncMock(return_value=None),
    ):
        r = client.post("/api/v1/alerts/test-email", json={"to_email": "a@example.com"})
        assert r.status_code == 200
        assert r.json()["success"] is True
