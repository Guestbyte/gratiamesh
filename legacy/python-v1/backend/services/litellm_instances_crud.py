"""
CRUD para instancias LiteLLM.
"""

from __future__ import annotations

from sqlalchemy.orm import Session

from backend.core.crypto_secrets import decrypt_secret, encrypt_secret
from backend.models.litellm_instance import LiteLLMInstance
from backend.schemas.litellm_instance import (
    LiteLLMInstanceCreate,
    LiteLLMInstanceResponse,
    LiteLLMInstanceUpdate,
)


def _mask_key(v: str | None) -> str | None:
    s = (v or "").strip()
    if not s:
        return None
    if len(s) <= 8:
        return "••••••••"
    return "••••" + s[-4:]


def list_litellm_instances(db: Session) -> list[LiteLLMInstance]:
    return db.query(LiteLLMInstance).order_by(LiteLLMInstance.id.asc()).all()


def get_litellm_instance(db: Session, instance_id: int) -> LiteLLMInstance | None:
    return db.query(LiteLLMInstance).filter(LiteLLMInstance.id == instance_id).first()


def create_litellm_instance(
    db: Session, body: LiteLLMInstanceCreate
) -> LiteLLMInstance:
    row = LiteLLMInstance(
        name=body.name.strip(),
        base_url=body.base_url.strip().rstrip("/"),
        api_key_encrypted=encrypt_secret((body.api_key or "").strip()),
        import_enabled=bool(body.import_enabled),
        include_model_ids_csv=(body.include_model_ids_csv or "").strip(),
        exclude_model_ids_csv=(body.exclude_model_ids_csv or "").strip(),
    )
    db.add(row)
    db.commit()
    db.refresh(row)
    return row


def update_litellm_instance(
    db: Session, instance_id: int, body: LiteLLMInstanceUpdate
) -> LiteLLMInstance | None:
    row = get_litellm_instance(db, instance_id)
    if not row:
        return None
    if body.name is not None:
        row.name = body.name.strip()
    if body.base_url is not None:
        row.base_url = body.base_url.strip().rstrip("/")
    if body.api_key is not None:
        # Permite "vaciar" la key (para instancias que no requieren auth).
        row.api_key_encrypted = encrypt_secret(body.api_key.strip())
    if body.import_enabled is not None:
        row.import_enabled = bool(body.import_enabled)
    if body.include_model_ids_csv is not None:
        row.include_model_ids_csv = body.include_model_ids_csv.strip()
    if body.exclude_model_ids_csv is not None:
        row.exclude_model_ids_csv = body.exclude_model_ids_csv.strip()
    db.commit()
    db.refresh(row)
    return row


def delete_litellm_instance(db: Session, instance_id: int) -> bool:
    row = get_litellm_instance(db, instance_id)
    if not row:
        return False
    db.delete(row)
    db.commit()
    return True


def to_response(row: LiteLLMInstance) -> LiteLLMInstanceResponse:
    api_key = decrypt_secret(row.api_key_encrypted or "")
    return LiteLLMInstanceResponse(
        id=row.id,
        name=row.name,
        base_url=row.base_url,
        api_key_masked=_mask_key(api_key),
        import_enabled=row.import_enabled,
        include_model_ids_csv=row.include_model_ids_csv,
        exclude_model_ids_csv=row.exclude_model_ids_csv,
        last_sync_at=row.last_sync_at,
        last_sync_message=row.last_sync_message,
        created_at=row.created_at,
    )
