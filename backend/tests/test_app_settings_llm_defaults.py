"""Defaults globales LLM en app_settings."""

from __future__ import annotations

from fastapi.testclient import TestClient


def test_get_app_settings_includes_llm_provider_defaults(client: TestClient) -> None:
    r = client.get("/api/v1/app-settings")
    assert r.status_code == 200
    data = r.json()
    assert "llm_provider_defaults" in data
    assert isinstance(data["llm_provider_defaults"], dict)


def test_patch_llm_provider_defaults_roundtrip(client: TestClient) -> None:
    payload = {
        "llm_provider_defaults": {
            "openai": {"base_url": "https://api.example/v1", "api_key": "sk-test"},
            "azure": {
                "base_url": "https://x.openai.azure.com/",
                "api_key": "k",
                "extra": {"api_version": "2024-02-15-preview"},
            },
            "vertex": {"base_url": "x"},
        }
    }
    r = client.patch("/api/v1/app-settings", json=payload)
    assert r.status_code == 200
    data = r.json()
    d = data["llm_provider_defaults"]
    assert "openai" in d
    assert d["openai"]["base_url"] == "https://api.example/v1"
    assert d["openai"]["api_key"] == "sk-test"
    assert d["azure"]["extra"]["api_version"] == "2024-02-15-preview"
    assert "vertex" not in d

    r2 = client.get("/api/v1/app-settings")
    assert r2.json()["llm_provider_defaults"] == d
