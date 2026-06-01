"""Importar datasources desde export JSON SofIA Admin (`datasources` + `_metadata`)."""

from __future__ import annotations

import logging
from typing import Any

from pydantic import ValidationError
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from backend.domain.datasource_types import DATASOURCE_TYPE_SET, normalize_export_row
from backend.schemas.datasource import DatasourceCreate
from backend.services.datasources_crud import (
    create_datasource,
    get_datasource_by_name,
    get_datasource_by_sofia_id,
)

logger = logging.getLogger(__name__)


def _normalize_smb_port(config: dict[str, Any]) -> None:
    if config.get("port") is None:
        config["port"] = 445


def import_sofia_datasources_export(
    db: Session, body: dict[str, Any]
) -> dict[str, Any]:
    rows = body.get("datasources")
    if not isinstance(rows, list):
        raise ValueError(
            "Invalid SofIA export: expected top-level 'datasources' array (datasource export chunk)."
        )

    created = 0
    skipped_duplicate_names: list[str] = []
    skipped_duplicate_sofia_ids: list[str] = []
    failed: list[str] = []

    for raw in rows:
        if not isinstance(raw, dict):
            continue
        name, dtype, config = normalize_export_row(raw)
        sid = raw.get("id")
        sid_s = str(sid).strip() if sid is not None else ""

        if not name:
            failed.append("?: missing name")
            continue
        if dtype not in DATASOURCE_TYPE_SET:
            failed.append(f"{name}: unsupported type {dtype!r}")
            continue

        if dtype == "smb":
            _normalize_smb_port(config)

        if sid_s and get_datasource_by_sofia_id(db, sid_s):
            skipped_duplicate_sofia_ids.append(name)
            continue
        if get_datasource_by_name(db, name):
            skipped_duplicate_names.append(name)
            continue

        try:
            dc = DatasourceCreate(
                name=name,
                type=dtype,
                config=config,
                enabled=bool(raw.get("enabled", True)),
                note=None,
                sofia_source_id=sid_s or None,
            )
            create_datasource(db, dc)
            created += 1
        except ValidationError as e:
            failed.append(f"{name}: {e}")
        except ValueError as e:
            failed.append(f"{name}: {e}")
        except IntegrityError:
            db.rollback()
            skipped_duplicate_names.append(name)
        except Exception as e:
            db.rollback()
            logger.exception("SofIA datasource import failed for %r", name)
            failed.append(f"{name}: {e}")

    return {
        "created": created,
        "skipped_duplicate_names": skipped_duplicate_names,
        "skipped_duplicate_sofia_ids": skipped_duplicate_sofia_ids,
        "failed": failed,
    }
