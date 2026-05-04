"""Tests del endpoint /api/v1/demo-concurrent."""

from fastapi.testclient import TestClient


def test_demo_concurrent_returns_results(client: TestClient) -> None:
    """GET /api/v1/demo-concurrent retorna results con 3 elementos."""
    r = client.get("/api/v1/demo-concurrent")
    assert r.status_code == 200
    data = r.json()
    assert "results" in data
    results = data["results"]
    assert len(results) == 3
    names = {r["source"] for r in results}
    assert names == {"a", "b", "c"}
