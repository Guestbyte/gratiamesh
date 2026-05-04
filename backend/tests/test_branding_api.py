"""Branding público: GET /branding y /branding/avatar sin cookie."""

from fastapi.testclient import TestClient

from backend.main import app


def test_branding_json_public_without_cookie() -> None:
    c = TestClient(app)
    r = c.get("/api/v1/branding")
    assert r.status_code == 200
    data = r.json()
    assert data["avatar_url"] is None
    assert data["app_display_name"] == "SofIA"


def test_branding_avatar_404_when_no_upload() -> None:
    c = TestClient(app)
    r = c.get("/api/v1/branding/avatar")
    assert r.status_code == 404
