"""GET /metrics (Prometheus): público si no hay token; protegido si hay token en app_settings."""

from fastapi.testclient import TestClient


def test_metrics_public_when_no_token_configured(client: TestClient) -> None:
    r0 = client.patch("/api/v1/app-settings", json={"metrics_token": ""})
    assert r0.status_code == 200
    r = client.get("/metrics")
    assert r.status_code == 200


def test_metrics_forbidden_without_header_when_token_set(client: TestClient) -> None:
    secret = "test-metrics-secret"
    r0 = client.patch("/api/v1/app-settings", json={"metrics_token": secret})
    assert r0.status_code == 200
    r = client.get("/metrics")
    assert r.status_code == 403


def test_metrics_ok_with_token_header(client: TestClient) -> None:
    secret = "test-metrics-secret"
    r0 = client.patch("/api/v1/app-settings", json={"metrics_token": secret})
    assert r0.status_code == 200
    r = client.get("/metrics", headers={"X-Sofia-Metrics-Token": secret})
    assert r.status_code == 200
    body = r.text
    assert "gratiamesh_http_requests_total" in body
    assert "gratiamesh_event_loop_lag_ms" in body
