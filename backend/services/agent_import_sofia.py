"""
Importar agentes desde el JSON de exportación de SofIA Admin (chunk `agents`: `copilots` + opcional `models`).
"""

from __future__ import annotations

import logging
from typing import Any

from pydantic import ValidationError
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.models.llm import LLM
from backend.schemas.agent import AGENT_PATH_TYPES, AgentCreate
from backend.services.agents_crud import create_agent, get_agent_by_indicator
from backend.services.llm_crud import get_llm_by_name

logger = logging.getLogger(__name__)


def _build_sofia_llm_id_to_name(models: list[Any] | None) -> dict[str, str]:
    """Mapea id de modelo SofIA (UUID string) → nombre lógico del LLM en admin."""
    out: dict[str, str] = {}
    if not isinstance(models, list):
        return out
    for m in models:
        if not isinstance(m, dict):
            continue
        mid = m.get("id")
        if mid is None:
            continue
        name = (m.get("name") or "").strip()
        if not name:
            continue
        key = str(mid).strip()
        if not key:
            continue
        out[key] = name
        out.setdefault(key.lower(), name)
    return out


def _llm_name_for_sofia_id(id_map: dict[str, str], llm_id: Any) -> str | None:
    if llm_id is None:
        return None
    s = str(llm_id).strip()
    if not s:
        return None
    return id_map.get(s) or id_map.get(s.lower())


def find_llm_by_sofia_source_id(db: Session, source_id: Any) -> LLM | None:
    """Encuentra un LLM importado vía `import-sofia` (`extra.sofia.source_id`)."""
    sid = str(source_id).strip()
    if not sid:
        return None
    sid_l = sid.lower()
    for row in db.query(LLM).all():
        ex = row.extra
        if not isinstance(ex, dict):
            continue
        sof = ex.get("sofia")
        if not isinstance(sof, dict):
            continue
        src = sof.get("source_id")
        if src is None:
            continue
        s2 = str(src).strip()
        if s2 == sid or s2.lower() == sid_l:
            return row
    return None


def resolve_local_llm_id(
    db: Session,
    sofia_llm_id: Any,
    id_to_name: dict[str, str],
) -> tuple[int | None, str | None]:
    """
    Resuelve `llm_id` del copilot exportado al id entero local.

    Returns:
        (llm_pk, error_message). Si `sofia_llm_id` es None → (None, None).
    """
    if sofia_llm_id is None:
        return None, None
    name = _llm_name_for_sofia_id(id_to_name, sofia_llm_id)
    if name:
        row = get_llm_by_name(db, name)
        if row:
            return row.id, None
        return (
            None,
            f"LLM {name!r} (from export `models`) is not present locally; import LLMs first",
        )
    row = find_llm_by_sofia_source_id(db, sofia_llm_id)
    if row:
        return row.id, None
    return (
        None,
        "No local LLM matches this copilot's llm_id; include `models` in the export or import LLMs from SofIA first",
    )


def _copilot_indicator(c: dict[str, Any]) -> str:
    return (c.get("indicator") or c.get("name") or "").strip()


def _tool_ids_from_copilot(c: dict[str, Any], agent_type: str) -> list[str] | None:
    if agent_type == "external_agent":
        return None
    raw = c.get("tool_ids")
    if raw is None:
        return []
    if not isinstance(raw, list):
        raise ValueError("tool_ids must be a list")
    return [str(x) for x in raw]


def _roles_from_copilot(c: dict[str, Any]) -> list[str] | None:
    raw = c.get("roles")
    if raw is None:
        return None
    if not isinstance(raw, list):
        raise ValueError("roles must be a list")
    return [str(x) for x in raw]


def _extra_from_copilot(c: dict[str, Any], agent_type: str) -> dict[str, Any] | None:
    if agent_type == "external_agent":
        api = c.get("api_config")
        if isinstance(api, dict):
            return {"api_config": api}
        return {"api_config": {}}

    bits: dict[str, Any] = {}
    osch = c.get("output_schema")
    if osch is not None:
        bits["output_schema"] = osch
    cid = c.get("id")
    if cid is None and c.get("_id") is not None:
        cid = c.get("_id")
    if cid is not None:
        meta: dict[str, Any] = {"copilot_id": str(cid)}
        if c.get("parent_ids") is not None:
            meta["parent_ids"] = c.get("parent_ids")
        if c.get("graph_type") is not None:
            meta["graph_type"] = c.get("graph_type")
        bits["sofia"] = meta
    return bits if bits else None


def import_sofia_agents_export(db: Session, body: dict[str, Any]) -> dict[str, Any]:
    """
    Procesa JSON de exportación admin con al menos `copilots` (y opcionalmente `models`).

    Returns:
        created, skipped_duplicate_indicators, failed (list[str])
    """
    copilots = body.get("copilots")
    if not isinstance(copilots, list):
        raise ValueError(
            "Invalid SofIA export: expected top-level 'copilots' array (agents export chunk)."
        )

    models = body.get("models")
    id_to_name = _build_sofia_llm_id_to_name(
        models if isinstance(models, list) else None
    )

    created = 0
    skipped_duplicate_indicators: list[str] = []
    failed: list[str] = []

    for c in copilots:
        if not isinstance(c, dict):
            continue
        indicator = _copilot_indicator(c)
        if not indicator:
            failed.append("?: missing indicator/name on copilot row")
            continue

        if get_agent_by_indicator(db, indicator):
            skipped_duplicate_indicators.append(indicator)
            continue

        agent_type = (c.get("type") or "").strip()
        if not agent_type:
            failed.append(f"{indicator}: missing type")
            continue
        if agent_type not in AGENT_PATH_TYPES:
            failed.append(f"{indicator}: unsupported type {agent_type!r}")
            continue

        try:
            if agent_type == "external_agent":
                local_llm_id = None
            else:
                raw_llm = c.get("llm_id")
                local_llm_id, err = resolve_local_llm_id(db, raw_llm, id_to_name)
                if err:
                    failed.append(f"{indicator}: {err}")
                    continue

            tool_ids = _tool_ids_from_copilot(c, agent_type)
            roles = _roles_from_copilot(c)
            extra = _extra_from_copilot(c, agent_type)

            ac = AgentCreate(
                indicator=indicator,
                description=str(c.get("description") or ""),
                agent_type=agent_type,
                llm_id=local_llm_id,
                agent_prompt=c.get("agent_prompt"),
                tool_ids=tool_ids,
                roles=roles,
                temperature=c.get("temperature"),
                enabled=bool(c.get("enabled", True)),
                extra=extra,
            )
        except ValueError as e:
            failed.append(f"{indicator}: {e}")
            continue
        except ValidationError as e:
            failed.append(f"{indicator}: {e}")
            continue

        try:
            create_agent(db, ac)
            created += 1
        except IntegrityError:
            db.rollback()
            skipped_duplicate_indicators.append(indicator)
        except Exception as e:
            db.rollback()
            logger.exception("SofIA agent import failed for %r", indicator)
            failed.append(f"{indicator}: {e}")

    return {
        "created": created,
        "skipped_duplicate_indicators": skipped_duplicate_indicators,
        "failed": failed,
    }
