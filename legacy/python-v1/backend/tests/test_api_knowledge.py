"""Tests API Knowledge (Chroma local + embeddings mockeados)."""

from __future__ import annotations

import tempfile
from pathlib import Path
from unittest.mock import AsyncMock, MagicMock, patch

import pytest
from fastapi.testclient import TestClient


@pytest.fixture
def chroma_tmp():
    d = tempfile.mkdtemp(prefix="sofia-knowledge-")
    yield d


def _make_embed_llm(client: TestClient) -> int:
    r = client.post(
        "/api/v1/llm",
        json={
            "name": "embed-k-test",
            "provider": "openai",
            "model_name": "text-embedding-3-small",
            "api_key": "sk-test",
            "enabled": True,
        },
    )
    assert r.status_code == 201, r.text
    return r.json()["id"]


def test_knowledge_list_empty(client: TestClient):
    r = client.get("/api/v1/knowledge")
    assert r.status_code == 200
    assert r.json() == []


def test_knowledge_create_rejects_when_embedding_probe_fails(
    client: TestClient, chroma_tmp: str, monkeypatch: pytest.MonkeyPatch
):
    """Con validación activa, un fallo del probe debe devolver 422 y no crear la fila."""
    monkeypatch.setenv("SOFIA_KNOWLEDGE_SKIP_EMBEDDING_VALIDATION", "false")

    async def boom(_db, _lid: int) -> None:
        raise ValueError("embedding probe failed (test)")

    monkeypatch.setattr(
        "backend.api.knowledge_routes.validate_embedding_llm_for_knowledge",
        boom,
    )
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-probe-fail",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 422
    assert "probe failed" in (r.json().get("detail") or "")
    listed = client.get("/api/v1/knowledge").json()
    assert not any(x.get("name") == "kb-probe-fail" for x in listed)


def test_knowledge_create_get_delete(client: TestClient, chroma_tmp: str):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-alpha",
            "description": "d",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
            "chunk_size": 400,
            "chunk_overlap": 50,
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]
    assert r.json()["vector_backend"] == "chroma_local"
    assert r.json().get("document_file_storage") == "auto"

    r2 = client.get(f"/api/v1/knowledge/{kid}")
    assert r2.status_code == 200
    assert r2.json()["name"] == "kb-alpha"

    r3 = client.delete(f"/api/v1/knowledge/{kid}")
    assert r3.status_code == 204


def test_knowledge_create_qdrant_requires_url(client: TestClient):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-q-empty",
            "embedding_llm_id": eid,
            "vector_backend": "qdrant_external",
            "connection": {},
        },
    )
    assert r.status_code == 422
    assert "url" in (r.json().get("detail") or "").lower()


def test_knowledge_create_qdrant_returns_public_url(client: TestClient):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-qdrant-pub",
            "embedding_llm_id": eid,
            "vector_backend": "qdrant_external",
            "connection": {"url": "http://localhost:6333"},
        },
    )
    assert r.status_code == 201, r.text
    assert r.json()["vector_backend"] == "qdrant_external"
    pub = r.json().get("connection_public") or {}
    assert pub.get("qdrant_url") == "http://localhost:6333"


def test_knowledge_upload_and_query_mocked_embeddings(
    client: TestClient, chroma_tmp: str
):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-docs",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]

    async def fake_embed(_db, _lid, texts: list[str]):
        # Dimensión fija para Chroma
        return [[0.01 * (i + 1) for i in range(8)] for _ in texts]

    with patch(
        "backend.services.knowledge_ingest.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        files = {"file": ("note.txt", b"hello knowledge world", "text/plain")}
        up = client.post(f"/api/v1/knowledge/{kid}/documents", files=files)
        assert up.status_code == 201, up.text
        assert up.json()["status"] == "ready"

    with patch(
        "backend.services.knowledge_rag.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        q = client.post(
            f"/api/v1/knowledge/{kid}/query",
            json={"question": "knowledge", "top_k": 3},
        )
        assert q.status_code == 200, q.text
        hits = q.json()["hits"]
        assert len(hits) >= 1
        assert "knowledge" in (hits[0].get("text") or "").lower()


def test_knowledge_sync_from_s3_datasource_mocked(client: TestClient, chroma_tmp: str):
    ds = client.post(
        "/api/v1/datasources",
        json={
            "name": "s3-sync-test-bucket-ds",
            "type": "s3",
            "config": {
                "aws_access_key_id": "AKIA_TEST",
                "aws_secret_access_key": "sek",
                "aws_region": "us-east-1",
                "bucket_name": "b-sync",
                "path_prefix": "",
            },
        },
    )
    assert ds.status_code == 201, ds.text
    did = ds.json()["id"]

    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-s3-sync-integration",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]

    class _Body:
        def __init__(self, data: bytes):
            self._data = data

        def read(self):
            return self._data

    class _FakePaginator:
        def paginate(self, **_kwargs):
            yield {"Contents": [{"Key": "folder/x.txt", "Size": 20}]}

    class _FakeS3:
        def get_paginator(self, name: str):
            assert name == "list_objects_v2"
            return _FakePaginator()

        def get_object(self, **_kwargs):
            return {
                "Body": _Body(b"hello synced from mocked s3 world"),
                "ContentType": "text/plain",
            }

    async def fake_embed(_db, _lid, texts: list[str]):
        return [[0.01 * (i + 1) for i in range(8)] for _ in texts]

    with (
        patch(
            "backend.services.knowledge_s3_sync._s3_client_from_config",
            return_value=_FakeS3(),
        ),
        patch(
            "backend.services.knowledge_ingest.embed_texts_for_llm",
            new_callable=AsyncMock,
            side_effect=fake_embed,
        ),
    ):
        sr = client.post(
            f"/api/v1/knowledge/{kid}/sync-from-s3-datasource",
            json={"datasource_id": did, "max_objects": 5},
        )
        assert sr.status_code == 200, sr.text
        body = sr.json()
        assert body["synced"] == 1
        assert body["bucket"] == "b-sync"

    docs = client.get(f"/api/v1/knowledge/{kid}/documents")
    assert docs.status_code == 200
    lj = docs.json()
    assert len(lj) == 1
    assert lj[0].get("status") == "ready"
    assert f"s3-datasource:{did}:" in (lj[0].get("source_uri") or "")


def test_knowledge_sync_from_s3_datasource_rejects_non_s3(
    client: TestClient, chroma_tmp: str
):
    ds = client.post(
        "/api/v1/datasources",
        json={
            "name": "sql-not-s3",
            "type": "sql",
            "config": {"database_dialect": "sqlite", "database_path": ":memory:"},
        },
    )
    assert ds.status_code == 201, ds.text
    did = ds.json()["id"]
    eid = _make_embed_llm(client)
    kid = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-reject-sql-ds",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    ).json()["id"]
    sr = client.post(
        f"/api/v1/knowledge/{kid}/sync-from-s3-datasource",
        json={"datasource_id": did},
    )
    assert sr.status_code == 422
    assert "s3" in (sr.json().get("detail") or "").lower()


def _fake_drive_service_account_json() -> dict:
    return {
        "type": "service_account",
        "project_id": "test-proj",
        "private_key_id": "abc",
        "private_key": "-----BEGIN RSA PRIVATE KEY-----\nMIIE\n-----END RSA PRIVATE KEY-----",
        "client_email": "svc@test.iam.gserviceaccount.com",
        "client_id": "123",
        "auth_uri": "https://accounts.google.com/o/oauth2/auth",
        "token_uri": "https://oauth2.googleapis.com/token",
        "auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
        "client_x509_cert_url": "https://www.googleapis.com/robot/v1/metadata/x509/x",
        "universe_domain": "googleapis.com",
    }


def test_knowledge_sync_from_drive_datasource_mocked(
    client: TestClient, chroma_tmp: str
):
    ds = client.post(
        "/api/v1/datasources",
        json={
            "name": "drive-sync-test-ds",
            "type": "drive",
            "config": {"service_account_json": _fake_drive_service_account_json()},
        },
    )
    assert ds.status_code == 201, ds.text
    did = ds.json()["id"]

    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-drive-sync-integration",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]

    page = {
        "files": [
            {"id": "fid-1", "name": "note.txt", "mimeType": "text/plain", "size": "30"},
        ],
        "nextPageToken": None,
    }
    mock_svc = MagicMock()
    mock_svc.files.return_value.list.return_value.execute.return_value = page

    async def fake_embed(_db, _lid, texts: list[str]):
        return [[0.01 * (i + 1) for i in range(8)] for _ in texts]

    with (
        patch(
            "backend.services.knowledge_drive_sync._drive_service_from_config",
            return_value=mock_svc,
        ),
        patch(
            "backend.services.knowledge_drive_sync._download_file_bytes",
            return_value=(
                b"hello synced from mocked drive world",
                "text/plain",
                "note.txt",
            ),
        ),
        patch(
            "backend.services.knowledge_ingest.embed_texts_for_llm",
            new_callable=AsyncMock,
            side_effect=fake_embed,
        ),
    ):
        sr = client.post(
            f"/api/v1/knowledge/{kid}/sync-from-drive-datasource",
            json={"datasource_id": did, "max_objects": 5},
        )
        assert sr.status_code == 200, sr.text
        body = sr.json()
        assert body["synced"] == 1
        assert body["datasource_id"] == did

    docs = client.get(f"/api/v1/knowledge/{kid}/documents")
    assert docs.status_code == 200
    lj = docs.json()
    assert len(lj) == 1
    assert lj[0].get("status") == "ready"
    assert f"drive-datasource:{did}:fid-1" in (lj[0].get("source_uri") or "")


def test_knowledge_sync_from_drive_datasource_rejects_non_drive(
    client: TestClient, chroma_tmp: str
):
    ds = client.post(
        "/api/v1/datasources",
        json={
            "name": "s3-not-drive",
            "type": "s3",
            "config": {
                "aws_access_key_id": "AKIA_TEST",
                "aws_secret_access_key": "sek",
                "aws_region": "us-east-1",
                "bucket_name": "b-x",
                "path_prefix": "",
            },
        },
    )
    assert ds.status_code == 201, ds.text
    did = ds.json()["id"]
    eid = _make_embed_llm(client)
    kid = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-reject-s3-drive-endpoint",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    ).json()["id"]
    sr = client.post(
        f"/api/v1/knowledge/{kid}/sync-from-drive-datasource",
        json={"datasource_id": did},
    )
    assert sr.status_code == 422
    assert "drive" in (sr.json().get("detail") or "").lower()


def test_knowledge_upload_forces_local_when_form_requests_local(
    client: TestClient, chroma_tmp: str
):
    """document_file_storage=local en multipart obliga a disco local aunque exista bucket."""
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-force-local",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
            "document_file_storage": "auto",
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]

    async def fake_embed(_db, _lid, texts: list[str]):
        return [[0.01 * (i + 1) for i in range(8)] for _ in texts]

    payload = b"force local multipart"
    with patch(
        "backend.services.knowledge_ingest.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        files = {"file": ("f.txt", payload, "text/plain")}
        up = client.post(
            f"/api/v1/knowledge/{kid}/documents",
            files=files,
            data={"document_file_storage": "local"},
        )
        assert up.status_code == 201, up.text
        doc = up.json()
        assert doc["storage_kind"] == "local"
        assert "knowledge_files" in (doc.get("storage_ref") or "")


def test_knowledge_local_storage_download_preview_and_ask(
    client: TestClient, chroma_tmp: str
):
    """Ficheros en disco bajo data/knowledge_files; descarga y preview; Ask sigue funcionando."""
    from backend.services.knowledge_storage import _data_root_dir

    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-storage",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]
    payload = b"storage path hello for preview download"

    async def fake_embed(_db, _lid, texts: list[str]):
        return [[0.01 * (i + 1) for i in range(8)] for _ in texts]

    with patch(
        "backend.services.knowledge_ingest.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        files = {"file": ("stor.txt", payload, "text/plain")}
        up = client.post(f"/api/v1/knowledge/{kid}/documents", files=files)
        assert up.status_code == 201, up.text
        doc = up.json()
        assert doc["status"] == "ready"
        assert doc["storage_kind"] == "local"
        assert doc["storage_ref"] and "knowledge_files" in doc["storage_ref"]
        doc_id = doc["id"]

    root = _data_root_dir()
    assert (root / doc["storage_ref"]).is_file()

    fr = client.get(f"/api/v1/knowledge/{kid}/documents/{doc_id}/file")
    assert fr.status_code == 200
    assert fr.content == payload

    pr = client.get(f"/api/v1/knowledge/{kid}/documents/{doc_id}/preview")
    assert pr.status_code == 200
    pj = pr.json()
    assert "storage path hello" in (pj.get("text") or "")

    with patch(
        "backend.services.knowledge_rag.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        q = client.post(
            f"/api/v1/knowledge/{kid}/query",
            json={"question": "preview download", "top_k": 3},
        )
        assert q.status_code == 200, q.text
        hits = q.json()["hits"]
        assert len(hits) >= 1


def _knowledge_one_page_pdf_bytes() -> bytes:
    """Mismo PDF que el E2E del frontend (`frontend/e2e/fixtures/knowledge-one-page.pdf`)."""
    pdf = (
        Path(__file__).resolve().parents[2]
        / "frontend"
        / "e2e"
        / "fixtures"
        / "knowledge-one-page.pdf"
    )
    assert pdf.is_file(), f"Missing PDF fixture: {pdf}"
    return pdf.read_bytes()


def test_knowledge_upload_pdf_and_query_mocked_embeddings(
    client: TestClient, chroma_tmp: str
):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-pdf",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]
    pdf_body = _knowledge_one_page_pdf_bytes()

    async def fake_embed(_db, _lid, texts: list[str]):
        return [[0.01 * (i + 1) for i in range(8)] for _ in texts]

    with patch(
        "backend.services.knowledge_ingest.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        files = {"file": ("e2e-one-page.pdf", pdf_body, "application/pdf")}
        up = client.post(f"/api/v1/knowledge/{kid}/documents", files=files)
        assert up.status_code == 201, up.text
        assert up.json()["status"] == "ready", up.json().get("error_message")

    with patch(
        "backend.services.knowledge_rag.embed_texts_for_llm",
        new_callable=AsyncMock,
        side_effect=fake_embed,
    ):
        q = client.post(
            f"/api/v1/knowledge/{kid}/query",
            json={"question": "quasorbit planet nine semantic", "top_k": 3},
        )
        assert q.status_code == 200, q.text
        hits = q.json()["hits"]
        assert len(hits) >= 1
        blob = " ".join((h.get("text") or "").lower() for h in hits)
        assert "quasorbit" in blob or "planet" in blob


def test_knowledge_create_rejects_non_embedding_llm(
    client: TestClient, chroma_tmp: str
):
    """No se puede usar un LLM de chat como embedding_llm_id."""
    cr = client.post(
        "/api/v1/llm",
        json={
            "name": "kb-chat-llm",
            "provider": "openai",
            "model_name": "gpt-4o-mini",
            "api_key": "sk-test",
            "enabled": True,
            "extra": {"sofia": {"type": "llm"}},
        },
    )
    assert cr.status_code == 201, cr.text
    chat_id = cr.json()["id"]
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-bad-embed",
            "embedding_llm_id": chat_id,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 422
    assert "embeddings" in (r.json().get("detail") or "").lower()


def test_knowledge_feedback_post_records_row(client: TestClient, chroma_tmp: str):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-feedback",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201, r.text
    kid = r.json()["id"]
    fr = client.post(
        "/api/v1/knowledge/feedback",
        json={"thumbs_up": True, "knowledge_ids": [kid], "note": "ok"},
    )
    assert fr.status_code == 201, fr.text
    data = fr.json()
    assert data["thumbs_up"] is True
    assert kid in data["knowledge_ids"]


def test_knowledge_chat_disabled_agent_403(client: TestClient):
    """Misma semántica 403 kill-switch que `/raw` (no 422 si agent.enabled=false)."""
    lr = client.post(
        "/api/v1/llm",
        json={
            "name": "ks-chat-llm",
            "provider": "openai",
            "model_name": "gpt-4o-mini",
            "api_key": "sk-test",
            "enabled": True,
        },
    )
    assert lr.status_code == 201
    llm_id = lr.json()["id"]
    cr = client.post(
        "/api/v1/agents",
        json={
            "indicator": "ks-knowledge-off",
            "agent_type": "agent",
            "llm_id": llm_id,
            "enabled": True,
        },
    )
    assert cr.status_code == 201
    aid = cr.json()["id"]
    assert (
        client.patch(
            f"/api/v1/agents/{aid}/enabled", json={"enabled": False}
        ).status_code
        == 200
    )

    chat = client.post(
        "/api/v1/knowledge/chat/completions",
        json={
            "llm_id": llm_id,
            "knowledge_ids": [],
            "messages": [{"role": "user", "content": "Hola"}],
            "agent_id": aid,
        },
    )
    assert chat.status_code == 403
    assert "disabled" in (chat.json().get("detail") or "").lower()


def test_delete_llm_blocked_when_used_by_knowledge(client: TestClient, chroma_tmp: str):
    eid = _make_embed_llm(client)
    r = client.post(
        "/api/v1/knowledge",
        json={
            "name": "kb-lock",
            "embedding_llm_id": eid,
            "vector_backend": "chroma_local",
            "connection": {"persist_path": chroma_tmp},
        },
    )
    assert r.status_code == 201
    del_r = client.delete(f"/api/v1/llm/{eid}")
    assert del_r.status_code == 409
