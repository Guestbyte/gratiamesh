import json

import logfire
from sqlalchemy.orm import Session

from backend.core.crypto_secrets import decrypt_secret, encrypt_secret
from backend.models.webhook import Webhook
from backend.schemas.webhook import WebhookCreate, WebhookUpdate


def _serialize_event_types(event_types: list[str]) -> str:
    return json.dumps(event_types)


def _deserialize_event_types(raw: str | list[str]) -> list[str]:
    if isinstance(raw, list):
        return raw
    try:
        return json.loads(raw)
    except (json.JSONDecodeError, TypeError):
        return []


def _serialize_custom_headers(headers: dict[str, str]) -> str:
    return json.dumps(headers)


def _deserialize_custom_headers(raw: str | dict) -> dict[str, str]:
    if isinstance(raw, dict):
        return raw
    try:
        return json.loads(raw)
    except (json.JSONDecodeError, TypeError):
        return {}


@logfire.instrument("list_webhooks")
def list_webhooks(db: Session, skip: int = 0, limit: int = 100) -> list[Webhook]:
    return db.query(Webhook).offset(skip).limit(limit).all()


@logfire.instrument("get_webhook")
def get_webhook(db: Session, webhook_id: int) -> Webhook | None:
    return db.query(Webhook).filter(Webhook.id == webhook_id).first()


@logfire.instrument("create_webhook")
def create_webhook(db: Session, wh_in: WebhookCreate) -> Webhook:
    encrypted_secret = encrypt_secret(wh_in.auth_secret) if wh_in.auth_secret else ""
    wh = Webhook(
        name=wh_in.name,
        url=wh_in.url,
        event_types=_serialize_event_types(wh_in.event_types),
        enabled=wh_in.enabled,
        auth_type=wh_in.auth_type,
        auth_secret_encrypted=encrypted_secret,
        custom_headers_json=_serialize_custom_headers(wh_in.custom_headers),
    )
    db.add(wh)
    db.commit()
    db.refresh(wh)
    return wh


@logfire.instrument("update_webhook")
def update_webhook(
    db: Session, webhook_id: int, wh_in: WebhookUpdate
) -> Webhook | None:
    wh = get_webhook(db, webhook_id)
    if not wh:
        return None
    data = wh_in.model_dump(exclude_unset=True)
    if "auth_secret" in data:
        secret = data.pop("auth_secret")
        wh.auth_secret_encrypted = encrypt_secret(secret) if secret else ""
    if "event_types" in data:
        data["event_types"] = _serialize_event_types(data["event_types"])
    if "custom_headers" in data:
        data["custom_headers_json"] = _serialize_custom_headers(
            data.pop("custom_headers")
        )
    for k, v in data.items():
        setattr(wh, k, v)
    db.commit()
    db.refresh(wh)
    return wh


@logfire.instrument("delete_webhook")
def delete_webhook(db: Session, webhook_id: int) -> bool:
    wh = get_webhook(db, webhook_id)
    if not wh:
        return False
    db.delete(wh)
    db.commit()
    return True


def get_decrypted_auth_secret(wh: Webhook) -> str:
    return decrypt_secret(wh.auth_secret_encrypted) if wh.auth_secret_encrypted else ""


def webhook_to_response(wh: Webhook) -> dict:
    return {
        "id": wh.id,
        "name": wh.name,
        "url": wh.url,
        "event_types": _deserialize_event_types(wh.event_types),
        "enabled": wh.enabled,
        "auth_type": wh.auth_type,
        "custom_headers": _deserialize_custom_headers(wh.custom_headers_json),
        "created_at": wh.created_at,
        "updated_at": wh.updated_at,
    }
