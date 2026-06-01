"""Tests POST /api/v1/llm/test-connection."""

from __future__ import annotations

from unittest.mock import AsyncMock, patch

from fastapi.testclient import TestClient

from backend.domain.llm_providers.openai_compat_base import DEFAULT_GEMINI_OPENAI_BASE
from backend.tests.test_api_llm import PAYLOAD as LLM_PAYLOAD


def test_test_connection_invalid_provider_422(client: TestClient) -> None:
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "vertex",
            "model_name": "x",
            "api_key": "sk-x",
        },
    )
    assert r.status_code == 422


def test_test_connection_azure_missing_policy_field(client: TestClient) -> None:
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "azure",
            "model_name": "x",
            "api_key": "sk-x",
            "base_url": "https://x.openai.azure.com/",
        },
    )
    assert r.status_code == 200
    data = r.json()
    assert data["success"] is False
    assert "api_version" in (data.get("error") or "").lower()


def test_test_connection_missing_key_new(client: TestClient) -> None:
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "openai",
            "model_name": "gpt-4o-mini",
        },
    )
    assert r.status_code == 200
    assert r.json()["success"] is False


@patch(
    "backend.services.llm_test_connection.run_chat_completion",
    new_callable=AsyncMock,
    return_value={"id": "chatcmpl-test"},
)
def test_test_connection_ok(mock_chat: AsyncMock, client: TestClient) -> None:
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "openai",
            "model_name": "gpt-4o-mini",
            "api_key": "sk-test",
        },
    )
    assert r.status_code == 200
    data = r.json()
    assert data["success"] is True
    assert data.get("error") in (None, "")
    mock_chat.assert_awaited_once()


@patch(
    "backend.services.llm_test_connection.run_chat_completion",
    new_callable=AsyncMock,
    return_value={"id": "x"},
)
def test_test_connection_gemini_empty_base_uses_google_openai_compat(
    mock_chat: AsyncMock, client: TestClient
) -> None:
    """Sin base_url, proveedor Gemini chat debe resolver base Google (ping de chat, no embed)."""
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "gemini",
            "model_name": "gemini-2.0-flash",
            "api_key": "AIzaSy_test",
        },
    )
    assert r.status_code == 200
    assert r.json()["success"] is True
    mock_chat.assert_awaited_once()
    assert mock_chat.await_args.kwargs["base_url"] == DEFAULT_GEMINI_OPENAI_BASE


@patch(
    "backend.services.llm_test_connection.run_chat_completion",
    new_callable=AsyncMock,
)
@patch(
    "backend.services.llm_test_connection.test_connection_openai_compat_embeddings",
    new_callable=AsyncMock,
)
def test_test_connection_embed_model_uses_embeddings_not_chat(
    mock_embed: AsyncMock, mock_chat: AsyncMock, client: TestClient
) -> None:
    """Modelos ``*embedding*`` (p. ej. gemini-embedding-001) se prueban vía /embeddings."""
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "gemini",
            "model_name": "gemini-embedding-001",
            "api_key": "AIzaSy_test",
        },
    )
    assert r.status_code == 200
    assert r.json()["success"] is True
    mock_embed.assert_awaited_once()
    k = mock_embed.await_args.kwargs
    assert k["provider"] == "gemini"
    assert k["model_name"] == "gemini-embedding-001"
    assert k["api_key"] == "AIzaSy_test"
    mock_chat.assert_not_awaited()


@patch(
    "backend.services.llm_test_connection.run_chat_completion",
    new_callable=AsyncMock,
    return_value={"id": "x"},
)
def test_test_connection_root_base_url_adds_v1(
    mock_chat: AsyncMock, client: TestClient
) -> None:
    r = client.post(
        "/api/v1/llm/test-connection",
        json={
            "provider": "groq",
            "model_name": "llama",
            "api_key": "sk-test",
            "base_url": "http://127.0.0.1:4891",
        },
    )
    assert r.status_code == 200
    assert r.json()["success"] is True
    mock_chat.assert_awaited_once()
    assert mock_chat.await_args.kwargs["base_url"] == "http://127.0.0.1:4891/v1"


def test_test_connection_uses_stored_key(client: TestClient) -> None:
    created = client.post("/api/v1/llm", json=LLM_PAYLOAD).json()
    llm_id = created["id"]

    with patch(
        "backend.services.llm_test_connection.run_chat_completion",
        new_callable=AsyncMock,
        return_value={"id": "x"},
    ) as mock_chat:
        r = client.post(
            "/api/v1/llm/test-connection",
            json={
                "provider": "openai",
                "model_name": "gpt-4o",
                "llm_id": llm_id,
            },
        )
    assert r.status_code == 200
    assert r.json()["success"] is True
    mock_chat.assert_awaited_once()


def test_test_connection_only_llm_id_list_button(client: TestClient) -> None:
    """Misma petición que el botón "Test connection" en el listado (solo llm_id)."""
    created = client.post("/api/v1/llm", json=LLM_PAYLOAD).json()
    llm_id = created["id"]

    with patch(
        "backend.services.llm_test_connection.run_chat_completion",
        new_callable=AsyncMock,
        return_value={"id": "x"},
    ) as mock_chat:
        r = client.post(
            "/api/v1/llm/test-connection",
            json={"llm_id": llm_id},
        )
    assert r.status_code == 200
    assert r.json()["success"] is True
    mock_chat.assert_awaited_once()


def test_test_connection_empty_body_422(client: TestClient) -> None:
    r = client.post("/api/v1/llm/test-connection", json={})
    assert r.status_code == 422
