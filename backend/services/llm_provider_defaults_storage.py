"""
Serialización y saneo de defaults globales LLM en `app_settings.llm_provider_defaults_json`.
"""

from __future__ import annotations

import json
from typing import Any

from backend.domain.llm_providers import FULL_SOFIA_PROVIDERS


def parse_llm_provider_defaults_json(raw: str | None) -> dict[str, dict[str, Any]]:
    if not raw or not str(raw).strip():
        return {}
    try:
        data = json.loads(raw)
    except json.JSONDecodeError:
        return {}
    if not isinstance(data, dict):
        return {}
    return sanitize_llm_provider_defaults_map(data)


def sanitize_llm_provider_defaults_map(
    data: dict[str, Any],
) -> dict[str, dict[str, Any]]:
    """Solo claves del catálogo SofIA; recorta strings; extra como dict plano."""
    out: dict[str, dict[str, Any]] = {}
    for key, val in data.items():
        if key not in FULL_SOFIA_PROVIDERS or not isinstance(val, dict):
            continue
        row: dict[str, Any] = {}
        bu = val.get("base_url")
        if bu is not None:
            s = str(bu).strip()
            row["base_url"] = s[:2048] if s else None
        ak = val.get("api_key")
        if ak is not None:
            s = str(ak).strip()
            row["api_key"] = s[:8192] if s else None
        ex = val.get("extra")
        if isinstance(ex, dict):
            clean_ex: dict[str, Any] = {}
            for ek, ev in ex.items():
                sk = str(ek)[:64]
                if ev is None:
                    clean_ex[sk] = None
                elif isinstance(ev, bool):
                    clean_ex[sk] = ev
                elif isinstance(ev, (int, float)):
                    clean_ex[sk] = ev
                elif isinstance(ev, str):
                    clean_ex[sk] = ev.strip()[:2048]
            if clean_ex:
                row["extra"] = clean_ex
        out[key] = row
    return out


def dump_llm_provider_defaults_json(data: dict[str, Any]) -> str:
    cleaned = sanitize_llm_provider_defaults_map(data)
    return json.dumps(cleaned, ensure_ascii=False)
