"""
Importar LLMs desde el JSON de exportación de SofIA Admin (formato v2: `models` + `_metadata`).
"""

from __future__ import annotations

import logging
from typing import Any

from pydantic import ValidationError
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.schemas.llm import LLMCreate
from backend.services.llm_crud import create_llm, get_llm_by_name

logger = logging.getLogger(__name__)

SUPPORTED_TYPES = frozenset({"llm", "embeddings"})


def _row_to_llm_create(m: dict[str, Any]) -> LLMCreate:
    """Convierte un elemento de `models` del export a LLMCreate."""
    name = (m.get("name") or "").strip()
    if not name:
        raise ValueError("missing name")
    model_id = (m.get("model") or "").strip()
    if not model_id:
        raise ValueError("missing model id")
    provider = (m.get("provider") or "").strip() or "openai"

    base_url = m.get("base_url")
    if base_url is not None:
        base_url = str(base_url).strip() or None

    api_key = m.get("api_key")
    if api_key is not None:
        api_key = str(api_key).strip() or None

    enabled = bool(m.get("enabled", True))

    temp = m.get("default_temperature")
    temperature: float | None
    if temp is None:
        temperature = None
    else:
        try:
            temperature = float(temp)
        except (TypeError, ValueError):
            temperature = None

    extra_cfg = m.get("extra_config")
    extra: dict[str, Any] = {}
    if isinstance(extra_cfg, dict):
        extra.update(extra_cfg)
    extra["sofia"] = {
        "type": m.get("type"),
        "roles": m.get("roles"),
        "reasoning": m.get("reasoning"),
        "source_id": m.get("id"),
        "stream": m.get("stream"),
        "input_cost_per_token": m.get("input_cost_per_token"),
        "output_cost_per_token": m.get("output_cost_per_token"),
    }

    return LLMCreate(
        name=name,
        provider=provider,
        model_name=model_id,
        base_url=base_url,
        api_key=api_key,
        enabled=enabled,
        max_input_tokens=None,
        max_output_tokens=None,
        temperature=temperature,
        extra=extra,
    )


def import_sofia_llms_export(db: Session, body: dict[str, Any]) -> dict[str, Any]:
    """
    Procesa el JSON completo del export (incl. `_metadata` y `models`).

    Returns:
        dict con created, skipped_duplicate_names, skipped_unsupported, failed
    """
    models = body.get("models")
    if not isinstance(models, list):
        raise ValueError(
            "Invalid SofIA export: expected a top-level 'models' array (export format v2)."
        )

    created = 0
    skipped_duplicate_names: list[str] = []
    skipped_unsupported: list[str] = []
    failed: list[str] = []

    for m in models:
        if not isinstance(m, dict):
            continue
        t = m.get("type")
        name_hint = (m.get("name") or "?").strip()

        if t == "stt":
            skipped_unsupported.append(f"{name_hint} (type=stt)")
            continue
        if t not in SUPPORTED_TYPES:
            skipped_unsupported.append(f"{name_hint} (type={t!r})")
            continue

        try:
            llm_in = _row_to_llm_create(m)
        except ValueError as e:
            failed.append(f"{name_hint}: {e}")
            continue
        except ValidationError as e:
            failed.append(f"{name_hint}: {e}")
            continue

        if get_llm_by_name(db, llm_in.name):
            skipped_duplicate_names.append(llm_in.name)
            continue

        try:
            create_llm(db, llm_in)
            created += 1
        except IntegrityError:
            db.rollback()
            skipped_duplicate_names.append(llm_in.name)
        except Exception as e:
            db.rollback()
            logger.exception("SofIA import failed for %r", llm_in.name)
            failed.append(f"{llm_in.name}: {e}")

    return {
        "created": created,
        "skipped_duplicate_names": skipped_duplicate_names,
        "skipped_unsupported": skipped_unsupported,
        "failed": failed,
    }
