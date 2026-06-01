"""Hints when the embeddings provider returns 401."""

from __future__ import annotations

from backend.services.knowledge_embeddings import (
    DEFAULT_GEMINI_OPENAI_BASE,
    _embedding_auth_hint,
    _resolve_embedding_openai_base_url,
)


def test_auth_hint_google_key_on_openai_base():
    msg = _embedding_auth_hint(
        api_key="AIzaSyCy_test",
        base_url="https://api.openai.com/v1",
    )
    assert "Google" in msg
    assert "sk-" in msg


def test_auth_hint_generic_401():
    msg = _embedding_auth_hint(
        api_key="sk-invalid",
        base_url="https://api.openai.com/v1",
    )
    assert "401" in msg
    assert "Google" not in msg


def test_resolve_embedding_base_gemini_empty_uses_google_openai_compat():
    assert (
        _resolve_embedding_openai_base_url(provider="gemini", base_url=None)
        == DEFAULT_GEMINI_OPENAI_BASE
    )


def test_resolve_embedding_base_gemini_explicit_openai_path_not_mangled():
    u = "https://generativelanguage.googleapis.com/v1beta/openai/"
    assert _resolve_embedding_openai_base_url(provider="gemini", base_url=u) == u


def test_resolve_embedding_base_openai_empty_uses_openai_default():
    assert (
        _resolve_embedding_openai_base_url(provider="openai", base_url="")
        == "https://api.openai.com/v1"
    )
