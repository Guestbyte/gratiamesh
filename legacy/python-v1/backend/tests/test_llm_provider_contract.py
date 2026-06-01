"""
Contratos: catálogo de proveedores alineado con SofIA core y respuesta estable de API.
"""

from __future__ import annotations

import ast
from pathlib import Path

from fastapi.testclient import TestClient

from backend.domain.llm_providers import (
    FULL_SOFIA_PROVIDERS_ORDERED,
    build_llm_provider_catalog,
)
from backend.domain.llm_providers.constants import FULL_SOFIA_PROVIDERS


def _providers_from_sofia_core_source(py_source: str) -> list[str]:
    tree = ast.parse(py_source)
    for node in tree.body:
        if not isinstance(node, ast.ClassDef) or node.name != "LlmConstants":
            continue
        const_values: dict[str, str] = {}
        providers_elts: list[ast.expr] | None = None
        for item in node.body:
            if isinstance(item, ast.Assign) and len(item.targets) == 1:
                t = item.targets[0]
                if isinstance(t, ast.Name):
                    if isinstance(item.value, ast.Constant) and isinstance(
                        item.value.value, str
                    ):
                        const_values[t.id] = item.value.value
                    elif isinstance(item.value, ast.List):
                        if t.id == "PROVIDERS":
                            providers_elts = list(item.value.elts)
        if providers_elts is None:
            continue
        out: list[str] = []
        for elt in providers_elts:
            if isinstance(elt, ast.Name) and elt.id in const_values:
                out.append(const_values[elt.id])
            else:
                raise AssertionError(f"Unexpected PROVIDERS element: {ast.dump(elt)}")
        return out
    raise AssertionError("LlmConstants.PROVIDERS not found in AST")


def test_provider_order_matches_sofia_core_monorepo_file() -> None:
    """Si el repo contiene sofia-core, el orden y valores deben coincidir."""
    # gratiamesh/backend/tests -> parents[3] = raíz del repo `sofia`
    repo_root = Path(__file__).resolve().parents[3]
    core_llm = repo_root / "libraries/sofia-core/src/sofia_core/constants/llm.py"
    if not core_llm.is_file():
        assert FULL_SOFIA_PROVIDERS_ORDERED == (
            "anthropic",
            "azure",
            "groq",
            "ollama",
            "openai",
            "gemini",
            "xai",
            "bedrock",
            "litellm_proxy",
        )
        return
    parsed = _providers_from_sofia_core_source(core_llm.read_text(encoding="utf-8"))
    assert parsed == list(FULL_SOFIA_PROVIDERS_ORDERED)


def test_catalog_covers_all_constants() -> None:
    catalog = build_llm_provider_catalog()
    keys = {e.key for e in catalog}
    assert keys == set(FULL_SOFIA_PROVIDERS)
    assert [e.key for e in catalog] == list(FULL_SOFIA_PROVIDERS_ORDERED)


def test_api_llm_providers_contract(client: TestClient) -> None:
    r = client.get("/api/v1/llm/providers")
    assert r.status_code == 200
    data = r.json()
    assert isinstance(data, list)
    assert len(data) == len(FULL_SOFIA_PROVIDERS_ORDERED)
    assert {x["key"] for x in data} == set(FULL_SOFIA_PROVIDERS_ORDERED)
    first = data[0]
    assert "key" in first and "name" in first and "fields" in first
    assert isinstance(first["fields"], list)
    for f in first["fields"]:
        assert set(f.keys()) >= {"key", "name", "type", "required", "in_extra"}
